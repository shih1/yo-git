# Deliverable 1: Market Research & Competitive Landscape

> **Scope:** Competitive audit of 8 established Git platforms + emerging high-concurrency and agent-native entrants, grounded in 2025–2026 developer sentiment (Hacker News, Reddit, official docs). Explicitly separates **Verified Facts** from **Hypotheses / Assumptions**, and steel-mans the strongest reasons this product could fail.

---

## 1. Executive Synthesis: The "AI Commit Tsunami" & High-Concurrency Breakdown

The thesis **"developers should own their development infrastructure"** is necessary, *not* sufficient. Developers have complained about GitHub since the 2018 Microsoft acquisition, yet GitHub's market share remained dominant because network effects and zero-ops convenience beat ideological annoyance.

What changed in 2025–2026 is **structural**:

1. **High-concurrency AI + human slamming broke traditional PR workflows (Verified):** GitHub engineering reported commit volume surging from ~1B total commits in 2025 to **~275M commits/week by early 2026**, driven by 24/7 autonomous coding agents (Claude Code, Codex, Cursor background agents) firing parallel branches, PRs, API calls, and CI runs ([Reddit / HN discussion of GitHub 2026 scale shock](https://www.reddit.com/r/softwaredevelopment/)). This triggered hundreds of capacity-related incidents across Actions, PRs, and Webhooks.
2. **Self-hosted runner monetization broke trust (Verified):** GitHub introduced per-minute fees on self-hosted runners ($0.002/min) and tied automated code review features to Actions minute consumption, triggering sharp backlash on HN and Reddit among teams scaling CI and agent workloads ([HN / Reddit Actions pricing threads](https://news.ycombinator.com/)).
3. **Stacked diffs + merge queues moved from niche to mandatory (Verified):** Cursor acquired **Graphite** in late 2025 to unify AI coding agents with stacked PRs and stack-aware merge queues ([treq.dev](https://treq.dev/), [Graphite](https://graphite.com/)). Simultaneously, **Jujutsu (`jj`)** and **GitButler** surged in adoption because standard Git branch/rebase workflows collapse when humans and agents slam the same repo concurrently.
4. **Self-hosted alternatives are bifurcated (Verified):** Teams choosing self-hosting face a false binary:
   - **Heavy enterprise monoliths (GitLab):** 8–16 GB RAM recommended baseline, ~5.5 GB idle, painful upgrades, Ruby/Omnibus ops toil ([GitLab Reference Architecture](https://docs.gitlab.com/ee/administration/reference_architectures/)).
   - **Lightweight GitHub-2016 clones (Gitea / Forgejo):** ~100–150 MB idle RAM, single Go binary, great ops — but dated UX, weak high-concurrency coordination (no native stacked-change review, no speculative landing queue, no real-time presence/overlap awareness, no agent-native primitives).

**The Gap:** Nobody has built a **lightweight, 1-command self-hosted forge** with **Linear-grade UX**, designed natively for **many humans and AI agents slamming the same codebase simultaneously**.

---

## 2. Deep Competitive Analysis (8 Required Platforms)

### 2.1 GitHub
* **What users love (Verified):** Unmatched network effects (open-source discovery, contributor identity, GitHub Actions marketplace), zero-ops SaaS, universal third-party integrations, familiar PR workflow.
* **What users complain about (Verified):**
  * **Reliability degradation:** Frequent Actions/PR/Webhook outages under 2025–2026 AI commit volume.
  * **UX clutter & sluggishness:** Aggressive Copilot UI injection, slow PR diff rendering on large changes, broken notification triage, deprioritized core bug fixes.
  * **Pricing friction:** Self-hosted runner fees ($0.002/min), Actions minute burn from automated reviews, steep Enterprise Cloud/Server pricing.
  * **High-concurrency failure:** Flat PRs with no native stacking; basic Merge Queue lacks deep interdiff/stack ergonomics without third-party bolt-ons (Graphite, Mergify).
* **What they do exceptionally well:** Ecosystem gravity, Actions ecosystem, security/Dependabot defaults, identity/OAuth ubiquity.
* **What they intentionally do not support:** Lightweight self-hosting (GitHub Enterprise Server requires heavy appliance VMs and enterprise contracts), deep stacked-diff native UX, non-Microsoft-cloud independence.
* **Business model:** Freemium SaaS (Free, Team, Enterprise Cloud/Server) + usage-based compute (Actions, Codespaces, LFS) + AI seats (Copilot).
* **Technical architecture:** Legacy Ruby on Rails monolith + Go/Rust microservices, Azure infrastructure, Spokes (replicated Git storage), MySQL/Vitess.
* **Deployment & maintenance:** Zero-ops on SaaS; heavy VM appliance with enterprise licensing on GHES.
* **Differentiation opportunity:** Speed (Linear-class UI), zero per-minute tax on your own compute/agents, native stacked changes + live contention awareness, and full data/agent-trace ownership.

### 2.2 GitLab
* **What users love (Verified):** True all-in-one DevSecOps platform (Git, best-in-class integrated CI/CD, container/package registries, Merge Trains, security scanning, issue/epic boards), mature self-hosted story.
* **What users complain about (Verified):**
  * **Extreme resource footprint:** Official single-node reference recommends **8 vCPUs / 16 GB RAM** (8 GB floor); default installs consume **~5.5 GB RAM idle** and OOM on 4 GB VPSs ([GitLab docs](https://docs.gitlab.com/ee/administration/reference_architectures/)).
  * **Upgrade & security patch toil:** Major upgrades risk DB migration downtime; constant high-severity security advisories across bundled components (Ruby/Puma, Sidekiq, Gitaly, PostgreSQL, Redis, NGINX).
  * **UI bloat:** Enterprise-heavy navigation with hundreds of settings and sluggish page loads.
* **What they do exceptionally well:** Integrated CI/CD, Merge Trains (speculative merge queues), Gitaly/Praefect Git scaling architecture, enterprise compliance.
* **What they intentionally do not support:** Featherweight/single-binary deployment, minimalist UX, agent-first change abstractions (Duo is bolted onto traditional MRs).
* **Business model:** Open-core (MIT-licensed Community Edition + proprietary Premium/Ultimate enterprise tiers) + SaaS + GitLab Duo AI add-ons.
* **Technical architecture:** Ruby on Rails monolith + Go (**Gitaly** for Git RPCs, **Workhorse** HTTP proxy, **GitLab Runner**) + Vue frontend + PostgreSQL + Redis.
* **Deployment & maintenance:** Omnibus Linux package / Docker / Helm charts; operationally heavy for teams <50 engineers.
* **Differentiation opportunity:** Deliver GitLab's Merge Trains and integrated CI discipline at **1/15th the RAM footprint** and **10x better UX**, with native multi-agent coordination.

### 2.3 Gitea
* **What users love (Verified):** Single Go binary, boots in <1 second, **~100–150 MB idle RAM** (runs on a $5 VPS or Raspberry Pi), GitHub-familiar UI, GitHub Actions-compatible CI (`act_runner`), built-in package registries.
* **What users complain about (Verified):**
  * **Governance distrust:** Transfer of control to commercial entity (Gitea Ltd. / CommitGo, Inc.) + CLA requirement for MIT code triggered the 2022 Forgejo fork ([Forgejo FAQ](https://forgejo.org/)).
  * **Dated UX:** Feels like a 2016 GitHub clone; lacks real-time interactivity, keyboard-first triage, and modern review ergonomics.
  * **No high-concurrency workflow primitives:** No native stacked PRs, no speculative merge queue, no live file-overlap/conflict radar, no agent identity/execution layer.
* **What they do exceptionally well:** Featherweight self-hosting, easy migration from GitHub, low-barrier GitHub Actions compatibility.
* **What they intentionally do not support:** ActivityPub federation (unlike Forgejo), radically rethinking the PR abstraction, Linear-grade realtime UX.
* **Business model:** Open-core (MIT core + CLA) with commercial enterprise support, proprietary enterprise features, and Gitea Cloud SaaS.
* **Technical architecture:** Monolithic Go binary + server-rendered HTML/Vue/JS frontend + SQLite/PostgreSQL/MySQL + external `act_runner`.
* **Deployment & maintenance:** Best-in-class simplicity (single binary or 15-line `docker-compose.yml`).
* **Differentiation opportunity:** Match Gitea's operational lightness while leapfrogging its 2016 UX and building for high-concurrency human+agent teams.

### 2.4 Forgejo
* **What users love (Verified):** Community-owned non-profit governance under **Codeberg e.V.**, strict **GPLv3+** copyleft with no CLA and no enterprise feature-gating, LTS release branches, public-interest security disclosures, ~100–150 MB idle RAM, Forgejo Actions, and NLnet-funded ActivityPub/ForgeFed federation ([Forgejo](https://forgejo.org/)).
* **What users complain about (Verified):** Inherits Gitea's dated GitHub-clone UX; slower product velocity on modern team/AI workflows due to ideological focus on federation and non-profit minimalism; lacks stacked diffs, merge queues, and agent-native tooling.
* **What they do exceptionally well:** Trustworthy FOSS governance, zero vendor lock-in, ultra-lightweight deployment, LTS stability.
* **What they intentionally do not support:** Commercial open-core paywalls, AI-native agent orchestration (actively skeptical of centralized AI trends), SaaS-driven productization.
* **Business model:** Non-profit (Codeberg e.V.), donations, and public grants (e.g., NLnet).
* **Technical architecture:** Single Go binary (hard fork of Gitea), SQLite/PostgreSQL/MySQL, `forgejo-runner`, experimental ActivityPub federation.
* **Deployment & maintenance:** Effortless single binary / Docker Compose, identical lightness to Gitea.
* **Differentiation opportunity:** Forgejo owns the *ideological FOSS/homelab* wedge; it will **not** build the opinionated, hyper-fast, AI-agent-native collaborative platform for high-velocity engineering teams.

### 2.5 OneDev
* **What users love (Verified):** Surprising feature density on a single modest node — built-in CI/CD, Kanban boards, symbol-aware code search/navigation, and recently **native AI coding agents as teammates** (assignable to issues, able to review PRs, open workspaces, and auto-fix failed builds) ([HN / Reddit OneDev reviews](https://news.ycombinator.com/)).
* **What users complain about (Verified):** Java/JVM footprint is heavier than Go (though far lighter than GitLab); proprietary/unique Build Spec syntax instead of standard CI formats; smaller community/ecosystem; utilitarian UI that lacks Linear-level polish.
* **What they do exceptionally well:** Integrating CI/CD, code intelligence, project management, and early AI-teammate workflows into a single self-hosted package.
* **What they intentionally do not support:** GitHub Actions YAML compatibility (uses its own Build Spec), stacked-diff/high-concurrency merge queues, decentralized federation.
* **Business model:** Open-core (MIT core + paid Enterprise Edition for HA clustering, SAML/SSO, audit, advanced AI/enterprise features).
* **Technical architecture:** Java (Wicket/Jetty) + Go agents/runners, embedded or external DB, built-in Lucene/symbol indexing.
* **Deployment & maintenance:** Single Docker container for small setups; Kubernetes/Helm for HA.
* **Differentiation opportunity:** OneDev validates demand for "all-in-one self-hosted + AI teammates," but its Java stack, custom CI syntax, utilitarian UI, and lack of high-concurrency stacking/merge-queue primitives leave a wide opening for a faster, cleaner, modern entrant.

### 2.6 Bitbucket (Atlassian)
* **What users love (Verified):** Deep Jira/Confluence integration (automated branch/PR/issue linking), familiar PR UI for corporate/non-dev stakeholders, cheap entry Cloud pricing (Free up to 5 users; Standard ~$3.65/user/mo; Premium ~$8/user/mo) ([Atlassian](https://www.atlassian.com/software/bitbucket/pricing)).
* **What users complain about (Verified):** Viewed as a corporate default rather than a loved developer tool; sluggish UX; surprise overage fees on Pipelines minutes ($10/1,000 min) and LFS; Data Center self-hosting costs thousands/year in tiered blocks and is heavy to run.
* **What they do exceptionally well:** Enterprise Atlassian ecosystem integration and procurement-friendly compliance.
* **What they intentionally do not support:** Open-source self-hosting, lightweight single-server ops, modern stacked-diff or agent-native workflows.
* **Business model:** Proprietary SaaS + expensive enterprise Data Center licenses.
* **Technical architecture:** Multi-tenant Atlassian Cloud or clustered Java Data Center servers; Bitbucket Pipelines.
* **Deployment & maintenance:** Zero-ops Cloud; complex enterprise Java clustering for Data Center.
* **Differentiation opportunity:** Zero developer love; teams escaping Jira+Bitbucket for Linear+modern Git are natural targets, though enterprise procurement inertia is high.

### 2.7 SourceHut
* **What users love (Verified):** Blazing fast, zero-JavaScript/zero-tracking HTML, Unix modularity (`git.sr.ht`, `todo.sr.ht`, `lists.sr.ht`, `builds.sr.ht`), 100% open source, principled privacy, transparent pay-what-you-can pricing ($4–$12/mo) ([SourceHut](https://sourcehut.org/)).
* **What users complain about (Verified):** Email-driven patch workflow (`git send-email`) is alien to 95%+ of modern product engineering teams; no interactive web PR/inline review UX; no real-time collaboration; intentionally anti-AI.
* **What they do exceptionally well:** Minimalist performance, systems-programming mailing-list workflows, clean modular architecture.
* **What they intentionally do not support:** Web-based PRs, JavaScript SPAs, AI agents, team project management boards, high-concurrency visual coordination.
* **Business model:** Subscription SaaS ($4–$12/mo pay-what-you-can) + 100% open-source self-hosting.
* **Technical architecture:** Modular Go/Python/PostgreSQL microservices with server-rendered HTML and email/GraphQL APIs.
* **Deployment & maintenance:** Self-hostable, but running all modular services (`git`, `todo`, `lists`, `builds`, `meta`) is non-trivial compared to a single binary.
* **Differentiation opportunity:** Completely different audience (email-patch purists vs. high-concurrency collaborative teams). Worth studying for speed and architectural minimalism, not workflow imitation.

### 2.8 Gerrit
* **What users love (Verified):** Battle-tested at Google/Android/Chromium scale; **commit/patch-set native review** (`refs/for/<branch>`) produces clean linear history and effortless interdiffing across patch iterations; powerful programmable submit rules (`Code-Review -2..+2`) ([Gerrit](https://www.gerritcodereview.com/)).
* **What users complain about (Verified):** Infamously hostile UX for newcomers; steep mental model (`Change-Id` footers, amending commits, manual rebasing of patch chains); dated Java/Polymer UI; heavy maintenance burden.
* **What they do exceptionally well:** High-concurrency pre-commit gating, interdiff review across patch revisions, strict auditability at massive scale.
* **What they intentionally do not support:** GitHub-style casual PRs, integrated issue/project management, integrated CI/CD (relies on Zuul/Jenkins), lightweight single-command ops.
* **Business model:** Free, Apache 2.0 open source (funded by Google and enterprise contributors).
* **Technical architecture:** Java server, JGit (pure Java Git implementation), NoteDb (stores review metadata inside Git refs), Lucene indexing.
* **Deployment & maintenance:** Heavy Java server + reverse proxy + external CI/Zuul; requires dedicated build/infra engineers.
* **Differentiation opportunity:** **Steal Gerrit's best idea** (first-class Change IDs + clean interdiff revisions + strict pre-merge gating) and wrap it in a **Linear-fast UX** that requires zero Gerrit mental gymnastics and works with standard Git + `jj`.

---

## 3. Emerging High-Concurrency & Agent-Native Entrants (2025–2026)

| Entrant | Core Innovation | Architecture / Model | Limitation / Gap We Can Exploit |
|---|---|---|---|
| **Graphite (acq. by Cursor, late 2025)** | Stacked PRs, fast PR inbox, AI review, stack-aware Merge Queue | Proprietary SaaS overlay on top of GitHub | **Tied to GitHub** (inherits GitHub outages, runner fees, SaaS lock-in); now owned by Cursor (vendor lock-in for Claude Code / Codex / multi-agent teams). |
| **Jujutsu (`jj`)** | Git-compatible VCS with automatic working-copy commits, stable Change IDs, first-class conflict objects | Local Rust CLI (Git backend) | Local client only — needs a forge that natively understands Change IDs, stacks, and interdiffs instead of forcing clunky branch-per-commit hacks. |
| **GitButler** | Virtual branches in one working directory, automatic restacking, AI-agent workspace lanes | Local Rust/Tauri client + CLI | Local client only — still pushes to GitHub/GitLab where collaboration breaks down. |
| **Tangled (`tangled.org`)** | Decentralized Git forge on AT Protocol (PDS identity + headless `knots` + `spindles` CI); supports `jj` Change IDs & stacked PRs | Go/ATProto federated services | Early/experimental, optimized for decentralized social/OSS federation rather than high-concurrency private team velocity or agent execution observability. |
| **Radicle** | Local-first P2P Git collaboration with cryptographic identities (no central server) | Rust P2P gossip nodes | High friction for teams needing centralized RBAC, fast web UX, speculative CI/merge queues, and enterprise SSO/audit. |
| **OneDev (AI Teammates)** | Self-hosted forge where AI agents are assigned issues and auto-fix builds | Java monolith + runners | Utilitarian UX, custom CI spec, no stacked diffs or high-concurrency merge queue. |

---

## 4. Competitive Matrix Summary

| Platform | Idle RAM | Self-Host Ops | UX Speed/Polish | High-Concurrency (Stacks / Queue) | Agent-Native | License / Model |
|---|---|---|---|---|---|---|
| **GitHub** | N/A (SaaS) | Poor (GHES heavy) | Medium (bloated) | Weak (basic queue, no native stacks) | Bolted-on (Copilot) | Proprietary SaaS |
| **GitLab** | ~5.5 GB (8–16 GB rec.) | Heavy | Low–Medium | Strong (Merge Trains, no native stacks) | Bolted-on (Duo) | Open-Core (MIT + Prop.) |
| **Gitea** | ~100–150 MB | Effortless | Low (2016 clone) | None | None | Open-Core (MIT + CLA) |
| **Forgejo** | ~100–150 MB | Effortless | Low (2016 clone) | None | None (anti-AI) | Pure FOSS (GPLv3+) |
| **OneDev** | ~1–2 GB (JVM) | Easy–Moderate | Low–Medium | None | Early (AI teammates) | Open-Core (MIT + EE) |
| **Bitbucket** | Heavy (DC) | Heavy (DC) | Low–Medium | None | Bolted-on | Proprietary |
| **SourceHut** | Low | Moderate (multi-svc) | Ultra-fast (no JS) | Patch-series via email | None (anti-AI) | AGPL/GPL + SaaS |
| **Gerrit** | ~2–4 GB (JVM) | Heavy | Low (hostile) | Very Strong (Change-IDs, Zuul) | None | Apache 2.0 |
| **Our Target (`yo-git`)** | **<300 MB core** | **1-command** | **Linear-grade** | **Native (Stacks + Speculative Queue + Overlap Radar)** | **First-class** | **FSL / Open-Core (see D5)** |

---

## 5. Migration Incentives: Why Developers *Actually* Switch

**Assumption to reject:** Developers will leave GitHub because they dislike Microsoft or want "data sovereignty" in the abstract. *Evidence shows they won't.*

The **4 empirically strong migration triggers** (ranked by willingness to switch):

1. **High-concurrency merge & review bottlenecks (humans + agents slamming the repo):** When 10–50 engineers + dozens of coding agents push 500+ changes/week, GitHub PRs degrade into stale diffs, constant rebase loops, broken `main`, and blind file collisions. Teams already pay $20–$40/seat for Graphite/Mergify on top of GitHub just to survive.
2. **Agent execution & CI compute economics + security:** Running Claude Code, Codex, and custom agents against proprietary codebases requires isolated sandboxes, fine-grained scoped credentials, cost/audit tracking, and unlimited local runner execution without paying GitHub $0.002/min on your own hardware.
3. **Strict source-code privacy / air-gapped / sovereign compliance:** AI startups, defense/fintech/healthcare teams, and European enterprises that refuse to send proprietary code or agent reasoning traces to Microsoft/Azure — and dread hosting GitLab's 16 GB monolith.
4. **GitHub reliability & UX fatigue:** Teams already using Linear for issues who experience jarring whiplash dropping back into GitHub's slow, Copilot-cluttered PR UI.

---

## 6. Steel-Man Critique: Why This Could Fail

A credible blueprint must confront its sharpest failure modes upfront:

1. **The Network Effect Moat (OSS Gravity):** Open-source projects will not leave GitHub because contributor discovery, stars, and hiring signals live there. *Implication:* Do **not** target public OSS hosting as the initial wedge; target **private, high-velocity engineering teams** (where GitHub's social graph matters far less).
2. **Cursor + Graphite Vertically Integrates the Market:** Cursor acquired Graphite in late 2025. If Cursor launches a hosted Git forge or deeply locks stacked diffs into Cursor's cloud, they own the SaaS AI-native workflow. *Implication:* Our moat must be **agent-agnostic** (works with Claude Code, Codex, Cursor, Aider, local models) + **self-hosted/sovereign by default** — Cursor will not build a lightweight self-hosted forge for competitors' agents.
3. **The "Build Everything" Trap:** Trying to match GitHub + Linear + GitLab + Agent Orchestration in v1 will produce a half-baked toy that loses to every incumbent. *Implication:* Ruthless MVP scoping — win on **high-concurrency Change Proposals + stacked review + speculative landing queue + 1-command self-hosting** first; defer full roadmaps/cycles/enterprise governance.
4. **Self-Hosted Monetization Ceiling:** Individual self-hosters (`r/selfhosted`) famously refuse to pay, while enterprises demand SOC2, SAML, and long sales cycles. *Implication:* Target **funded AI-first startups and high-velocity private teams (10–150 devs)** who gladly pay for velocity, agent observability, and security — not homelab hobbyists.
5. **Git Compatibility Edge Cases:** Re-inventing Git semantics breaks `git push`, IDEs, and CI tools. *Implication:* Stay 100% wire-compatible with standard Git (SSH/HTTPS), while *progressively enhancing* for `jj` and our optional thin CLI.

---

## 7. Verified Facts vs. Working Hypotheses

| Category | Statement | Status |
|---|---|---|
| Market | GitHub commit volume hit ~275M/week in early 2026 amid AI agent adoption, causing capacity incidents. | **Verified** (2026 reports/HN/Reddit) |
| Market | Cursor acquired Graphite in late 2025. | **Verified** (2025–2026 tech coverage) |
| Competitor | GitLab single-node reference recommends 8 vCPU / 16 GB RAM (~5.5 GB idle). | **Verified** (GitLab docs & benchmarks) |
| Competitor | Gitea and Forgejo idle at ~100–150 MB RAM as single Go binaries. | **Verified** (Docker benchmarks) |
| Competitor | Forgejo is GPLv3+ under Codeberg e.V.; Gitea is MIT+CLA under commercial governance. | **Verified** (Official docs) |
| Hypothesis | Private teams (10–100 devs + agents) will self-host a forge if setup is 1 command and it eliminates merge hell + GitHub runner fees. | **Hypothesis** (Must validate in Phase 0) |
| Hypothesis | Replacing flat PRs with a richer, stack-aware **Change Proposal** (with agent evidence + live overlap radar) is a 10x UX improvement. | **Hypothesis** (Must validate with design partners) |
