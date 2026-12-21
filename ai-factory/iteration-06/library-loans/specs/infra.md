# Infrastructure Overrides

Operational parameters pinned for `library-loans` beyond baseline stack defaults.

## Persistence & Concurrency

1. The `lending` bounded context uses pure **State-Based** PostgreSQL CQRS via `eventsalsa.dev/cqrs/persistence` (`StateRepository`, `FromStateRepository` / `NewAdapter`) with explicit `pgx.BeginFunc` transactions and `WHERE version = $N` optimistic concurrency control on `lending.copies`. Production code has zero imports of `eventsalsa.dev/store`, `eventsalsa.dev/consumer`, or `eventsalsa.dev/cqrs/persistence/postgres`.
2. Relational tables reside in PostgreSQL schema `lending`: `copies` (current aggregate row with `version`), `loans` (per-loan records owned by `Copy` aggregate for durable idempotent return checks), `reservations` (per-reservation queue records owned by `Copy` aggregate), `catalog_views` (async read model), `catalog_cancelled_reservations` (per-`(copy_id, reservation_id)` cancellation tombstones ensuring out-of-order `ReservationCancelled` -> `ReservationReady` suppression), `late_fees` (async read model), `reservations_view` (async read model), `watermill_outbox` (transactional SQL outbox), and `watermill_offsets_*` (Watermill SQL subscriber offset tracking).
3. Query handlers execute reads inside explicit read-only transactions (`pgx.TxOptions{AccessMode: pgx.ReadOnly}`) via an `InReadTx` helper without storing transactions in `context.Context`.

## Transactional SQL Outbox & Messaging

4. Aggregate writes enqueue published integration contracts inside the exact same `pgx.Tx` using `github.com/ThreeDotsLabs/watermill-sql/v4` (`watermillsql.NewPublisher(watermillsql.TxFromPgx(tx), ...)` wrapped by `forwarder.NewPublisher`).
5. A `forwarder.NewForwarder` relays pending `watermill_outbox` rows to the broker topic declared on the envelope (`lending.integration.<event>.v1`).
6. Async projection updates (`catalog_views`, `late_fees`, `reservations_view`) run on a shared Watermill `Router` ordered outermost-first: `middleware.PoisonQueueWithFilter` -> bounded `middleware.Retry` (skipping `command.IsRejected(err)` and permanent decode errors) -> `middleware.Recoverer`. Poison messages route to `lending.dlq`.
7. Outbound integration messages propagate `event_id` and `trace_id` in Watermill `Message.Metadata` and use Protobuf wire payloads (`contracts/protos/lending/v1/`).

## Connection Pooling & PgBouncer Compatibility

8. PostgreSQL connections use `pgx.QueryExecModeExec` for PgBouncer transaction-pooling compatibility. Because `QueryExecModeExec` sends `[]byte` parameters as `bytea`, a custom `watermill-sql/v4` PostgreSQL schema adapter encodes JSON `payload` and `metadata` columns as text.
9. Service and integration `pgxpool.Pool` instances configure `MaxConns = 10` and `idle_in_transaction_session_timeout = 10s`, leaving headroom for concurrent API calls, the outbox forwarder, and Watermill subscribers.
10. Integration test database resets run inside one transaction, truncating `watermill_offsets_*` before `watermill_outbox`, re-seeding the zero offset (`'0'`), and truncating `catalog_cancelled_reservations` before `catalog_views` to match projection lock ordering and avoid lock-order deadlocks.

## Delivery & Wire Contracts

11. REST query endpoints serialize Protobuf responses with `protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}`.
12. Write endpoints authenticate callers at the HTTP edge before `command.Bus.Dispatch` and map `lending/public` sentinel errors to HTTP status codes without importing `lending/domain`.
