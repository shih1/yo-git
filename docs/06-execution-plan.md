# Deliverable 6: Execution Plan & Phased Roadmap

> **Operating Rule:** Validate demand and concurrency ergonomics *before* spending 6 months writing a Git server. Every phase has explicit **Exit Criteria** and **Kill / Pivot Triggers**.

---

## 1. Phase 0: Pre-Build Validation (Weeks 1–3)

**Goal:** Prove that our target ICP (5–30 person high-concurrency human+agent teams) actually feels the pain acutely enough to switch — before writing production server code.

### Concrete Actions
1. **15 Structured Customer Interviews:** Talk to CTOs/Staff Engineers at AI-first startups (5–50 devs) and GitLab self-hosters. Ask about:
   - Weekly merge conflict / rebase time lost across humans + agents.
   - Current spend on GitHub + Actions/runners + Graphite/Mergify.
   - Willingness to run a 1-command Docker Compose forge on a $20/mo VPS or internal VPC.
2. **Interactive Clickable Prototype (No Backend):** Build a lightweight mock UI (or Figma/React demo) showing:
   - Keyboard-driven Review Inbox (`j/k`, `a`, `e`).
   - Stacked Change Proposals with Rev 1 → Rev 2 Interdiff.
   - Live Overlap Radar warning when two agents edit the same file.
   - Structured Agent Evidence Bundle (plan, test matrix, screenshots, cost).
3. **Design Partner Commitments:** Secure **3 written commitments** from real teams to pilot v0.5/v1.0 on a real non-trivial internal repo for 30 days.

### Phase 0 Exit / Kill Criteria
- ✅ **Proceed** if ≥3 teams commit to piloting and ≥60% of interviewees rank *high-concurrency review/merge/agent coordination* as a top-3 engineering bottleneck.
- 🛑 **Pivot** if interviewees want the *Overlap Radar + Evidence Bundles + Speculative Queue* strictly as a **self-hosted overlay on GitHub** rather than replacing Git hosting (in which case, pivot v1 to a self-hosted coordination proxy before owning Git storage).

---

## 2. Phase 1: MVP v1.0 — Usable Daily Driver (Months 1–6)

**Team Assumption:** 2–4 senior engineers (1–2 Go/Git/Systems, 1–2 TypeScript/UX/Realtime).

### Milestone 1.1: Git Core, Auth & 1-Command Ops (Weeks 4–8)
- Go single binary + PostgreSQL 16 + `goose` migrations + embedded SQLite solo mode.
- Built-in SSH server (`golang.org/x/crypto/ssh`) + Git Smart HTTP backed by real `git` (`--ref-format=reftable`).
- Per-repo bounded concurrency coordinator + `pre-receive` hook framework.
- Orgs, Teams, RBAC, Local + OIDC auth, `docker-compose.yml`, `yo-git backup create/restore`.
- **Exit Check:** 50 concurrent `git push` stress test passes with zero lock errors; idle RAM `<250 MB`.

### Milestone 1.2: Change Proposals, Stacks & Linear-Fast UI (Weeks 9–14)
- Change Proposal data model (`change_id_key`, `parent_cp_id`, `cp_revisions`).
- Server-side interdiff computation (Rev N → Rev N+1) and automatic server-side stack restacking.
- Embedded React/TS SPA with local cache, SSE live updates, `Cmd+K` palette, keyboard-first Review Inbox, side-by-side/unified diffs, inline threaded comments, and lightweight Issues.
- **Exit Check:** P95 navigation `<50ms`; full 3-CP stack review and interdiff cycle completes keyboard-only.

### Milestone 1.3: High-Concurrency Engine (Weeks 15–20)
- **Live Overlap & Contention Radar:** `post-receive` diff range extraction into GiST-indexed `cp_touched_ranges` + real-time SSE collision alerts.
- **Speculative Landing Queue:** Parallel speculative merge refs (`refs/yo/queue/*`), automatic eviction on failure, atomic CAS fast-forward to `main`.
- **Verification Runner (`yo-runner`):** Rootless Docker container execution for `.yo/checks.toml` + Commit Status API + Webhooks.
- **Exit Check:** 20-CP concurrent burst (with 3 failing tests) lands all 17 valid CPs atomically with zero broken `main` commits.

