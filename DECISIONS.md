# Architectural & Strategic Decisions (`DECISIONS.md`)

> Persistent decision log for `yo-git`. Every major recommendation documents: (1) Why it matters, (2) Alternatives considered, (3) Why this approach is preferable, and (4) Tradeoffs introduced.

---

## ADR-001: Wedge Around High-Concurrency Human + Agent Collaboration (Not Generic Self-Hosted Git)
- **Status:** Accepted
- **Why it matters:** "Self-hosted GitHub" is already a crowded commodity (Gitea, Forgejo, GitLab, OneDev). Without an acute workflow wedge, developers will complain about GitHub but never migrate.
- **Alternatives considered:**
  1. *Prettier Gitea / Linear-styled GitHub clone:* Insufficient switching incentive.
  2. *Public open-source forge / decentralized federation (Forgejo / Tangled):* GitHub's OSS social-graph moat is too strong for a new entrant's v1 wedge.
- **Why this approach is preferable:** In 2025–2026, teams running 10–50+ concurrent coding agents alongside human engineers hit immediate merge skew, rebase thrashing, blind file collisions, and GitHub reliability/runner-fee pain. Solving high-concurrency collaboration on private repos creates an urgent, budget-backed switching trigger.
- **Tradeoffs introduced:** Public OSS community features (stars, discovery, federation, wikis) are intentionally deprioritized until post-v1.

---

## ADR-002: Extend Git Branches with Stack-Aware Change Proposals (Do Not Replace Git or Force Gerrit Semantics)
- **Status:** Accepted
- **Why it matters:** The core review abstraction defines daily developer UX and ecosystem compatibility.
- **Alternatives considered:**
  1. *Standard flat Pull Requests (GitHub/Gitea):* Breaks down under high concurrency (no stacks, no interdiffs, no agent verification schema).
  2. *Gerrit-only patch sets (`refs/for/<branch>`):* Excellent interdiffs, but steep learning curve and hostile to standard Git tooling.
  3. *Proprietary non-Git VCS:* Fatal adoption barrier.
- **Why this approach is preferable:** Change Proposals map 1:1 to standard Git branches (and honor `jj` Change-IDs), preserving 100% `git push/pull` compatibility while adding native stacks, Rev N → Rev N+1 interdiffs, Live Overlap Radar, and structured Agent Evidence Bundles.
- **Tradeoffs introduced:** Adds server-side restacking and overlap-indexing complexity; requires clean fallback UX when auto-restack hits real merge conflicts.

---

## ADR-003: Single Go Binary + Embedded SPA + Real `git` Binary (`reftable`)
- **Status:** Accepted
- **Why it matters:** Self-hosted adoption requires 1-command installation and `<300 MB` idle RAM, while high-concurrency pushes require zero ref-lock thrashing and 100% Git fidelity.
- **Alternatives considered:**
  1. *Ruby/Rails + microservices (GitLab):* 8–16 GB RAM floor; heavy upgrade/ops burden.
  2. *Rust backend:* Lower memory ceiling, but slower product iteration for CRUD/web APIs.
  3. *Pure-Go `go-git` or `libgit2` for writes:* Missing bleeding-edge Git features (`reftable`, `merge-tree --write-tree`) and subtle protocol edge cases.
  4. *Separate Node.js SSR frontend container:* Doubles ops and memory footprint.
- **Why this approach is preferable:** Go delivers single-binary simplicity, native SSH (`golang.org/x/crypto/ssh`), and proven Git-server concurrency (Gitaly/Gitea/Forgejo). Shelling out to real `git` (2.45+ with `--ref-format=reftable`) guarantees protocol fidelity and lock-free concurrent ref appends. Embedding a React/TS SPA via `go:embed` with SSE local caching achieves Linear-class speed with zero extra containers.
- **Tradeoffs introduced:** Requires pinning a modern `git` binary in the container/installer; SPA cache invalidation requires strict monotonic event sequencing.

---

