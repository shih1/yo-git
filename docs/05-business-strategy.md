# Deliverable 5: Business Strategy & Go-to-Market

> **Core Commercial Insight:** Do **not** clone GitLab's open-core paywall wars, and do **not** chase zero-budget homelabbers. Monetize **organizational governance, scale, and optional single-tenant cloud** — priced per **human seat** with **unlimited AI agents and $0/min self-hosted runner fees**.

---

## 1. Critique of the Initial Business Model Hypothesis

The project brief proposed a 4-tier open-core model (`Community` / `Pro` / `Enterprise` / `Managed Hosting`). Evaluating it critically against 2025–2026 developer-tool realities:

- **What's right:** Self-hosted-first with an *optional* managed tier builds trust and removes vendor lock-in fear; enterprise governance (SSO, audit logs, compliance) has proven willingness to pay.
- **What's dangerous:** Putting **agent integrations** and **advanced collaboration** (stacks, overlap radar, landing queue) behind a `Pro` paywall in a classic open-core model would **kill our only differentiation**. If the free tier is just "Gitea with nicer CSS," nobody migrates from GitHub or Forgejo. Furthermore, classic open-core triggers toxic community politics (see the Gitea → Forgejo fork) and invites cloud providers to host the free core commercially.

---

## 2. Licensing Recommendation: **FSL-1.1-Apache-2.0** (Core) + **Apache-2.0** (CLI, MCP, Runners)

