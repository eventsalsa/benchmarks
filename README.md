# eventsalsa Benchmarks

Evaluation benchmarks for `eventsalsa` components, choreography tooling (`choreo`), and the `kit` spec-driven AI Factory workflow.

> **Note:** This repository uses Git **SHA-256** object format.

## Layout

- `ai-factory/` — End-to-end "AI Factory" benchmarks (spec → build → deterministic gates → independent oracle). This is a benchmark category name, not a separate CLI pack — runs exercise the standard `eventsalsa` `kit` baseline (`eventsalsa-spec-workflow` + `eventsalsa-oracle`).
  - `iteration-05/` — Iteration 5 aligned baseline (`recommended` pack + `monorepo` add-on, post-`kit` reorg, `+0/-0/~0` spec-to-trace parity, `-> noop`).
    - `clinic-queue/` — Event-Sourced 2-BC walk-in triage + physician consultation monorepo.
    - `treasury-ledger/` — Event-Sourced 2-BC expense approval (`snapshot every 5`) + reimbursement payout monorepo.
    - `library-loans/` — State-Based PostgreSQL CQRS + transactional SQL outbox lending monorepo.
