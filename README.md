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

## Quickstart — Folder-Scoped Branches & PRs (MVP)

`yo-git` ships as a single Go binary (`make install` → `~/.local/bin/yo-git`) combining a GitHub-compatible Git Smart HTTP server + Web UI (`http://localhost:3000`) with a `gh`-style CLI and **soft folder-scope tracking** so AI agents and humans don't silently expand scope across the repo.

```bash
# Build, install CLI, and run the server on :3000
make install
yo-git serve -addr :3000 -data ./data

# 1. Create a branch with a declared folder scope ("where the bulk of the change should be")
#    Installs a non-blocking post-commit hook that warns immediately if a commit drifts outside scope.
yo-git branch create feat/auth --scope "src/auth/,internal/auth/"

# 2. Check or update scope anytime (or list branches with their scopes)
yo-git branch scope
yo-git branch list

# 3. Open a PR (automatically inherits the branch's folder scope, or override with --scope)
yo-git pr create --title "Add auth flow"
yo-git pr list
yo-git pr view 1
```

In the Web UI (`http://localhost:3000`):
- **Code view:** `+ Branch` modal to create branches with declared folder scope + clickable branch scope pill.
- **PR list & PR detail:** Soft scope warning banner (`⚠ Soft scope warning: K of N files outside scope · P% of diff lines in scope`), inline **Edit scope**, and **out-of-scope files pinned to the top** of the diff — **never blocking merge**.
- **AI-Lab primitives:** Cached sparse snapshots (`yo-git snapshot`), API-first lock-free changesets (`yo-git submit` / `yo-git land`), path-scoped Agent IAM tokens (`yo-git auth token create --agent`), and a keyboard-driven **⚡ Review Inbox** (`j`/`k`/`m`/`x`).

## Status

- **Current Phase:** Working Go MVP (`v0.2.0-ailab`) built, tested (`go test ./...`), and running on `http://localhost:3000`.
