# Deliverable 4: Technical Design & Architecture

> **Engineering Mandate:** Build a production-grade, **<300 MB idle RAM**, **1-command self-hosted** developer platform that handles **50+ humans and AI agents slamming the same repository concurrently** — without reinventing Git and without GitLab's operational sprawl.

---

## 1. System Architecture Diagram

```mermaid
flowchart TD
    subgraph Clients["Clients (Humans & AI Agents)"]
        GitCLI["Git / jj CLI (SSH & HTTPS)"]
        WebUI["Linear-Fast Web SPA (SSE + Local Cache)"]
        Agents["Coding Agents (Claude Code, Codex, Cursor via MCP/REST)"]
    end

    subgraph Core["yo-git Single Binary (Go)"]
        SSH["Built-in SSH Server (git-upload/receive-pack)"]
        HTTP["HTTP/2 API, Git Smart HTTP & Embedded SPA"]
        MCP["MCP Server (Leases, Overlap Query, Evidence API)"]
        Realtime["SSE / WebSocket Hub (Presence & Live Radar)"]
        GitCoord["Git Coordinator (Per-Repo Bounded Queue + pre-receive Policy)"]
        Overlap["Overlap & Diff Indexer"]
        Queue["Speculative Landing Queue Controller"]
        JobWorker["Embedded Background Workers (Postgres SKIP LOCKED)"]
    end

    subgraph Storage["Minimal Storage Dependencies"]
        GitDisk["Bare Git Repos on NVMe (reftable backend)"]
        PG["PostgreSQL 16 (State, Jobs, Search, Audit) / SQLite (Solo)"]
        Blobs["Local FS or S3-Compatible (Artifacts, Evidence, Backups)"]
    end

    subgraph Execution["Isolated Verification Runners"]
        Runner1["yo-runner (Rootless Docker / gVisor / Firecracker)"]
        Runner2["yo-runner (Optional Multi-Host Pool)"]
    end

    GitCLI --> SSH
    GitCLI --> HTTP
    WebUI --> HTTP
    WebUI --> Realtime
    Agents --> MCP
    Agents --> SSH

    SSH --> GitCoord
    HTTP --> GitCoord
    GitCoord --> GitDisk
    GitCoord --> Overlap
    Overlap --> PG
    Overlap --> Realtime
    Queue --> GitCoord
    Queue --> JobWorker
    JobWorker --> PG
    MCP --> PG
    HTTP --> Blobs

    Runner1 <-->|"Pull jobs / stream logs (mTLS / scoped token)"| HTTP
    Runner2 <-->|"Pull jobs / stream logs"| HTTP
```

### Speculative Landing Queue Flow (High-Concurrency Trunk Protection)

```mermaid
sequenceDiagram
    participant Dev as Human / Agent
    participant Core as yo-git Core
    participant Queue as Landing Queue Controller
    participant Git as Bare Git Repo (reftable)
    participant Runner as yo-runner Pool

    Dev->>Core: Enqueue Stack (CP-10 -> CP-11)
    Core->>Queue: Append to Repo Queue (Position N, N+1)
    Queue->>Git: Create ephemeral speculative ref (refs/yo/queue/10 = main + CP-10)
    Queue->>Git: Create ephemeral speculative ref (refs/yo/queue/11 = main + CP-10 + CP-11)
    par Parallel Speculative Verification
        Queue->>Runner: Run checks on refs/yo/queue/10
        Queue->>Runner: Run checks on refs/yo/queue/11
    end
    Runner-->>Queue: CP-10 PASS, CP-11 PASS
    Queue->>Git: Atomic CAS update refs/heads/main (old_oid -> queue/11)
    Git-->>Queue: Success (reftable append)
    Queue->>Core: Mark CP-10 & CP-11 Landed, Auto-Restack dependent CPs, Broadcast SSE
```

---

## 2. Technology Stack Recommendations (Justified)

