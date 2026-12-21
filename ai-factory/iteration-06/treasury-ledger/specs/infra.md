# Infrastructure Decisions

1. Both `expenses` and `payouts` bounded contexts use Event-Sourced persistence backed by `eventsalsa.dev/store` and `eventsalsa.dev/cqrs/persistence/postgres` in isolated PostgreSQL schemas (`expenses` and `payouts`).
2. Each context creates `events` range-partitioned by numeric `global_position` (with a default active partition sized for local and integration ranges) and an unpartitioned `stream_heads` table for optimistic concurrency control.
3. The `expenses.Expense` aggregate persists snapshots every 5 events into `expenses.snapshots` (`schema_version = 2`) via `eventsalsa.dev/snapshot`.
4. Read model `expenses.expense_summaries` uses inline projection delivery inside the command write transaction; read model `payouts.payout_ledger` uses an async `consumer.TxProjection` starting from beginning (`(0, 0)`).
5. Async consumers run via schema-qualified `eventsalsa.dev/consumer` Daemons (`expenses.consumer_*`, `payouts.consumer_*`) configured with `LeaderStrategyLease`, `DispatcherStrategyPoll`, `WithMaxRetries(3)`, and `WithPoisonHandler` recording dead letters.
6. Database pools behind PgBouncer-compatible transaction pooling use `pgx.QueryExecModeExec`, a shared `*pgxpool.Pool` capped at `MaxConns = 16` (`>= 2 daemons * (1 + 4 handlers) + headroom`), and `idle_in_transaction_session_timeout = '10s'`.
7. Cross-context integration contracts use Watermill GoChannel pub/sub wired in `bootstrap` with topic-per-event routing (`expenses.integration.expense_approved.v2`; `.v1` retained solely as a deprecated tombstone), middleware ordered `PoisonQueueWithFilter` (routing exhausted or permanent failures to `payouts.dlq`) -> `Retry` (3 retries, skipping `command.IsRejected(err)` and permanent decode errors) -> `Recoverer`.
8. Outbound `BankPayoutGateway` HTTP calls run inside `payouts/infra/gateways` using an injected `*http.Client` with a 2-second timeout and `Idempotency-Key` set to `payout_id`.
