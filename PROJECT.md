# Project Ledger (`PROJECT.md`)

> Persistent source of truth for the `yo-git` blueprint: core thesis, verified facts vs. working hypotheses, explicit assumptions, open questions, and rejected alternatives.

---

## 1. Core Thesis & Current Status

- **Thesis:** Developers and AI coding agents are moving from sequential PRs to **high-concurrency collaboration** (many humans + dozens of agents slamming the same codebase simultaneously). A **lightweight (<300 MB RAM), 1-command self-hosted, Linear-fast Git platform** with native **stacked Change Proposals, live file-overlap radar, speculative landing queues, and first-class agent observability** can win private high-velocity engineering teams away from GitHub and GitLab.
- **Current Stage:** Blueprint Complete (Deliverables 1–6 locked). **Zero production application code written yet**, per §11.
- **Next Gate:** Execute **Phase 0 Pre-Build Validation** (15 ICP interviews + clickable prototype + 3 design partner commitments) before starting Milestone 1.1.

---

## 2. Verified Facts vs. Working Hypotheses

### Verified Facts (2025–2026 Research)
- GitHub commit volume surged to **~275M commits/week** in early 2026 amid AI agent adoption, causing widespread Actions/PR/Webhook capacity incidents.
- GitHub introduced **self-hosted runner fees ($0.002/min)** and tied automated review features to Actions minutes, driving developer backlash.
- **Cursor acquired Graphite** in late 2025, validating stacked diffs + merge queues + AI agents as the central workflow battleground.
- **GitLab** single-node reference requires **8 vCPU / 16 GB RAM** (~5.5 GB idle), driving small/mid teams to seek lighter alternatives.
- **Gitea & Forgejo** run in **~100–150 MB idle RAM** as single Go binaries, proving the operational viability of a Go-based self-hosted forge, but lack modern realtime UX, stacked changes, merge queues, and agent-native primitives.
- **OneDev** introduced native AI teammates on a self-hosted forge, validating early demand, though constrained by its JVM stack, custom CI syntax, and utilitarian UI.
- **Git `reftable`** solves traditional `packed-refs` lock contention under high-concurrency writes.
- **Sentry's FSL (2-year conversion to Apache 2.0)** demonstrated a viable alternative to open-core paywalls and 4-year BSL licenses.

### Working Hypotheses (Must Validate in Phase 0)
- **H1:** Private AI-native teams (5–50 engineers) feel high-concurrency merge/review/agent coordination pain acutely enough to self-host a 1-command forge rather than staying on GitHub + Graphite.
- **H2:** A structured **Agent Evidence Bundle** (plan, test matrix, artifacts, cost) + **Rev N → Rev N+1 Interdiff** cuts human review time on agent-authored code by >50%.
- **H3:** **Advisory Leases + Live Overlap Radar** measurably reduces wasted agent runs and merge conflicts when 10+ agents work concurrently on one repo.
- **H4:** Charging per **human seat** ($15/mo Team) with **unlimited AI agents** converts 11+ person self-hosted teams without requiring open-core crippling of core collaboration features.

---

## 3. Explicit Assumptions

- **Founding Team Posture:** 2–4 senior engineers (viable to start solo/bootstrapped through Phase 0 and M1.1, scaling to a small team).
- **Target Deployment Environment:** Linux x86_64/arm64 VPS or private VPC with Docker Compose (default) or standalone binary + PostgreSQL 16.
- **Working Name:** `yo-git` is a placeholder codename; final brand/domain selection happens prior to public beta launch.
- **Client Interoperability:** Standard Git (SSH/HTTPS) is mandatory; `jj` (Jujutsu) and our optional thin CLI provide progressive enhancement.

---

## 4. Open Questions (To Resolve in Phase 0)

1. **Forge vs. Self-Hosted Overlay Pivot Check:** Do design partners strongly prefer replacing GitHub storage outright (with optional outbound mirror), or would 80% only adopt if it runs as a self-hosted coordination proxy *in front of* GitHub first?
2. **Solo/Free Seat Cap:** Should the Self-Hosted Free tier cap at **10 humans**, **15 humans**, or be **unlimited humans** with monetization strictly on Team/Enterprise governance + Managed Cloud? (Test pricing sensitivity in Phase 0 interviews.)
3. **CI Spec Ergonomics:** Should `.yo/checks.toml` be our minimal v1 format, or should we support a strict subset of GitHub Actions YAML from day one to lower migration friction?
4. **Windows / macOS Runner Support:** Are v1 design partners 100% Linux-containerized for CI verification, or do any require native macOS/iOS runners?

---

## 5. Rejected Alternatives

| Alternative | Why Rejected |
|---|---|
| **Forking Gitea or Forgejo** | Inherits a 10-year-old server-rendered HTML/Go monolith architecture, flat PR data model, and legacy UX debt; harder to retrofit Linear-class realtime sync, native stacks, and `reftable` concurrency than building a clean Go core. |
| **Pure GitHub-clone MVP (no CI, no agents)** | Zero differentiation against Forgejo/Gitea; fails to test our core high-concurrency thesis. |
| **Full GitLab CI + hosted LLM agent IDE in v1.0** | 18+ month scope explosion; huge security surface area before proving core market pull. |
| **Pure MIT / Apache 2.0 for core server** | Exposes the managed-hosting business to cloud hyperscaler free-riding and forces artificial open-core feature gating. |
| **AGPLv3 for core server** | Triggers blanket legal bans in mid-market and enterprise engineering orgs, choking bottom-up adoption. |
| **Targeting public OSS projects as the v1 wedge** | GitHub's network effects (stars, discovery, contributor graph) are insurmountable for a v1 startup; private high-concurrency teams are a far better wedge. |
| **Building a proprietary non-Git VCS** | Breaks every IDE, CI tool, and developer workflow; we instead stay 100% Git wire-compatible and progressively enhance for `jj`. |
