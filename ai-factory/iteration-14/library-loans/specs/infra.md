# Library Loans Infrastructure & Runtime Architecture

Single source of truth for runtime and architecture choices across `library-loans`.

## Persistence & Schema Isolation

- **Persistence style:** State-based PostgreSQL 17 (`eventsalsa.dev/cqrs/persistence`) using explicit `pgx` transactions and optimistic concurrency control (`version` column checked on every update).
- **Per-BC schemas:** Five isolated schemas owned by `app_migrator`: `patrons`, `catalog`, `loans`, `fines`, `audit`.
- **Roles & pooling:** `app_rw` / `app_ro` (`LOGIN NOINHERIT`) wrapped with transaction-scoped `SET LOCAL ROLE <bc>_rw|<bc>_ro` per context; dedicated `<bc>_worker` (`LOGIN INHERIT`) roles for each BC's async workers/forwarders. Zero credentials embedded in version-controlled `.sql` migrations (provisioned out-of-band via `infra/local/init-roles.sh` in local/E2E environments).
- **Migrations:** Per-BC SQL migrations under `services/backend/internal/component/<ctx>/infra/migrations/` managed with `goose`. First migration per BC creates schema, `<bc>_rw`/`<bc>_ro` `NOLOGIN` roles, and default privileges (no `PASSWORD` clauses).
- **Same-tx uniqueness guards:**
  - `patrons.patrons`: unique `email_blind_index` (HMAC-SHA256 using `BLIND_INDEX_KEY`) where `status != 'erased'`.
  - `loans.loans`: partial unique index on `(copy_id) WHERE status = 'active'` preventing concurrent double-checkout.
  - `loans.patron_eligibility` / `loans.copy_availability`: local replicated state tables backing `PatronEligibility` and `CopyAvailability` aggregates (updated via `patrons.integration.*` and `catalog.integration.*` contracts).
  - `fines.fines`: unique index on `(loan_id)` for idempotent late-fee assessment.
  - `fines.patron_fine_balances`: per-patron authoritative unpaid fine balance (`total_unpaid_cents`, locked `FOR UPDATE`) updated atomically on `LateFeeAssessed`, `FinePaid`, and `FineWaived`.
  - `audit.audit_records`: unique index on `(action, loan_id)` for idempotent audit recording.
- **Transactional outbox:** Each publishing context (`patrons`, `catalog`, `loans`, `fines`) maintains its own unpartitioned binary-safe `BYTEA` `<bc>.outbox` table committed inside the exact same PostgreSQL transaction as the aggregate state mutation.

## Messaging & Dead-Letter Queue

- **Broker:** NATS JetStream (`nats:2-alpine`) via Watermill (`watermill` + `watermill-sql` + `watermill-nats/v2`).
- **Stream & consumer isolation:** One JetStream stream per publishing context (or `LIBRARY_LOANS` stream capturing `*.integration.*`); each independent subscriber (`loans` patron sync, `loans` copy sync, `catalog` checkout status, `catalog` return disposition, `fines` late fee, `patrons` unpaid-fines auto-suspension, `audit` checkout audit, `audit` return audit) uses its own durable consumer group so failures retry/dead-letter independently without stalling siblings.
- **Consumer middleware order (outermost-first):** `Durable Poison Sink -> Bounded Retry -> Panic Recovery -> Decryption -> Handler`. Outbox forwarders relay opaque envelopes without consumer retry/decrypt/poison middleware.
- **Durable DLQ (`eventsalsa.dev/dlq`):** Colocated `<bc>.dlq_entries` and `<bc>.dlq_archive` tables owned by per-BC migrations. Wired into `cmd/dlq` (`stats`, `list`, `redrive`, `resolve`, `discard`, `scrub`, `purge`). Unrecoverable or malformed messages persist durably as raw bytes (preserving ciphertext, never decrypted plaintext).

## Field Encryption & Secrecy (`patrons`)