* **Why it matters:** Licensing is a one-way door. Choosing wrong either kills commercial viability (cloud free-riding), alienates enterprise legal teams (AGPL), or sparks community revolts later (mid-stream BSL rug-pulls like HashiCorp/Redis).
* **Alternatives evaluated:**
  1. **Permissive (MIT / Apache 2.0) for everything:** Maximum community goodwill, but zero protection against AWS/GitHub/Cursor repackaging our engine as a managed SaaS. Forces artificial enterprise feature-gating (open-core).
  2. **Strong Copyleft (AGPLv3 / GPLv3):** Prevents proprietary forks, but many enterprises enforce blanket legal bans on AGPL software, slowing bottom-up adoption inside private companies.
  3. **BSL (4-year window):** Legal fragmentation via custom use grants; 4 years feels disingenuous to developers.
  4. **Functional Source License (FSL-1.1-Apache-2.0, pioneered by Sentry):** Source-available immediately, free for internal/self-hosted use, blocks competing commercial SaaS hosting, and **automatically converts to Apache 2.0 after 2 years** ([Sentry FSL](https://fsl.software/)).
* **Why FSL (Core) + Apache-2.0 (Ecosystem) is preferable:**
  - Lets us ship **all core high-concurrency & agent collaboration features** in the self-hosted core without crippling the product.
  - Protects our managed-hosting business from hyperscaler free-riding.
  - Avoids AGPL enterprise legal bans and avoids ever having to execute a trust-destroying license switch later.
  - Keeping the CLI, MCP server, Evidence Bundle spec, and `yo-runner` under **Apache 2.0** ensures frictionless adoption across every editor, CI pipeline, and agent harness.
* **Tradeoffs:** A vocal minority of FOSS purists on Hacker News reject FSL because it is not OSI-approved on day 1. *Mitigation:* Own the choice transparently from commit #1 (Sentry proved developers respect upfront honesty far more than a MIT-to-BSL bait-and-switch), and highlight the automatic 2-year Apache 2.0 conversion.

---

## 3. Recommended Monetization & Pricing Structure

**Headline Pricing Principle:** **Charge per human seat. Unlimited AI agents. $0/min on your own runners.**  
This directly attacks GitHub's most hated 2026 pricing policies (self-hosted runner fees + AI seat/minute taxes).

| Tier | Target | Pricing | Included |
|---|---|---|---|
| **Self-Hosted Free** | Solo devs, startups ≤10 humans, non-commercial OSS | **$0 forever** | Full core platform: unlimited repos, Change Proposals, Stacks, Overlap Radar, Speculative Landing Queue, Evidence Bundles, MCP server, `yo-runner`, OIDC login, backup/restore. |
| **Self-Hosted Team** | Growing high-concurrency teams (11+ humans) | **$15 / human / mo** | Everything in Free + unlimited human seats, advanced path-based Agent Governance policies, org-wide Agent Cost & Throughput Analytics, Linear/Jira two-way sync, priority email/Discord support. |
| **Self-Hosted Enterprise** | Regulated / large orgs (50+ humans) | **$35 / human / mo** | Everything in Team + SAML 2.0 / SCIM, immutable compliance Audit Logs & retention exports, org-wide agent spend hard-caps, Firecracker multi-tenant runner orchestration, HA clustering (v2.0), SLA & security advisory early-access. |
| **Managed Dedicated Cloud (Optional)** | Teams wanting zero ops + single-tenant isolation | **$25 / human / mo** (+ optional BYOC AWS/GCP/Hetzer) | Dedicated single-tenant `yo-git` instance + managed backups/upgrades, zero shared multi-tenant DB, 1-click export back to self-hosted anytime. |

**Why Managed Dedicated Cloud ≠ Lock-In:** Every hosted customer gets a 1-click `Download Full Snapshot` button (`yo-git backup create`) that boots identically on their own VPS. Ironically, making it effortless to leave makes teams *far* more comfortable paying us to host it.

---

## 4. Go-to-Market: Finding the Wedge & First 100 Users

### 4.1 The Initial Wedge (Who Switches First?)
Do **not** pitch "leave GitHub for data sovereignty." Pitch:  
> **"Your team + 20 coding agents are slamming the same repo. GitHub PRs weren't built for this. Run `yo-git` in one command — get stacked changes, live collision radar, a speculative landing queue, and agent proof bundles with zero runner fees."**

**Top 2 Initial Customer Segments:**
1. **AI-first startups (5–30 engineers)** using Claude Code / Codex / Cursor heavily, currently paying for GitHub + Graphite/Mergify and annoyed by Graphite's Cursor lock-in or GitHub reliability.
2. **Privacy-sensitive / European / fintech / defense-adjacent engineering teams (10–80 engineers)** already self-hosting GitLab (hating the 16 GB RAM & upgrade pain) or Gitea (hating the 2016 UX).

### 4.2 Overcoming GitHub Migration Friction (The "Trojan Horse" Strategy)
Asking a team to rip out GitHub on day 1 is high friction. Lower the barrier with a **Zero-Risk Dual-Sync Bridge**:
- **5-Minute Trial:** 1-click GitHub import pulls repos, branches, and open PRs into a local Docker Compose instance.
- **Optional Outbound Mirror to GitHub:** Teams can run `yo-git` as their primary daily forge (stacks, overlap radar, agent leases, landing queue) while `yo-git` mirrors `main` to a private GitHub repo for legacy CI/deployment hooks during their 30-day transition.

### 4.3 Playbook to Reach the First 100 Active Users

| Phase | Target | Concrete Tactics |
|---|---|---|
| **Users 1–15 (Dogfooding + 3 Design Partners)** | Internal team + 3 hand-picked AI-native startups (5–15 devs each) | Direct founder outreach in founder Slacks, YC/dev-tools networks, and Claude Code / `jj` Discords. White-glove 30-minute onboarding call + direct Slack channel. Instrument where they hit friction. |
| **Users 16–50 (Focused Developer Launch)** | High-concurrency & self-hosted early adopters | Publish an engineering deep-dive on HN & Lobsters: *"Why GitHub PRs Break When 20 Agents Slam One Repo — and How We Built a 200MB Self-Hosted Forge with `reftable`, Overlap Radar, and a Speculative Landing Queue."* Include a live 60-second video of 15 simulated agents + 3 humans slamming a repo cleanly. |
| **Users 51–100 (Ecosystem Distribution)** | Claude Code, Codex, `jj`, and `r/selfhosted` power users | 1. Ship official **MCP server** & Claude Code / Codex skill plugins so agents natively know how to claim leases and upload Evidence Bundles.<br>2. Publish **1-click templates** for Coolify, Dokploy, Railway, Fly.io, and Hetzner Cloud.<br>3. Publish honest migration benchmarks (*"Migrating from 16 GB GitLab to 250 MB `yo-git`"*). |

### 4.4 Pricing Willingness & Adoption Barriers
- **Willingness to pay:** Teams already pay $20–$40/user/mo for Graphite + $10–$21/user/mo for GitHub/Linear. A $15/human/mo self-hosted Team license (with unlimited agents and free runners) is an immediate **net cost reduction** for any team >10 engineers.
- **Biggest adoption barrier:** *"What if `yo-git` shuts down in 2 years?"*  
  *Counter:* Standard bare Git repos on disk + 1-command full export + FSL automatic conversion to Apache 2.0 = zero existential lock-in.
