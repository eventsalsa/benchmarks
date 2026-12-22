# Lending Infrastructure

## Persistence

- State-Based PostgreSQL CQRS (`eventsalsa.dev/cqrs/persistence`): aggregate rows live in `lending_copies` and `lending_late_fees` with optimistic concurrency enforced by `WHERE version = $N`; missing rows load as initial state at version 0. There is no event store.
- Migration `00002_reservations_and_fee_summary.sql` extends `lending_copies` with `ready_reservation_id`, `ready_patron_id`, `reservations_json`, and `cancelled_reservation_ids_json`, and creates the `reservations` and `patron_late_fee_summaries` read model tables.
- Inline projections live in `catalog_entries`, `reservations`, `late_fee_ledger`, and `patron_late_fee_summaries` and are updated in the same `pgx.Tx` as the aggregate write, so reads reflect committed commands immediately (read freshness: strong, same-transaction inline). `catalog_entries.status` transitions to `reserved` on `ReservationReady` and to `available` when a ready hold is cancelled; `reservations` tracks `queued`, `ready`, `claimed`, and `cancelled`; `patron_late_fee_summaries` increments `fee_count` and `total_amount_cents` and keeps `last_assessed_at = GREATEST(existing, assessed_at)` for each `LateFeeAssessed`.

## Transactional Outbox and Forwarder

- Watermill SQL outbox (`github.com/ThreeDotsLabs/watermill-sql/v4`) with a single unpartitioned `outbox_messages` table (`payload BYTEA`, `metadata JSON`, `PRIMARY KEY (transaction_id, offset)`) and a single `outbox_offsets` table. Outbox partitioning and retention are not enabled for this iteration; the default is the unpartitioned single table and operators must revisit partitioning/retention once expected outbox volume is known.
- The forwarder uses consumer group `lending.outbox_forwarder` in `outbox_offsets` (zero offset row pre-seeded as `offset_acked = 0`, `last_processed_transaction_id = '0'`). Publishers use `AutoInitializeSchema: false`; subscribers use `InitializeSchema: false`; SQL migrations own the schema.
- The pgx pool uses `pgx.QueryExecModeExec`; a custom schema adapter converts `[]byte` metadata insert arguments to `text` so PostgreSQL accepts them for the `JSON` metadata column.
- Destination contract messages are published through `forwarder.NewPublisher` inside the aggregate transaction and relayed by `forwarder.NewForwarder` managed by the service bootstrap alongside the consumer Watermill router.

## Encryption and Poison Queue

- KEK provider: local in-process KEK (`eventsalsa.dev/encryption/kek/local`) wrapped by `kek.CachingKeyring` (TTL 30s, max 1000 entries). The configured KEK ID is `lending-outbox-v1`; key material is supplied through `LENDING_KEK_BASE64` (32 raw bytes, base64 encoded), with a development default when unset.
- DEK storage: `eventsalsa.dev/encryption/postgres` defaults (`infrastructure.encryption_keys` and `infrastructure.encryption_keys_tombstones`).
- Sensitive contract `lending.integration.loan_returned_late.v1` is whole-payload encrypted with `entity` scope: `MetaEncryption: entity`, `eventsalsa_enc_scope: patron`, `eventsalsa_enc_scope_id: <patron_id>`, `eventsalsa_enc_kv: <key_version>`, and `eventsalsa_enc_v: 1`. AAD is always `messaging.BuildAAD(msg.UUID, msgType, "lending")`; physical topic names are never part of AAD.
- `lending.integration.copy_registered.v1` is published plaintext with `MetaEncryption: none`.
- Consumer handler middleware order (outermost first, attached per handler): `PoisonQueueWithFilter` (topic `eventsalsa.poison`) -> bounded `Retry` -> `Recoverer` -> `Decrypt` -> handler. The poison queue therefore receives ciphertext only. `Decrypt` clones the message with `msg.Copy()` before replacing the payload.
- A destroyed patron DEK (`encryption.ErrKeyDestroyed`, including tombstone detection after `DestroyKeys`) is acknowledged and skipped cleanly without retry or poison routing.

## Buses, Delivery, and Runtime

- Command bus middleware order (outermost first): `command.ObservabilityMiddleware` -> `command.DisallowNestedCommandMiddleware` -> optional instrumentation middleware -> `command.RetryMiddleware` (retries transient concurrency conflicts, never business rejections).
- Query bus middleware order (outermost first): `query.ObservabilityMiddleware` -> `query.DisallowInCommandMiddleware`.
- HTTP delivery uses contract-first OpenAPI with `ogen` (`contracts/openapi/lending/v1/openapi.yaml`, generated into `internal/delivery/http/api`). All endpoints require `bearerAuth`; `POST /v1/copies` requires role `librarian`, checkout, return, reservation, and reservation cancellation require role `patron`, and reads accept either authenticated role. Missing/invalid credentials return 401 and insufficient role returns 403 before `command.Bus`.
- HTTP endpoints: `POST /v1/copies` (`201`), `GET /v1/copies`, `GET /v1/copies/{copyId}` (`200`/`404`), `POST /v1/copies/{copyId}/checkouts` (`200`), `POST /v1/copies/{copyId}/returns` (`200`), `POST /v1/copies/{copyId}/reservations` (`201`), `DELETE /v1/copies/{copyId}/reservations/{reservationId}` (`200`), `GET /v1/copies/{copyId}/reservations` (`200`), `GET /v1/late-fees`, `GET /v1/late-fees/{feeId}` (`200`/`404`), and `GET /v1/patrons/{patronId}/late-fee-summary` (`200`). The patron summary endpoint returns `200` with `feeCount: 0`, `totalAmountCents: 0`, and no `lastAssessedAt` when the patron has no assessed fees.
- Authentication uses configured opaque bearer tokens mapped to a role and subject identifier (`LENDING_AUTH_TOKENS` JSON or the local development defaults documented in `bootstrap/config.go`).
- Deployment topology is a single runnable `cmd/server` exposing HTTP and running the Watermill router with the outbox forwarder, shutting down HTTP, forwarder, and router gracefully on SIGINT/SIGTERM.
- Pool sizing: default `pgxpool` max connections 10 (configurable via `LENDING_DB_MAX_CONNS`), leaving headroom for concurrent HTTP requests, the outbox forwarder, and test workers.
