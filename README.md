# `yo-git` — Blueprint for the Next GitHub

> **Mission:** Build a modern, lightweight (<300 MB RAM), 1-command self-hosted developer platform engineered from first principles for **high-concurrency collaboration — where many humans and autonomous AI coding agents slam the same codebase simultaneously**.

---

## Executive Summary

GitHub's Pull Request model was designed in 2008 for sequential human branches. In 2025–2026, AI coding agents drove commit volume to ~275M/week, exposing GitHub's reliability cracks, self-hosted runner fees, and flat-PR merge hell — while self-hosted incumbents force a false choice between **16 GB RAM enterprise monoliths (GitLab)** and **dated 2016 GitHub clones (Gitea/Forgejo)**.

**`yo-git`** occupies the uncontested center:
- **1-command self-hosted Go single binary** (`<300 MB` idle RAM, PostgreSQL-only, zero Redis).
- **Linear-fast embedded SPA** (keyboard-first triage, `<50ms` navigation, SSE real-time sync).
- **High-concurrency Git primitives:** Mandatory `reftable` storage, stack-aware **Change Proposals** with **Rev N → Rev N+1 interdiffs**, **Live Overlap & Contention Radar**, and a **Speculative Landing Queue** so `main` never breaks.
- **Agent-agnostic first-class citizenship:** Scoped Agent Identities (`pre-receive` path policies), **Advisory Leases**, structured **Evidence Bundles** (plan, tests, artifacts, cost), and a native **MCP server** for Claude Code, Codex, Cursor, and local models.
- **Aligned business model:** **FSL-1.1-Apache-2.0** core (auto-converts to Apache 2.0 in 2 years) + **Apache-2.0** CLI/MCP/Runner; priced per **human seat** with **unlimited AI agents** and **$0/min self-hosted runners**.

---

## Blueprint Navigation

| Document | Purpose |
|---|---|
| **[PROJECT.md](./PROJECT.md)** | Persistent project ledger: core thesis, verified facts vs. hypotheses, assumptions, open questions, and rejected alternatives. |
| **[DECISIONS.md](./DECISIONS.md)** | ADR log of all major product, architectural, and business decisions (why it matters, alternatives, rationale, tradeoffs). |
| **[01-market-research.md](./docs/01-market-research.md)** | **Deliverable 1:** Competitive audit of 8 established platforms + emerging stacked-diff/agent-native entrants, migration incentives, and steel-manned failure modes. |
| **[02-product-strategy.md](./docs/02-product-strategy.md)** | **Deliverable 2:** Positioning, ICP, product principles, Change Proposal & multi-agent coordination model, and module phasing. |
| **[03-product-spec.md](./docs/03-product-spec.md)** | **Deliverable 3:** v1.0 MVP scope, CI/agent inclusion verdict, explicit non-goals, user journeys, acceptance criteria, and complexity estimates. |
| **[04-technical-design.md](./docs/04-technical-design.md)** | **Deliverable 4:** System & sequence diagrams, justified stack, `reftable` high-concurrency Git storage, DB schema, security/sandboxing, and 1-command ops. |
| **[05-business-strategy.md](./docs/05-business-strategy.md)** | **Deliverable 5:** Licensing analysis (FSL vs. MIT/AGPL/BSL/Open-Core), human-seat pricing model, and first-100-users GTM playbook. |
| **[06-execution-plan.md](./docs/06-execution-plan.md)** | **Deliverable 6:** Phase 0 pre-build validation (with kill/pivot gates) and phased implementation roadmap through v2.0. |

---

## Status

- **Current Phase:** Blueprint complete; **zero application code written** (ready for human review of `DECISIONS.md` and Phase 0 validation).
