# Deliverable 2: Product Strategy

> **Working Codename:** `yo-git` (placeholder; brand naming options deferred until launch).  
> **Core Thesis:** Modern software development is shifting from *sequential human PRs* to **high-concurrency collaboration where many humans and autonomous AI agents slam the same codebase simultaneously**. The winning developer platform is **self-hosted by default, Linear-fast, Git-native, and built from day one as the coordination layer for concurrent human + agent code production**.

---

## 1. Positioning Statement

**For** high-velocity engineering teams (5–150 developers) whose humans and AI coding agents slam the same private repositories concurrently,  
**`yo-git`** is a **self-hosted, lightweight, Linear-fast developer platform**  
**that** replaces chaotic flat Pull Requests with **stack-aware Change Proposals, live file-overlap detection, speculative landing queues, and first-class agent observability** — deployable in one command on your own infrastructure.  
**Unlike** GitHub (bloated, unreliable under AI commit load, taxing self-hosted runners), GitLab (16 GB ops-heavy monolith), Gitea/Forgejo (dated 2016 UX with zero concurrency or agent primitives), or Graphite (proprietary GitHub overlay acquired by Cursor),  
**`yo-git`** gives you **full infrastructure ownership, agent-agnostic freedom (Claude Code, Codex, Cursor, local models), and sub-50ms collaborative UX**.

---

## 2. Ideal Customer Profile (ICP)

### Primary ICP (Wedge): High-Velocity, AI-Native Private Engineering Teams
- **Size:** 5–50 engineers running 10–200+ concurrent coding agent sessions/day on a shared monorepo or core service repos.
- **Profile:** AI-first startups, seed–Series B product teams, dev-tools companies, fintech/healthtech/defense teams with strict source-code privacy.
- **Current stack:** Linear (issues) + GitHub + Graphite/Mergify (duct-taped on) + Claude Code / Codex / Cursor.
- **Acute pain:** Merge skew, rebase thrashing, reviewers drowning in unverified AI diffs without context, GitHub Actions outages/runner taxes, and reluctance to ship proprietary code + agent reasoning traces to Microsoft/Cursor clouds.

### Secondary ICP (Expansion): Privacy-Conscious Mid-Market & Regulated Engineering Orgs
- **Size:** 50–500 engineers currently suffering through self-hosted GitLab's 16 GB+ maintenance burden or Bitbucket Data Center's cost and sluggishness.
- **Trigger:** Want modern UX, native merge queues, and controlled internal agent deployment (with audit trails, SSO, and cost caps) inside their VPC.