- **Encrypted fields:** `patrons` `email`, `phone`, and `address` (`@encrypt(erasable, by: patron_id)`).
- **Mechanism:** Envelope encryption with subject-scoped DEKs stored in `patrons.encryption_keys` (wrapped by root KEK from `ENCRYPTION_KEK` env var — 32-byte base64 key, zero fallback default). Crypto-shredding deletes/destroys the patron's DEK on `ErasePatronData`.
- **Blind index:** Deterministic HMAC-SHA256 of normalized lowercase email keyed by `BLIND_INDEX_KEY` (32-byte base64 key, zero fallback default) for uniqueness checks without plaintext storage; cleared on `ErasePatronData`.
- **Wire & log hygiene:** Cross-context integration contracts omit all patron contact PII. Logs never record request bodies, contact fields, DSNs, broker credentials, or encryption keys.

## Edge Transport, Auth & Contracts

- **REST API:** OpenAPI 3 + `ogen` under `contracts/openapi/library-loans/v1/openapi.yaml`, generated into `services/backend/internal/delivery/openapi/v1/` via `//go:generate`.
- **Authentication & RBAC:** Signed JWT bearer tokens (`AUTH_SIGNING_KEY` env var — HS256 secret, zero fallback default) with `sub` (caller ID) and `role` (`librarian`, `manager`, or `patron`). Explicit operation-to-role authorization in `ogen` security handler keeps `401` (unauthenticated) distinct from `403` (unauthorized).
  - `patron`: read-only self-scoped access (`sub == patron_id`) to own profile, loans, and fines, plus catalog reads.
  - `librarian`: routine patron/catalog/loan/fine-payment operations and reads; **cannot** call `POST /v1/patrons/{patron_id}/reinstate`, `POST /v1/patrons/{patron_id}/override-suspension`, or `POST /v1/fines/{fine_id}/waive` (`403 forbidden`).
  - `manager`: all `librarian` operational permissions **plus** exclusive authority over `ReinstatePatron`, `OverrideSuspension` (recording manager `sub` as `overridden_by`), and `WaiveFine`.
  - Zero test bypass headers, flags, or backdoor endpoints.
- **Error mapping:** Domain business refusals (`command.IsRejected`) and invalid/untrusted requests map to uniform, non-disclosing `4xx` JSON responses (`400`/`401`/`403`/`404`/`409`) without leaking SQL states, stack traces, or internal details.
- **Public contracts:** All-Protobuf under `contracts/protos/<ctx>/{commands,queries,events}/v1/` generated via `buf` into `services/backend/internal/component/<ctx>/public/{commands,queries,events}/v1/`.
- **DI composition:** Uber `fx` in `services/backend/internal/bootstrap/`, keeping runtime seams decoratable for `eventsalsa-choreo-trace` integration tests.
- **Runtime env vars (no fallback defaults for secrets/endpoints):** `DATABASE_URL`, `<BC>_WORKER_DATABASE_URL` (or `WORKER_DATABASE_URL` per worker), `MIGRATOR_DATABASE_URL` (migrations only — never mounted in API/worker), `NATS_URL`, `AUTH_SIGNING_KEY`, `ENCRYPTION_KEK`, `BLIND_INDEX_KEY`.

## Verification Gates

- Baseline: `make check` (`fmt`, `vet`, `lint`, `arch`, `build`, `test`, `security`, `buf-lint`, `check-specs`, `check-events`).
- Integration & Choreography: `make test-integration` (`-tags=integration` against real PostgreSQL with `CHOREO_TRACE_OUT`), `choreo verify`, and `choreo diff -base ./specs -head <trace>` (`+0 / -0 / ~0`).
- Containerized E2E: `make test-e2e` (Venom suite under `iter14-library-loans-e2e`, ports `19310-19313`, verifying cold-start migrations, real JWT `401`/`403` RBAC, checkout/return intact/damaged/overdue/damaged+overdue flows via bounded polling, `@encrypt` canary secrecy across PostgreSQL/NATS/container logs, and malformed-message DLQ durability).