## ADR-004: PostgreSQL 16+ as Sole Stateful Server Dependency (Zero Redis in v1) + Optional SQLite Solo Mode
- **Status:** Accepted
- **Why it matters:** Every additional daemon (Redis, RabbitMQ, Elasticsearch) degrades 1-command self-hosting reliability.
- **Alternatives considered:**
  1. *PostgreSQL + Redis + Elasticsearch:* Standard enterprise stack, but operationally heavy for small teams.
  2. *SQLite only:* Bottlenecks on concurrent write locks when 50+ agents push leases, heartbeats, and queue updates simultaneously.
- **Why this approach is preferable:** PostgreSQL 16+ natively provides ACID state, GiST range indexing (for sub-ms Live Overlap Radar), `pg_trgm` search, `LISTEN/NOTIFY` pub/sub, and durable job queues (`SKIP LOCKED`) in one proven dependency. An embedded SQLite (WAL) profile remains available for zero-dependency solo evaluation.
- **Tradeoffs introduced:** Repositories >5M LOC will want an optional Zoekt code-search sidecar in v1.1+.

---

## ADR-005: Include Lightweight Verification Runner (`yo-runner`) & Protocol-Grade Agent Support (MCP + Evidence API) in v1.0; Defer Hosted Agent Dispatch & Full CD
- **Status:** Accepted
- **Why it matters:** Determines whether v1.0 ships in 5–6 months as a usable daily driver or stalls for 18+ months.
- **Alternatives considered:**
  1. *No CI and no agent features in v1.0:* Impossible to ship a working Speculative Landing Queue or differentiate from Gitea.
  2. *Full GitLab CI YAML engine + built-in cloud LLM agent runner in v1.0:* Massive security, cost, and engineering scope explosion.
- **Why this approach is preferable:** A minimal rootless-Docker `yo-runner` + Commit Status API powers the Speculative Landing Queue immediately, while Agent Identities + `pre-receive` path policies + MCP server + Evidence Bundles make Claude Code, Codex, and Cursor native citizens on day one without us hosting LLMs.
- **Tradeoffs introduced:** Teams needing complex multi-stage deployment pipelines keep an external CD webhook until v1.2; clicking "Assign to Agent" to spawn server-side sandboxes arrives in v1.1.

---

## ADR-006: Functional Source License (`FSL-1.1-Apache-2.0`) for Core + `Apache-2.0` for Ecosystem Tools
- **Status:** Accepted
- **Why it matters:** Protects commercial sustainability without triggering open-core paywall wars or enterprise AGPL bans.
- **Alternatives considered:**
  1. *MIT / Apache 2.0 everywhere:* Vulnerable to hyperscaler hosted free-riding; forces artificial open-core feature-gating.
  2. *AGPLv3 / GPLv3:* Frequently banned by enterprise legal departments.
  3. *BSL (4-year):* Complex custom grants and poor developer perception.
- **Why this approach is preferable:** FSL (proven by Sentry) lets us give away the full high-concurrency core for self-hosting while blocking competing SaaS wrappers, automatically converts to Apache 2.0 after 2 years, and avoids any future license rug-pull. Keeping the CLI, MCP server, Evidence schema, and `yo-runner` under pure Apache 2.0 maximizes ecosystem adoption.
- **Tradeoffs introduced:** Not OSI-approved during the initial 2-year window, which will draw criticism from FOSS purists (mitigated by upfront transparency and guaranteed 2-year Apache 2.0 conversion).

---

## ADR-007: Charge Per Human Seat Only — Unlimited AI Agents & $0/min Self-Hosted Runners
- **Status:** Accepted
- **Why it matters:** Aligns our business model with the future of software development and directly counters GitHub's most unpopular 2026 pricing moves.
- **Alternatives considered:**
  1. *Per-agent seat pricing or per-minute runner fees:* Punishes our core ICP for adopting high-concurrency agent workflows.
  2. *Pure Enterprise-only monetization (no Team tier):* Leaves a huge revenue gap between 10-person startups and Fortune 500 enterprises.
- **Why this approach is preferable:** Free up to 10 humans, $15/human/mo Team (11+ humans), $35/human/mo Enterprise, and $25/human/mo optional Dedicated Cloud makes adoption frictionless for startups and delivers an immediate net cost savings over GitHub + Graphite + Actions.
- **Tradeoffs introduced:** Requires enforcing fair-use/compute boundaries only on our optional Managed Cloud tier (self-hosted users bring their own compute).
