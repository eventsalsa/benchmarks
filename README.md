# eventsalsa Benchmarks

Evaluation benchmarks for `eventsalsa` components, choreography tooling (`choreo`), and the `kit` spec-driven AI Factory workflow.

## Layout

- `ai-factory/` — End-to-end "AI Factory" benchmarks (spec → build → deterministic gates → independent oracle). This is a benchmark category name, not a separate CLI pack — runs exercise the standard `eventsalsa` `kit` baseline (`eventsalsa-spec-workflow` + `eventsalsa-oracle`).
  - `iteration-06/` — Iteration 6 (`eventsalsa v0.0.12`, `choreo v0.0.16`, `encryption v0.3.0`; **3/3 `choreo verify` PASS**, **3/3 `+0/-0/~0`**, **3/3 Oracle PASS**).
    - `clinic-queue/` — Event-Sourced 2-BC walk-in triage + physician consultation monorepo (`DestroyKeys` tombstones + `DeleteKeys`).
    - `treasury-ledger/` — Event-Sourced 2-BC expense approval (`snapshot every 5`) + reimbursement payout monorepo (`.v1 -> .v2`, `v2 upcasts v1`).
    - `library-loans/` — State-Based PostgreSQL CQRS + transactional SQL outbox lending monorepo (reservation queue + sibling `ReturnCopy` parity).
  - `iteration-05/` — Iteration 5 aligned baseline (`recommended` pack + `monorepo` add-on, post-`kit` reorg, `+0/-0/~0` spec-to-trace parity, `-> noop`).
    - `clinic-queue/` — Event-Sourced 2-BC walk-in triage + physician consultation monorepo.
    - `treasury-ledger/` — Event-Sourced 2-BC expense approval (`snapshot every 5`) + reimbursement payout monorepo.
    - `library-loans/` — State-Based PostgreSQL CQRS + transactional SQL outbox lending monorepo.
