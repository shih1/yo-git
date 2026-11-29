# Deliverable 3: Product Specification (MVP v1.0)

> **Objective:** Define the smallest **genuinely usable** v1.0 product that a 5–30 person high-concurrency engineering team (humans + AI agents) can adopt as their daily private Git forge — without falling into the "rebuild all of GitHub + Linear + GitLab" trap.

---

## 1. MVP Scope Verdict: CI/CD & Agent Inclusion

A critical scoping decision from the brief is whether **CI/CD** and **Agent functionality** belong in v1.0.

### Decision: Include *Verification-Grade* CI Runner & *Protocol-Grade* Agent Support in v1.0; Defer Full DevOps Pipelines & Managed Agent Chatbots

* **Why it matters:** Without automated test verification, a Speculative Landing Queue cannot function, and without Agent Identities + Evidence Bundles, v1.0 is just "prettier Gitea" with no compelling reason to switch. Conversely, building a full GitLab CI clone or an in-browser AI IDE would triple time-to-ship.
* **Alternatives:**
  1. *Pure Git + PRs only (no CI, no agents):* Indistinguishable from Gitea/Forgejo; fails to test our core thesis.
  2. *Full GitLab CI + hosted LLM agent runtime in v1.0:* 18+ months to ship; massive security and maintenance surface area.
* **Why our approach is preferable:**
  - **CI/CD in v1.0:** Ship a dead-simple, zero-lock-in **Verification Runner (`yo-runner`)** executing repo-defined `.yo/checks.toml` (or standard shell/Docker commands) + a clean **Commit Status API** so teams can also plug in external runners/webhooks. This powers the Speculative Landing Queue on day one.
  - **Agents in v1.0:** Ship **Agent Identities**, **scoped path tokens**, the **Evidence Bundle API**, **Advisory Leases**, and a first-class **MCP (Model Context Protocol) server** so existing agents (Claude Code, Codex, Cursor, Aider) immediately become native citizens — without us building or hosting an LLM runtime in v1.0.
* **Tradeoffs:** Teams wanting complex multi-stage deployment pipelines (K8s rollouts, Helm charts, container registries) will temporarily keep an external CD tool or webhook integration until v1.2.

---

## 2. MVP v1.0 Feature List

### 2.1 Deployment & Operations
- **One-command install:** `curl -fsSL https://get.yo-git.dev | sh` or single `docker-compose.yml` (1 Go binary + embedded UI + PostgreSQL, or SQLite for solo/small teams).
- **Zero-downtime backup & restore:** `yo-git backup create --out backup.tar.zst` (consistent DB + Git repos + object blobs) and `yo-git backup restore`.
- **GitHub 1-click importer:** Import repos, branches, tags, open/closed issues, and open PRs via GitHub PAT so teams can trial `yo-git` in <5 minutes.
- **Health & diagnostics:** `/healthz`, `/readyz`, Prometheus `/metrics`, structured JSON logs.

### 2.2 Core Git & Repository Management
- Standard **Git over SSH** (built-in Go SSH server, no host `sshd` hacking) and **Git over HTTPS** (PAT / scoped agent token).
- Fast repository browser: file tree, syntax-highlighted code viewer, blame, commit history, branch/tag switcher.
- Path-based **Branch & File Protection Rules** (separate policies for `human` vs. `agent` principals).
- Webhooks (push, CP lifecycle, review, landing queue, issue events) with delivery logs and retry.

### 2.3 High-Concurrency Collaboration (The Wedge)
- **Change Proposals (CPs):** Create via `git push` (auto-link URL in push output), web UI, CLI, or MCP. Supports both flat single-branch CPs and **Stacked CPs** (parent-child chain).
- **Fast Review & Interdiffs:** Side-by-side & unified diffs, inline line/range comments, threaded resolution, **revision-to-revision interdiff** (only see what changed since your last review), and keyboard-driven triage (`j`/`k`, `a` approve, `c` comment, `e` queue to land).
- **Live Overlap & Contention Radar:** Real-time detection of overlapping file/line ranges across all open CPs and active agent leases, surfaced directly in the CP header, file tree, and MCP/CLI tools.
- **Speculative Landing Queue:** Queue approved CPs or entire stacks; server builds speculative merge refs, triggers `yo-runner` checks, evicts failing CPs automatically, and fast-forwards `main` atomically.
- **Lightweight Issues:** Fast Linear-style issue list (status, priority, assignee — human or agent, labels, 1:1 link to CPs).

### 2.4 First-Class Agent Infrastructure (v1.0)
- **Agent Identities:** Create named agent principals (`agent/claude-code`, `agent/codex`) linked to a human sponsor, with scoped repo/path permissions and rate/cost limits.
- **Evidence Bundle Ingestion:** REST + MCP endpoint (`POST /api/v1/cps/{id}/evidence`) to attach plan, reasoning summary, test matrix, screenshots/artifacts, model name, token count, and cost ($). Rendered in a dedicated structured **Verification Tab** above the raw diff.
- **Advisory Leases:** `acquire/heartbeat/release` leases on issues and file globs so concurrent agents don't stomp on each other.
- **Cost & Throughput Ledger:** Simple per-repo and per-agent dashboard showing CPs landed, revert/eviction rate, median review time, and total reported agent spend.

### 2.5 Auth & Administration
- Local email/password + Passkey/SSH key auth; OIDC login (Google/GitHub/Okta/Authentik) out of the box.
- Organizations, Teams, and Repository RBAC (Owner, Maintainer, Write, Triage, Read, Agent-Scoped).

---

## 3. Explicit Non-Goals for v1.0

