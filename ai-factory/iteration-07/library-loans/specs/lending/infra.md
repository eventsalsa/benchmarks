# Lending Infrastructure Profile

1. Persistence: Pure State-Based PostgreSQL CQRS using `eventsalsa.dev/cqrs/persistence` and `pgx/v5` (zero `eventsalsa.dev/store`, `eventsalsa.dev/consumer`, or `eventsalsa.dev/cqrs/persistence/postgres` imports).
2. Optimistic concurrency: `copies` and `patron_accounts` store an integer `version` column and update with `WHERE id = $1 AND version = $2`, returning `persistence.ErrConcurrencyConflict` when zero rows are affected.
3. Transactional outbox: Watermill SQL outbox (`github.com/ThreeDotsLabs/watermill-sql/v4`) writes Protobuf payloads into a single `watermill_outbox` table (overriding `GenerateMessagesTableName`) inside the same `pgx.Tx` as aggregate state writes, using a custom PostgreSQL schema adapter compatible with `pgx.QueryExecModeExec`.
4. Outbox forwarder & broker: `forwarder.NewForwarder` relays pending `watermill_outbox` rows to an in-process Watermill GoChannel pub/sub (single-process modular monolith; swap transport via `bootstrap` if multi-node deployment is added).
5. Topics:
   - Integration contract topic: `lending.integration.loan_returned.v1` (Protobuf `LoanReturnedEvent`, published on every return).
   - Integration contract topic: `lending.integration.late_return_recorded.v1` (Protobuf `LateReturnRecordedEvent`, published on late returns and consumed by `LateFeePolicy` subscriber).
   - Internal projection topic: `lending.internal.late_fee_assessed.v1` (Protobuf `LateFeeAssessedEvent`, consumed by `patron_late_fees` async projection subscriber).
6. Router middleware ordering (outermost first): `middleware.PoisonQueueWithFilter` (routing permanent errors to `lending.dlq`) -> bounded `middleware.Retry` (skipping `command.IsRejected(err)` and permanent decode errors) -> `middleware.Recoverer`.
7. Query execution mode & pools: `pgx.QueryExecModeExec` for PgBouncer compatibility; API/test `pgxpool` `MaxConns = 12` leaving headroom for forwarder and concurrent subscriber workers against PostgreSQL default limits.
8. Delivery & auth edge: REST JSON HTTP server under `internal/delivery/http/` using `protojson` for Protobuf query DTOs. All command/query routes require an `Authorization: Bearer <token>` HMAC-SHA256 signed token carrying `sub` (UUID) and `role` (`librarian` or `patron`). `Librarian`-only routes reject non-librarians with HTTP `403`; unauthenticated or invalid tokens fail with HTTP `401`.
9. Contract codegen: `.proto` schemas live under `contracts/protos/lending/v1/` and generate Go stubs into `services/backend/internal/component/lending/public/events/v1/` (and `commands/v1` / `queries/v1` as separate proto files/packages or `buf` config avoiding `PACKAGE_SAME_GO_PACKAGE`) using `buf` and module-pinned `go tool protoc-gen-go`.
