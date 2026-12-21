# Infrastructure & Operational Defaults

Overrides and concrete runtime parameters for `treasury-ledger` (`services/backend`).

## Persistence & Isolation

1. Both `expenses` and `payouts` are **Event-Sourced** bounded contexts sharing one PostgreSQL instance with isolated schemas (`expenses.*` and `payouts.*`) for `events`, `stream_heads`, `snapshots`, `consumer_*`, and read-model tables.
2. `Expense` and `Payout` snapshot every 5 committed events (`snapshot every 5`, `SchemaVersion: 1`).
3. `expenses.expense_summaries` runs inline inside the `expenses` write transaction; `payouts.payout_ledger` runs asynchronously via `consumer.TxProjection` (`WithStartFromBeginning()`).

## Broker, Relays & DLQ

4. Cross-context contract `expenses.integration.expense_approved.v2` is relayed outbox-free from `expenses` via a sequential `consumer.Reactor` onto Watermill topic `expenses.integration.expense_approved.v2` (in-process `gochannel.GoChannel`). `expenses.integration.expense_approved.v1` is retained as a `deprecated` tombstone.
5. The `payouts` Watermill router mounts `middleware.PoisonQueueWithFilter` -> `middleware.Retry` (max 2 retries, skipping `command.IsRejected(err)` and permanent decode errors) -> `middleware.Recoverer`, routing exhausted messages to DLQ topic `payouts.dlq`.
6. The `payouts` `BankPayoutPolicy` `consumer.Reactor` configures `WithMaxRetries(2)` and a poison handler DLQ sink for exhausted `5xx`/transport errors from `BankPayoutGateway`; HTTP `400`/`422` responses immediately dispatch `FailPayout` without retrying the reactor.

## Connection Pool & Consumer Topology

7. Pool sizing uses `pgxpool` `MaxConns = 16` with `idle_in_transaction_session_timeout = '30s'`, `consumer.LeaderStrategyLease`, and `consumer.DispatcherStrategyPoll` (PgBouncer transaction-pooling compatible) across the 2 consumer daemons (`expenses` relay daemon on `expenses.consumer_*` and `payouts` daemon on `payouts.consumer_*` hosting `bank_payout_policy`, `payout_recovery_policy`, and `payout_ledger`).

## External Edge & Auth

8. `BankPayoutGateway` uses an injected `http.Client` targeting the configured gateway base URL with `Idempotency-Key: <payout_id>`.
9. Inbound `BankWebhook` (`POST /webhooks/bank`) verifies HMAC-SHA256 signature header `X-Bank-Signature` (`sha256=<hex>`) and timestamp header `X-Bank-Timestamp` (RFC3339, max 5-minute skew) before dispatching `RecordBankWebhook`.
10. REST endpoints enforce caller identity via `X-Actor-ID` and `X-Actor-Role` (`employee`, `manager`, `finance_ops`) headers at the HTTP delivery edge prior to `command.Bus.Dispatch`.
