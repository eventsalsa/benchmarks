# Treasury Ledger Infrastructure Overrides

Defaults follow the baseline `eventsalsa` stack (Event-Sourced PostgreSQL stores, inline and async `consumer` projections, Watermill relays, and `pgx.QueryExecModeExec`). This file records only concrete topology and operational decisions for `treasury-ledger`.

## 1. Persistence & Outbox Topology

1. Both `expenses` and `payouts` bounded contexts are **Event-Sourced** using `eventsalsa.dev/store/postgres` and `eventsalsa.dev/snapshot/postgres` (snapshots every 5 committed events on `Expense`, `Payout`, and `PayoutAudit`).
2. `expenses` uses schema `expenses` (`expenses.events`, `expenses.stream_heads`, `expenses.snapshots`, `expenses.consumer_*`, `expenses.expense_summaries`).
3. `payouts` uses schema `payouts` (`payouts.events`, `payouts.stream_heads`, `payouts.snapshots`, `payouts.consumer_*`, `payouts.payout_ledger`).
4. The shared SQL outbox uses the default unpartitioned **`BYTEA`** tables `public.outbox_messages` and `public.outbox_offsets` managed by SQL migrations (`InitializeSchema: false`, `AutoInitializeSchema: false`) with `pgx.QueryExecModeExec` metadata text adaptation. Partitioning and automated retention are deferred (no partitioning enabled for current benchmark volume).
5. `expenses.integration.expense_approved.v2` is relayed directly by a `consumer.Reactor` onto the broker topic without a separate SQL outbox (`v1` is retained solely as a deprecated contract tombstone).
6. `payouts` multi-command policy `PayoutDispatchPolicy` runs as a `consumer.TxReactor` committing `PrepareBankSubmission` and `RecordPayoutAudit` command messages into `outbox_messages` atomically with its consumer checkpoint. A `watermill/components/forwarder` relays rows to independent broker topics (`payouts.command.prepare_bank_submission.v1` and `payouts.command.record_payout_audit.v1`) with per-handler middleware (`handler.AddMiddleware`: `PoisonQueueWithFilter` -> `Retry` -> `Recoverer`) targeting DLQ topic `eventsalsa.poison`.

## 2. Deployment & Worker Entrypoints

1. HTTP REST delivery and the signed bank webhook endpoint run in `services/backend/cmd/server` using contract-first OpenAPI + `ogen` (`contracts/openapi/treasury/v1/openapi.yaml`).
2. Background processing (`expenses` and `payouts` `consumer.Daemon`s, Watermill `forwarder`, and Watermill `Router`) runs in `services/backend/cmd/worker` with graceful shutdown on `SIGINT`/`SIGTERM`.
3. Edge authentication enforces Bearer tokens mapped to caller roles (`employee`, `manager`, `finance_ops`) via `ogen`'s `SecurityHandler`, and the bank webhook endpoint verifies HMAC-SHA256 signatures over raw request bytes before dispatching `RecordBankWebhook`.

## 3. Connection Pool & Consumer Modes

1. `pgxpool` uses `pgx.QueryExecModeExec` (compatible with PgBouncer transaction pooling), with `MaxConns >= 2 * (1 + 4) + 6` (16 minimum for concurrent daemons, HTTP handlers, and forwarder).
2. `consumer.Daemon`s use `LeaderStrategyLease` and `DispatcherStrategyPoll` with separate schema-qualified tables per bounded context (`expenses.consumer_*` and `payouts.consumer_*`).
