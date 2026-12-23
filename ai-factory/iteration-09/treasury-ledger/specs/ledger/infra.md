# Ledger infrastructure parameters

1. Ledger event streams, snapshots, `ledger_postings`, and `account_balances` projection tables live in the `ledger` PostgreSQL schema.
2. `JournalEntry` aggregates use event sourcing through `eventsalsa.dev/store`, `eventsalsa.dev/snapshot`, and `cqrspostgres` with a snapshot after every event.
3. Ledger snapshots contain no banking details and use schema versioning for replay compatibility.
4. The ledger remains subscribed to the frozen `transfers.integration.transfer_settled.v1` through a Watermill subscriber in `ledger/infra/subscribers` and translates it into `PostSettlement` through the inbound ACL. Ledger posting stays unconditional for every settlement.
5. The ledger consumer offset table is isolated from transfers consumer state.
6. Ledger inline projections update with idempotent writes inside the event append transaction.