To protect velocity and UX clarity, the following are **explicitly excluded** from v1.0:
- ❌ **Container / npm / PyPI / Maven package registries** (use existing registries or add in v1.2).
- ❌ **Wikis, Discussions forums, GitHub Pages hosting, or Releases/binary CDN**.
- ❌ **Full Project Management suite** (Roadmaps, Gantt charts, multi-team Cycles, time tracking — integrate with Linear via webhook/sync first).
- ❌ **In-browser LLM chat / hosted AI agent execution** (we coordinate *your* agents via MCP/API first; built-in sandboxed dispatch arrives in v1.1).
- ❌ **ActivityPub / federation** (we optimize for private high-concurrency teams, not federated social OSS).
- ❌ **Multi-region active-active Git clustering** (single-node vertical scaling handles 100+ concurrent devs/agents cleanly with `reftable` + NVMe; HA clustering is v2.0).
- ❌ **GitHub Actions YAML full-compatibility engine** (keep `.yo/checks.toml` minimal and fast in v1.0; evaluate Actions shim later).

---

## 4. Core User Journeys

### Journey 1: 5-Minute Self-Hosted Onboarding
1. Team lead runs `docker compose up -d` on a 4 vCPU / 4 GB RAM VPS ($20/mo).
2. Opens `https://git.company.internal`, creates Admin account + Org, pastes a GitHub PAT, and imports their primary monorepo.
3. Adds SSH keys for 8 engineers and creates 3 Agent Identities (`claude-backend`, `claude-frontend`, `codex-tests`) with path restrictions (`!infra/**`, `!auth/**`).

### Journey 2: High-Concurrency Human + Agent Slam (The "Aha!" Moment)
1. 6 engineers and 12 coding agents work on the same repo simultaneously.
2. `claude-backend` calls `yo-git` MCP `claim_task(issue=142, paths=["src/orders/**"])`.
3. `codex-tests` attempts to touch `src/orders/checkout.ts` — the MCP server immediately warns of the active lease and suggests stacking on `CP-88` or picking `issue=145` instead.
4. `claude-backend` pushes a 2-part stack (`CP-88` schema refactor → `CP-89` order endpoint) and attaches an **Evidence Bundle** (plan, 42/42 passing unit tests, curl trace, $0.84 cost).
5. Engineer `@maya` opens her keyboard-driven **Review Inbox**, presses `j` to open `CP-88`, inspects the green Evidence Bundle, reviews the clean 120-line diff, hits `a` (Approve) and `e` (Enqueue Stack).
6. **Speculative Landing Queue** merges `CP-88` + `CP-89` against the latest `main` in parallel with 4 other queued CPs, runs `yo-runner` verification, and lands the stack atomically with zero broken `main` commits.

### Journey 3: Fast Interdiff Iteration After Review Feedback
1. `@maya` requests a change on `CP-91` (a 400-line human+agent CP).
2. Author (or their agent) pushes a fix commit.
3. `@maya` returns to `CP-91`: the UI opens directly on **Rev 1 → Rev 2 Interdiff** (showing only the 18 changed lines), confirms tests are green, and enqueues to land in <15 seconds.

---

## 5. Acceptance Criteria (v1.0 Release Gate)

v1.0 is **not shippable** until every criterion below passes automated and dogfooding verification:

| Area | Acceptance Criterion |
|---|---|
| **Install & Footprint** | Fresh Docker Compose install boots healthy in `<15s`, idles at `<300 MB` RAM (app process), and completes a full backup + restore to a clean host with zero data loss. |
| **Git Compatibility** | Standard `git clone`, `git push`, `git pull`, `git fetch` over both SSH and HTTPS pass Git protocol test suite, including 50 concurrent pushes to distinct branches without lock errors. |
| **UX Speed** | P95 page navigation `<50ms` (client-cached), P95 diff render for a 1,000-line CP `<200ms`, full review+approve+enqueue possible via keyboard without touching a mouse. |
| **Stacks & Interdiffs** | A 4-CP stack can be pushed, reviewed with accurate Rev N → Rev N+1 interdiffs, and auto-restacked when CP #1 lands without corrupting refs. |
| **Overlap Radar** | Two open CPs modifying overlapping line ranges in the same file surface a live collision warning in `<2s` of push. |
| **Speculative Queue** | Under a simulated burst of 20 concurrent approved CPs (including 3 intentionally failing integration tests), the queue evicts the 3 bad CPs and lands all 17 valid CPs with `main` remaining green on every single commit. |
| **Agent Security & Evidence** | An agent token restricted to `src/**` is hard-rejected at the Git `pre-receive` hook if it attempts to modify `.yo/checks.toml` or push directly to `main`. Evidence Bundles render accurately with cost & verification status. |

---

## 6. Estimated Implementation Complexity (2–4 Engineer Team)

| Milestone | Scope | Est. Complexity | Est. Duration |
|---|---|---|---|
| **M1: Git Core & Auth** | Go SSH/HTTPS Git server (`reftable`), repo browser, Org/RBAC, 1-command Docker, backup/restore | Medium | 4–5 weeks |
| **M2: Change Proposals & Review UI** | CPs, stacks, revision interdiffs, Linear-fast SPA + keyboard triage, inline comments | High | 5–6 weeks |
| **M3: High-Concurrency Engine** | Live Overlap Radar, Speculative Landing Queue, lightweight `yo-runner`, Commit Status API | High | 5–6 weeks |
| **M4: Agent-Native Layer & Importer** | Agent Identities, path-scoped `pre-receive` enforcement, Evidence Bundle API/UI, MCP server, Advisory Leases, GitHub importer | Medium–High | 4–5 weeks |
| **M5: Hardening & Dogfooding** | Concurrency stress testing (50+ simulated agents), security audit, docs, beta polish | Medium | 3–4 weeks |
| **Total to Usable v1.0** | Self-hosted daily-driver beta | — | **~5–6 months** |
