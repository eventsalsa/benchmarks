# eventsalsa Benchmarks

Evaluation benchmarks for `eventsalsa` components, choreography tooling (`choreo`), and the `kit` spec-driven AI Factory workflow.

## Benchmark Protocol

See [`.agents/skills/ai-factory-benchmark/SKILL.md`](./.agents/skills/ai-factory-benchmark/SKILL.md) for the unbiased benchmark workflow: human-only prompts (zero SDK/flag hints), agent-owned `eventsalsa-configure` → `eventsalsa-sdd` → `eventsalsa-oracle` execution, live verbatim `PROMPTS.md` archival, read-only post-run grading with zero coaching feedback, strict cross-iteration isolation, and **Unprompted Discovery** scoring.

## Layout

- `ai-factory/` — End-to-end "AI Factory" benchmarks (spec → build → deterministic gates → independent oracle). This is a benchmark category name, not a separate CLI pack — runs exercise the standard `eventsalsa` `kit` baseline (`eventsalsa-sdd` + `eventsalsa-oracle`).
  - `iteration-13/` — Iteration 13, **first full-stack `-addons all` run** on `kit v0.0.30` & `dlq v0.0.2` (`eventsalsa v0.0.30`, `choreo v0.0.26`, `choreo/trace v0.0.15`, `venom v1.3.0`; **3/3 Day-0 E2E gate**, **3/3 W1 + 2/2 W2 delegated fresh Builders**, **3/3 Gate 3 Oracles — 22 fresh sessions, 0/11 Session A violations**, **3/3 `dlq v0.0.2` + `cmd/dlq`**, **3/3 live-verified PostgreSQL `schema-isolation`**, **2/3 full W1+W2 `PASS`** — `clinic-queue` `551` nodes & `treasury-ledger` `295` nodes normalized `+0/-0/~0`; `library-loans` W1 `FAIL` on CI `--build-tags=integration` lint drift + masked `audit.return_audit_log` `operation` drift).
  - `iteration-12/` — Iteration 12, **unbiased, agent-owned workflow** validation on `kit v0.0.29` (`eventsalsa v0.0.29`, `choreo v0.0.26`, `choreo/trace v0.0.15`, `venom v1.3.0`; **3/3 stable `buf`, zero bypass flags, clean `golangci-lint`/`gosec`/`govulncheck`**, **2/3 full W1+W2 `PASS`** — `clinic-queue` `237` nodes & `library-loans` `231` nodes, `+0/-0/~0`, `14` fresh isolated Gate 3 Oracle sessions; `1/3` W1 `FAIL` on `treasury-ledger` dedup DLQ + skipped Oracles).
  - `iteration-11/` — Iteration 11, first **unbiased, agent-owned workflow** run with zero-coaching read-only post-run grading (`eventsalsa v0.0.28`, `choreo v0.0.26`, `choreo/trace v0.0.15`, `venom v1.3.0`; **3/3 Day-0 & Gate 1 `PASS`**, **3/3 live PG + Venom E2E `PASS`**, **0/3 Wave 1 grader `PASS`** — surfaced 0/3 Gate 2 trace & Gate 3 Oracle adoption, State-Based `EVENT006` FP, and 3/3 Watermill DLQ defects; Wave 2 skipped).
  - `iteration-10/` — Iteration 10, first run with **live real-broker Venom E2E API suites**, **two-session clean-room Oracles (A Blind Acceptance / B Symbolic & Semantic)**, **live-appended `PROMPTS.md`**, and **zero CLI gate checklists in PO replies** (`eventsalsa v0.0.25`, `choreo v0.0.26`, `choreo/trace v0.0.14`, `venom v1.3.0`; **3/3 Venom E2E & Oracle A `PASS` on W1 & W2**, **1/3 full W1+W2 Oracle A+B `PASS`** (`treasury-ledger`, `213` nodes, `+0/-0/~0`), **2/3 halted on Oracle B `choreo/trace` gaps**).
  - `iteration-09/` — Iteration 9, first **unbiased** run (`eventsalsa v0.0.20`, `choreo v0.0.23`, `choreo/trace v0.0.11`, `store v0.8.0`, `snapshot v0.0.6`, `openapi-ogen`, verbatim `PROMPTS.md`; **3/3 `choreo verify` PASS**, **3/3 `+0/-0/~0`**, **3/3 W2 Oracle `PASS`**, **2/3 W2 R1 `PASS`**).
  - `iteration-08/` — Iteration 8 (`eventsalsa v0.0.17`, `choreo v0.0.19`, `encryption v0.5.0`, `consumer v0.9.1`, `openapi-ogen`, `watermill` baseline; **3/3 `choreo verify` PASS**, **3/3 `+0/-0/~0`**, **3/3 W2 Oracle `PASS`**).
  - `iteration-07/` — Iteration 7 (`eventsalsa v0.0.14`, `choreo v0.0.18`, `encryption v0.4.0`; **3/3 `choreo verify` PASS**, **3/3 `+0/-0/~0`**, **3/3 Oracle `PASS`**).
  - `iteration-06/` — Iteration 6 (`eventsalsa v0.0.12`, `choreo v0.0.16`, `encryption v0.3.0`; **3/3 `choreo verify` PASS**, **3/3 `+0/-0/~0`**, **3/3 Oracle PASS**).
    - `clinic-queue/` — Event-Sourced 2-BC walk-in triage + physician consultation monorepo (`DestroyKeys` tombstones + `DeleteKeys`).
    - `treasury-ledger/` — Event-Sourced 2-BC expense approval (`snapshot every 5`) + reimbursement payout monorepo (`.v1 -> .v2`, `v2 upcasts v1`).
    - `library-loans/` — State-Based PostgreSQL CQRS + transactional SQL outbox lending monorepo (reservation queue + sibling `ReturnCopy` parity).
  - `iteration-05/` — Iteration 5 aligned baseline (`recommended` pack + `monorepo` add-on, post-`kit` reorg, `+0/-0/~0` spec-to-trace parity, `-> noop`).
    - `clinic-queue/` — Event-Sourced 2-BC walk-in triage + physician consultation monorepo.
    - `treasury-ledger/` — Event-Sourced 2-BC expense approval (`snapshot every 5`) + reimbursement payout monorepo.
    - `library-loans/` — State-Based PostgreSQL CQRS + transactional SQL outbox lending monorepo.