### Milestone 1.4: Agent-Native Layer & GitHub Importer (Weeks 21–24)
- First-class `agent` principals with human sponsors and path-based `pre-receive` policy enforcement.
- **Evidence Bundle API & Verification Tab UI** (plan, test matrix, blob screenshots, model/cost/duration).
- **Advisory Leases** + official **Apache-2.0 MCP Server** (tested with Claude Code, Codex, and Cursor).
- 1-click GitHub Importer (repos, branches, issues, open PRs) + optional outbound `main` mirror.
- **Exit Check:** Dogfood `yo-git` to build `yo-git` itself with 3 humans + 10 concurrent agents for 2 full weeks.

### Milestone 1.5: Beta Hardening & Public Launch (Weeks 25–26)
- Security audit of SSH/HTTPS auth, `pre-receive` policy enforcement, and `yo-runner` container isolation.
- Publish docs, Coolify/Hetzner 1-click templates, and launch to design partners + HN/Lobsters/Reddit.

---

## 3. Phase 2: Agent Dispatch & Team Velocity — v1.1–v1.2 (Months 7–10)

Prioritized strictly by design-partner pull:
1. **Built-in Sandboxed Agent Dispatch:** Assign an Issue directly to `@agent/claude-code` or `@agent/codex` → `yo-git` spins up an isolated gVisor/Firecracker workspace, streams live execution logs, pushes a stacked CP with an Evidence Bundle, and alerts the human sponsor for review.
2. **Linear & Slack Two-Way Sync:** Keep Linear as the org issue tracker for teams not ready to migrate PM workflows.
3. **Trigram & Symbol Code Search:** Optional embedded Zoekt sidecar for instant sub-100ms repo-wide search.
4. **Enterprise Auth & Governance:** SAML 2.0 / SCIM, immutable Audit Log exports, org-wide agent spend caps.
5. **Managed Dedicated Cloud (Beta):** Automated single-tenant provisioning with 1-click snapshot export.

---

## 4. Phase 3: Scale & Ecosystem — v2.0 (Months 11–18)

- **Horizontal Git Scaling:** Stateless frontend replicas + sharded Git storage nodes over gRPC + S3 blob backend.
- **Kubernetes Auto-Scaling Runner Pools** with warm Firecracker microVM pools for sub-second CI/agent boot.
- **Cross-Repo Change Proposals:** Atomic multi-repo stacks for microservices teams.
- **Optional GitHub Actions Compatibility Layer** (only if enterprise adoption demands it).

---

## 5. Key Risks & Mitigations Summary

| Risk | Likelihood | Impact | Concrete Mitigation |
|---|---|---|---|
| **Scope creep into "rebuild all of GitHub + Linear"** | High | Fatal | Enforce §3 Non-Goals ruthlessly; reject any feature that doesn't improve high-concurrency review, landing, or 1-command ops in v1.0. |
| **Server-side stack restacking creates subtle Git edge cases** | Medium | High | Use real `git merge-tree --write-tree` (in-memory three-way merge without worktrees); fall back gracefully to clear conflict markers & notifications rather than silent corruption. |
| **Cursor + Graphite launches self-hosted or agent-agnostic tier** | Medium | High | Move fast to own the **agent-agnostic + sovereign self-hosted** position; build native MCP + `jj` support that Cursor won't prioritize for rival models (Claude Code / Codex). |
| **Low conversion from Free Self-Hosted to Paid Team** | Medium | Medium | Ensure Team ($15/human/mo) delivers unmistakable value at 11+ humans (agent spend/governance policies, Linear sync, analytics) while Managed Cloud captures ops-averse teams early. |
