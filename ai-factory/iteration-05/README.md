# AI Factory Benchmark — Iteration 5

Tracking issue: [eventsalsa/eventsalsa#156](https://github.com/eventsalsa/eventsalsa/issues/156)

## Scope

Clean greenfield + day-2 evolution benchmark across three independent monorepos initialized with the latest released `eventsalsa` and `choreo` CLIs using the reorganized `kit` baseline + `recommended` pack + `monorepo` add-on.

### Projects

- [`clinic-queue/`](./clinic-queue/) — Event-Sourced 2-BC walk-in triage + physician consultation (`services/backend/`)
- [`treasury-ledger/`](./treasury-ledger/) — Event-Sourced 2-BC expense approval (`snapshot every 5`) + reimbursement payout (`services/backend/`)
- [`library-loans/`](./library-loans/) — State-Based PostgreSQL CQRS + transactional SQL outbox lending (`services/backend/`)

### Scorecard

_To be populated after Wave 1 (Greenfield), Wave 2 (Day-2 Evolution), and Oracle passes complete._