### 2.1 Core Server: **Go** (Single Static Binary + Real `git` Binary)
* **Why it matters:** Self-hosted adoption lives or dies on installation friction and RAM footprint. Go compiles to a single static binary with built-in HTTP/2, SSH (`golang.org/x/crypto/ssh`), and goroutine concurrency, idling at **~100–250 MB RAM** (vs. GitLab's ~5.5 GB Ruby stack).
* **Alternatives:**
  1. *Rust:* Lower memory ceiling, but slower product iteration speed for web/API/CRUD features and smaller hiring pool.
  2. *TypeScript / Node / Bun:* Fast UI sharing, but weaker process/SSH/concurrency primitives and higher memory overhead under heavy Git streaming.
  3. *Ruby / Python / Java:* High RAM footprint (GitLab/OneDev/Gerrit) and runtime dependency complexity.
* **Why Go is preferable:** Proven at scale for this exact domain (Gitaly, Gitea, Forgejo, Docker, Kubernetes). Crucially, we **shell out to the system `git` binary (Git 2.45+)** for packfile/diff/merge operations rather than using pure-Go `go-git` or `libgit2` for write paths — guaranteeing 100% Git compatibility, `reftable` support, and native C performance.
* **Tradeoffs:** Requires bundling/pinning a recent `git` binary in the Docker image or installer (trivial in practice).

### 2.2 Frontend: **TypeScript + React + Local-First Sync Cache (Embedded via `go:embed`)**
* **Why it matters:** Great UX is a primary competitive moat. Server-rendered HTML (Gitea/Forgejo) cannot deliver Linear's instant keyboard navigation, optimistic state transitions, or live Overlap Radar.
* **Alternatives:**
  1. *Server-rendered HTML + HTMX:* Simple, but sluggish for large multi-file interdiffs, live presence, and instant `Cmd+K` client filtering.
  2. *Separate Next.js/SSR container:* Adds an extra Node.js runtime, doubles memory footprint, and complicates 1-command deployment.
* **Why our approach is preferable:** A lean Vite/React/TypeScript SPA embedded directly inside the Go binary (`go:embed`) with an IndexedDB/in-memory normalized cache fed by **Server-Sent Events (SSE)**. Zero extra containers, sub-50ms view switches, and real-time updates when agents push or collide.
* **Tradeoffs:** Slightly more frontend state-management discipline required for cache invalidation (mitigated by monotonic event sequence numbers from PostgreSQL).

### 2.3 Database & Job Queue: **PostgreSQL 16+ (Zero Redis in v1)** + Optional SQLite (Solo Mode)
* **Why it matters:** Every extra stateful daemon (Redis, RabbitMQ, Elasticsearch) multiplies self-hosting failure modes.
* **Alternatives:**
  1. *PostgreSQL + Redis + Elasticsearch:* Standard enterprise stack, but turns 1-command self-hosting into a mini-GitLab ops burden.
  2. *SQLite only:* Great for 1–5 devs, but write-lock contention hurts when 50+ concurrent agents stream heartbeats, leases, evidence, and queue updates.
* **Why our approach is preferable:** **PostgreSQL 16+** handles relational state, full-text/trigram search (`pg_trgm`), pub/sub (`LISTEN/NOTIFY`), and durable background job queues (`FOR UPDATE SKIP LOCKED`, e.g., via Go's `riverqueue`) in **one** battle-tested dependency. Provide an embedded **SQLite (WAL)** profile *only* for zero-dependency solo/evaluation runs.
* **Tradeoffs:** Very large codebases (>5M LOC) eventually need a dedicated trigram code-search sidecar (e.g., Zoekt) in v1.1+, which can be added optionally without bloating the base install.

### 2.4 Object Storage: **Local Filesystem Default + Optional S3-Compatible API**
* **Why it matters:** Screenshots, CI logs, Evidence Bundles, and Git LFS blobs should not bloat the PostgreSQL database.
* **Alternatives:** Storing blobs in Postgres `BYTEA` (hurts backup/vacuum performance) or requiring MinIO/S3 upfront (adds container sprawl).
* **Why our approach is preferable:** A clean internal `BlobStore` interface defaulting to content-addressed files on disk (`/var/lib/yo-git/blobs`), with a 3-line env-var switch to any S3-compatible bucket (AWS S3, Cloudflare R2, MinIO) when scaling horizontally.
* **Tradeoffs:** Moving from single-node local blobs to multi-node requires syncing blobs to S3 once during scale-up (automated via `yo-git storage migrate`).

---

## 3. High-Concurrency Git Storage & Ref Contention Strategy

When 50 humans and agents push, restack, and land changes simultaneously, naive Git servers choke on **ref lock contention** (`packed-refs.lock`) and **concurrent `git-receive-pack` CPU spikes**.

Our 4-layer concurrency architecture:

1. **Mandatory `reftable` Backend:** All newly created/imported bare repositories are initialized with `git init --bare --ref-format=reftable`. Because `reftable` uses append-only binary LSM tables with MVCC-style lock-free reads, concurrent branch pushes (`refs/heads/agent/*`) and speculative queue refs (`refs/yo/queue/*`) never fight over a monolithic `packed-refs` lockfile.
2. **Per-Repository Bounded Concurrency Coordinator (Gitaly-Inspired):** Every mutating Git operation (`receive-pack`, server-side restack, queue merge) passes through an in-process per-repo semaphore + bounded queue (`max_concurrent_writes`, `max_queue_wait`). This prevents thundering-herd OOMs while applying clean backpressure.
3. **Optimistic Concurrency Control (OCC) on `main`:** `main` is updated **only** via atomic compare-and-swap (`git update-ref --stdin` with explicit `old-oid`) exclusively by the Landing Queue Controller (or explicit admin bypass). Direct concurrent pushes to `main` are disabled by default.
4. **Incremental Server-Side Overlap Indexing:** On every `post-receive`, a lightweight worker runs `git diff --unified=0 base..head` (milliseconds), extracts modified `(file_path, start_line, end_line)` intervals, stores them in `cp_touched_ranges`, and queries overlapping ranges across all other open CPs and active `advisory_leases`. Collisions broadcast over SSE in `<2s`.

---

## 4. Core Database Model (PostgreSQL)

```
principals (id, type ['human'|'agent'], handle, email, sponsor_principal_id, status, created_at)
agent_policies (principal_id, repo_id, allowed_path_globs[], denied_path_globs[], can_push_main, max_daily_cost_usd)
organizations / teams / memberships / repo_permissions

repositories (id, org_id, name, default_branch, disk_path, ref_format, settings_json)

change_proposals (
    id, repo_id, number, change_id_key,          -- stable ID (honors jj Change-Id)
    title, description, author_principal_id,
    head_branch, base_branch, parent_cp_id,      -- native stacking via parent_cp_id
    state ['draft'|'open'|'queued'|'landed'|'closed'],
    current_rev_num, created_at, updated_at
)
cp_revisions (id, cp_id, rev_num, base_oid, head_oid, pushed_by_principal_id, created_at)
cp_reviews (id, cp_id, rev_num, reviewer_principal_id, verdict ['approved'|'changes_requested'|'comment'], body)
cp_comments (id, cp_id, rev_num, file_path, line_start, line_end, thread_id, resolved_by)

evidence_bundles (
    id, cp_id, rev_num, agent_principal_id,
    issue_id, plan_md, reasoning_summary,
    checks_json, artifact_blob_ids[],
    model_id, input_tokens, output_tokens, cost_usd, duration_ms, created_at
)

cp_touched_ranges (cp_id, repo_id, file_path, line_start, line_end) -- GiST/int4range indexed for fast overlap queries
advisory_leases (id, repo_id, principal_id, issue_id, path_globs[], expires_at)

landing_queue_entries (id, repo_id, cp_id, stack_root_cp_id, position, speculative_oid, status, enqueued_by, updated_at)
issues (id, repo_id, number, title, body, status, priority, assignee_principal_id, linked_cp_id)
webhooks / webhook_deliveries / audit_logs
```

*(Note: Indexing `int4range(line_start, line_end)` with PostgreSQL GiST makes live file-range overlap queries sub-millisecond even with 500 open CPs.)*

---

## 5. Security & Agent Execution Isolation

Security is foundational because self-hosted instances hold crown-jewel source code AND execute untrusted or AI-generated code.

1. **Cryptographic Principal & Path Enforcement at `pre-receive`:**
   - Every SSH key and HTTPS token maps strictly to a `principal_id` (`human` or `agent`).
   - On every push, the server-side `pre-receive` hook inspects the diff tree against `agent_policies`: if an agent attempts to alter `.yo/checks.toml`, `auth/**`, or any denied glob, the push is **hard-rejected before refs update**, and an immutable `audit_logs` entry is written.
   - Built-in lightweight secret scanner (regex + entropy) warns or blocks accidental API key/credential commits on push.
2. **Runner & Agent Sandbox Isolation:**
   - `yo-runner` never executes repo code directly on the host OS.
   - **Default (v1.0):** Ephemeral, rootless OCI/Docker containers with dropped Linux capabilities (`--cap-drop=ALL`), read-only rootfs where possible, CPU/RAM/disk cgroup caps, and optional `--network=none` during unit test phases.
   - **Hardened / Multi-Tenant (v1.1+):** Pluggable **gVisor (`runsc`)** or **Firecracker microVM** backend for kernel-level isolation when running autonomous coding agents (Claude Code / Codex) server-side.
   - Secrets injected into runners are scoped per-repo/environment, masked in all logs, and never persisted to disk.
3. **Authentication & Transport:**
   - Argon2id password hashing, WebAuthn/Passkeys, OIDC SSO (v1.0), SAML 2.0 (v1.1), short-lived scoped agent tokens with automatic expiry and instant kill-switch per agent or per sponsor.

---

## 6. Deployment, Upgrades, Backups & Scaling Path

### 6.1 One-Command Deployment (Default)
```yaml
# docker-compose.yml (entire production stack for up to ~100 devs + agents)
services:
  yo-git:
    image: ghcr.io/yo-git/yo-git:v1.0
    ports: ["80:8080", "443:8443", "2222:2222"]
    volumes: ["yo_data:/var/lib/yo-git"]
    environment:
      YO_DATABASE_URL: postgres://yogit:${DB_PASS}@postgres:5432/yogit
      YO_DOMAIN: git.company.internal
  postgres:
    image: postgres:16-alpine
    volumes: ["pg_data:/var/lib/postgresql/data"]
```
*(Built-in automatic TLS via ACME/Let's Encrypt or bring-your-own reverse proxy; zero NGINX/Redis/RabbitMQ containers required.)*

### 6.2 Reliable Upgrades & Backups
- **Upgrades:** Embedded forward-only SQL migrations (`goose`) run automatically on startup with a pre-migration advisory lock and automatic schema-version compatibility check. Zero manual rake tasks or multi-step version hops.
- **Backups:** `yo-git backup create` executes a consistent `pg_dump` + atomic Git bundle/snapshot + blob archive into a single encrypted `.tar.zst` file (locally or pushed to S3). Tested in CI on every release via automated restore-and-verify.

### 6.3 Incremental Scaling Path
| Stage | Team + Agent Load | Topology | Hardware |
|---|---|---|---|
| **Tier 0 (Solo/Eval)** | 1–5 devs | Single Go binary + embedded SQLite | 1 vCPU / 1 GB RAM |
| **Tier 1 (Startup)** | 5–50 devs + 50 agents | 1 `yo-git` container + Postgres 16 + 1–2 `yo-runner`s | 4 vCPU / 4–8 GB RAM + NVMe |
| **Tier 2 (Growth)** | 50–250 devs + 200 agents | `yo-git` + Managed Postgres + S3 blobs + Dedicated `yo-runner` pool | 8–16 vCPU / 16–32 GB RAM |
| **Tier 3 (Enterprise)** | 250+ devs | Stateless HTTP/SSH frontend replicas + Sharded Git Storage nodes (gRPC) + K8s runners | Multi-node cluster (v2.0) |

### 6.4 Observability
- Built-in `/metrics` (Prometheus): Git push latency, `reftable` compaction time, Landing Queue depth & eviction rate, Overlap Radar hit rate, runner queue wait time, and agent spend/throughput.
- OpenTelemetry trace hooks (disabled by default; zero external phone-home telemetry ever).