### Explicit Non-ICP (Initially)
- **Public open-source communities** (GitHub's social discovery moat is too strong for v1; support public read-only mirrors later, not as the wedge).
- **Zero-budget homelab hobbyists** (Forgejo already serves this segment well and monetization is near zero; they are welcome to use our free self-hosted tier, but we do not design the roadmap around homelab feature requests).

---

## 3. Product Principles (Opinionated Tradeoffs)

1. **High-Concurrency by Default:** Assume 20 humans and 50 agents are touching the same repo at the same time. Every UI surface must show *what is colliding right now*, *what depends on what*, and *what is safe to land*.
2. **One-Command Self-Hosting, Zero Ops Tax:** `docker compose up` or a single binary + PostgreSQL (or embedded SQLite for <10 devs) running in **<300 MB idle RAM**. Automated backups, atomic upgrades, and zero mandatory external telemetry.
3. **Linear-Class Speed & Keyboard Ergonomics:** Sub-50ms client navigation via local sync/cache, `Cmd+K` command palette, `j/k` diff and inbox triage, instant optimistic updates, zero visual clutter.
4. **100% Standard Git Wire Compatibility + Progressive Enhancement:** Never break `git clone/push/pull` over SSH/HTTPS. Standard Git users work seamlessly; `jj` (Jujutsu) and our optional thin CLI unlock effortless stacking and Change-ID tracking.
5. **Agent-Agnostic First-Class Citizenship:** Never lock users into a proprietary LLM or chatbot sidebar. Any agent (Claude Code, Codex, Cursor, Aider, CI scripts) connects via standard Git + scoped API/MCP credentials, gets a real identity, and attaches structured verification evidence to its work.

---

## 4. The Differentiating Abstraction: Change Proposals (CPs) & High-Concurrency Coordination

GitHub's Pull Request was invented in 2008 for a single human pushing a branch once a day. When 15 humans and 40 agents slam a codebase concurrently, flat PRs fail in four ways:
1. **No dependency graph:** Large tasks can't be cleanly split into reviewable stacks without manual base-branch surgery.
2. **Blind collisions:** Two humans or agents edit the same files/symbols simultaneously and only discover the conflict hours later at merge time.
3. **Diffs without proof:** A 600-line AI-generated diff gives a reviewer *what* changed, not *why*, *what was tested*, *what broke and was fixed*, or *what it cost*.
4. **Main-branch thrashing:** Concurrent merges create merge skew where each PR passes CI alone but breaks `main` together.

### Recommendation: Extend (Do Not Replace) PRs with Stack-Aware **Change Proposals**

* **Why it matters:** Replacing Git branches breaks every IDE, CI tool, and developer muscle memory. Extending PRs into Change Proposals preserves 100% Git compatibility while solving all four high-concurrency failure modes.
* **Alternatives considered:**
  1. *Pure GitHub-style flat PRs* (Gitea/Forgejo): Zero differentiation; fails under high concurrency.
  2. *Pure Gerrit patch-sets* (`refs/for/<branch>` only): Great interdiffs, but hostile UX and breaks standard branch-based workflows.
  3. *Proprietary non-Git VCS*: Instant adoption killer.
* **Why our approach is preferable:** Under the hood, a Change Proposal maps cleanly to a standard Git branch (or `jj` Change-ID ref). On top of it, `yo-git` adds four native coordination primitives:

#### Primitive 1: Native Stacks & Revision Interdiffs
- Every CP has a stable **Change ID** (honoring `jj` Change-IDs or git commit trailers, or auto-assigned by the server).
- CPs can declare a parent CP (`stack: CP-101 -> CP-102 -> CP-103`).
- Reviewing a revised CP defaults to **interdiff** (what changed since you last reviewed, not the entire 500-line diff again).
- When `CP-101` lands, `yo-git` automatically restacks `CP-102` and `CP-103` server-side (or flags exact conflict hunks cleanly).

#### Primitive 2: Live Overlap & Contention Radar
- As humans and agents push WIP branches or claim tasks, `yo-git` maintains a lightweight **file & hunk-range overlap index** across all active CPs and active agent leases.
- In the UI (and via CLI/MCP query before an agent starts editing), contributors see a real-time badge: *"Warning: `auth/session.go:40-115` is actively being modified by `@alice` (CP-204) and `agent/claude-03` (CP-209)."*
- Eliminates wasted hours and wasted LLM tokens spent on conflicting parallel edits.

#### Primitive 3: Agent Evidence Bundles (Structured Verification)
Instead of dumping a raw diff and an unstructured markdown wall, any CP (especially agent-authored ones) accepts a structured **Evidence Bundle** via API/CLI/MCP:

| Field | Purpose for Reviewer |
|---|---|
| **Task & Acceptance Criteria** | Links directly to the originating Issue/Task and its checklist. |
| **Plan & Reasoning Summary** | Concise structured steps the agent took + key tradeoffs/alternatives rejected. |
| **Verification Matrix** | Exact commands run (`go test ./...`, `playwright`, lint), exit codes, durations, and log links. |
| **Visual Artifacts** | Screenshots, terminal recordings, or before/after UI diffs stored in local object storage. |
| **Provenance & Cost** | Agent identity (`agent/claude-code`), model ID, token count, compute cost ($), wall-clock duration, and session trace link. |

Reviewers can filter their inbox to **"Verified & Ready"** (all tests green, zero overlap conflicts, evidence bundle attached) and approve in seconds.

#### Primitive 4: Speculative Stack-Aware Landing Queue
- Approved CPs (or entire approved stacks) enter the **Landing Queue** instead of clicking "Merge" directly into `main`.
- The queue tests batches speculatively on ephemeral merge commits (`main + CP-1`, `main + CP-1 + CP-2`, `main + CP-1 + CP-2 + CP-3`) in parallel.
- If `CP-2` fails, it is evicted cleanly while `CP-1` lands and `CP-3` is re-evaluated against `main + CP-1` automatically.
- `main` **never** breaks, even with 50 merges/hour.

* **Tradeoffs introduced:** Adds server-side merge/restack orchestration and an overlap-indexing worker; requires educating standard Git users on optional stacking ergonomics (mitigated by making flat single-CP workflows work identically to GitHub PRs by default).

---

## 5. Multi-Agent Coordination Model

When 20+ agents run concurrently on a repo, the platform must enforce safety without slowing humans down:

1. **First-Class Agent Identities:** Distinct principal type (`principal_type = agent`) with cryptographically signed commits, visible bot/agent badges, and an accountable human **sponsor/owner**.
2. **Fine-Grained Capability Scopes:** Agents cannot push to `main`, modify `.github/`/CI configs, or touch `auth/`/`billing/` unless explicitly permitted by path-based policy rules.
3. **Advisory File/Task Leases:** Before an agent spawns a worktree, it calls `yo-git lease acquire --task T-42 --paths "src/billing/**"`. Other agents querying the MCP server see active leases and automatically pick non-overlapping tasks or stack cleanly on top of the active CP.
4. **Human Approval Gates & Blast-Radius Rules:** Policy-driven review requirements (e.g., auto-merge low-risk dependency/test updates with green CI + evidence bundle; require 1 human approval for app logic; require 2 human approvals for security/schema paths).

---

## 6. Module Phasing Strategy (Now vs. Later)

| Module | v1.0 MVP (Now) | v1.1 – v1.2 (Fast Follow) | v2.0+ (Scale & Enterprise) |
|---|---|---|---|
| **Repo Management** | Git SSH/HTTPS, browsing, blame, history, branch/path protection, GitHub 1-click importer | LFS, code search (symbol/trigram), repo mirroring | Multi-node Git replication, geo-caching |
| **Collaboration** | **Change Proposals**, native stacks, interdiffs, inline review, **Overlap Radar**, lightweight Issues | Threaded Discussions, rich Linear-like keyboard triage across org | Cross-repo stacks |
| **Landing & CI/CD** | **Speculative Landing Queue**, webhook + lightweight self-hosted verification runner (`yo-runner`) | Full DAG pipelines, artifact caching, Docker/Firecracker sandboxes | Auto-scaling K8s runner pools |
| **AI Agent Infra** | **Agent Identities**, scoped tokens, **Evidence Bundle API & MCP server**, task/file leases, cost ledger | Built-in sandboxed agent dispatch (trigger Claude Code/Codex from an Issue), live session streaming | Org-wide model spend budgets, compliance replay |
| **Project Mgmt** | Fast Issues, labels, status states, 1:1 Issue ↔ CP linking | Kanban boards, Cycles/Sprints, Linear two-way sync | Roadmaps, multi-team initiatives |
| **Administration** | Local auth + OIDC/OAuth, Orgs/Teams, RBAC, 1-command backup/restore | SAML SSO, immutable Audit Logs, SCIM | Air-gapped enterprise bundles, SOC2 packs |
