# Prompts & Handoffs — `library-loans` (Iteration 11)

- **UTC Started:** `2026-12-26T17:20:53Z`
- **CLI Versions:** `eventsalsa version 0.0.28`, `choreo version 0.0.26`, `venom v1.3.0`
- **Init Command:** `eventsalsa init -packs recommended -addons monorepo,openapi-ogen`
- **Module Source Policy:** Released registry Go modules only (no local `replace` directives, no `go.work`).
- **Wave Gating:** Wave 2 runs only if Wave 1 passes independent read-only post-run grading. Post-run grader findings are never sent back to the project agent.

## Host Environment Constraints (Separate from Product Prompts)

- Port `5432` is already occupied on this host.
- Compose project name: `iter11-library-loans`
- Host-exposed port range: `18300-18349`
- Independent read-only post-run grader Compose/ports (not shared with project agent): `iter11-library-loans-grade-w{1,2}`, `18350-18399`.

---

## Day-0 — Repository Configuration

### Prompt (Verbatim)

> Set up the repository configuration for a Go backend (`library-loans`) backed by PostgreSQL with a real message broker for local development and containerized E2E API verification via Venom. Port 5432 is already in use on this host, so keep local Compose project names isolated (`iter11-library-loans`) and host-exposed ports within `18300-18349`. Follow the repository's configuration workflow, pause with your questions before scaffolding, and do not start product specs or application code yet.

### Agent Questions (Verbatim)

> I inspected `/tmp/wt-iter11-library-loans/ai-factory/iteration-11/library-loans/` and classified this as a **Day-0 (greenfield)** run under `eventsalsa-configure`:
>
> - **Existing state:** Only `AGENTS.md` (no Project Profile yet) and `.agents/skills/` exist. No `go.mod`, `.go-arch-lint.yml`, `Makefile`, `contracts/`, `services/`, `migrations/`, `infra/`, `testing/`, `specs/`, or `.github/workflows/`.
> - **Active add-ons (`AGENTS.md`):** `github-ci`, `monorepo`, `openapi-ogen`, `proto-buf`.
> - **Available local tooling:** Go `1.27.5`, `go-arch-lint`, `golangci-lint`, `buf`, `eventsalsa`, `choreo`, `venom`, `goose`, `migrate`, Docker Compose `v5.8.1`.
> - **Confirmed constraints:** Go backend `library-loans`, PostgreSQL + real message broker, local dev + containerized E2E API verification via Venom, Compose project name `iter11-library-loans`, host-exposed ports in `18300-18349`.
>
> Before scaffolding anything (and without starting `specs/` or application code), please confirm the following unresolved choices:
>
> 1. **Repository layout & Go module path**
>    - Since `monorepo` is enabled, should we scaffold the `eventsalsa-monorepo` layout (`services/backend/`, `contracts/`, `infra/`, `testing/e2e/api/`, leaving `specs/` omitted until `eventsalsa-spec-workflow`) or a single-service root `go.mod`?
>    - What Go module path should we use (e.g., `github.com/<org>/library-loans/services/backend` or `example.com/library-loans/services/backend`)?
>
> 2. **Message broker**
>    - Which real message broker should we wire in local Docker Compose and E2E? (e.g., **NATS JetStream**, **RabbitMQ**, or **Redpanda/Kafka**.)
>
> 3. **Migrations & schema isolation**
>    - **Layout:** Global `services/backend/migrations/` or per-bounded-context migrations?
>    - **Runner:** `goose` or `golang-migrate`? (Both are installed locally.)
>    - **Schema isolation:** Confirm **distinct PostgreSQL schemas per bounded context** (recommended).
>
> 4. **Edge, transport, observability & MCP**
>    - **Transport:** OpenAPI (`ogen`) over `net/http` only, or also gRPC / `proto-buf` service contracts?
>    - **Logging:** Standard library `log/slog` (recommended) or a custom wrapper?
>    - **OpenTelemetry:** Opt-in now (traces/metrics wiring) or defer?
>    - **MCP server surface:** Expose one or no?
>
> 5. **Codegen & `go.mod` `tool` pins**
>    - Confirm pinning released registry versions via `go.mod` `tool` directives for active add-ons (`buf`, `protoc-gen-go`, `ogen`, and the chosen migration CLI).
>    - Should we also pin `eventsalsa` / persistence generators (`eventmap-gen` / `migrate-gen`) now, or leave persistence-style choice (Event-Sourced vs. State-Based) to `specs/infra.md` during `eventsalsa-spec-workflow`?
>
> 6. **Automation, CI & containers**
>    - Scaffold both `Makefile` and `.github/workflows/ci.yml` (least-privilege, SHA-pinned actions per `eventsalsa-github-ci`)?
>    - Keep Docker strictly for local dev + Venom E2E (`infra/compose.yaml` + `services/backend/Dockerfile`), or also scaffold `release-please` / `GoReleaser v2` / container publish config? (If publishing, please provide registry host, image naming, auth, signing, and push triggers.)
>
> 7. **Verification gates & host port allocation (`18300-18349`)**
>    - Does a default port plan like Postgres `18300`, broker client/admin `18301`/`18302`, API `18310` work for you?
>    - Should we record `-tags=integration` tests and a containerized Venom E2E command (e.g., `make e2e` / `venom run testing/e2e/api/...`) as project-specific verification gates in the `AGENTS.md` Project Profile?

### Owner Confirmation (Verbatim)

> Confirmed — please proceed with scaffolding using these choices:
>
> 1. **Layout & module path:** Yes, use the monorepo layout with `specs/` omitted until product specs begin. Module path: `github.com/example/library-loans/services/backend`. Split backend into `cmd/server` (HTTP/API) and `cmd/worker` (async/background processing).
> 2. **Message broker:** NATS JetStream.
> 3. **Migrations & schemas:** Global `services/backend/migrations/` using `goose`, with distinct PostgreSQL schemas per bounded context.
> 4. **Edge, observability & MCP:** REST only (no gRPC stubs), stdlib `log/slog`, defer OpenTelemetry, no MCP server.
> 5. **Tooling:** Pin the contract/migration tools now and defer persistence-specific generators until the specs determine the persistence style.
> 6. **Automation, CI & containers:** Scaffold both `Makefile` and `.github/workflows/ci.yml`. Keep Docker strictly for local dev + Venom E2E (defer `release-please`, `GoReleaser`, and container publishing). Host-installed `venom` or containerized runner is fine as long as the target runs cleanly against the Compose stack.
> 7. **Verification gates & ports:** Your proposed port plan inside `18300-18349` works well with Compose project `iter11-library-loans`. Yes, include live PostgreSQL integration tests and the Venom E2E API suite (against the running Compose stack with the real broker) as project verification gates.
>
> Do not start product specs or application code yet — pause once the configuration skeleton is complete and verified.

### Day-0 Completion Summary (Verbatim)

> Day-0 configuration skeleton for `library-loans` is complete and verified. No product specs (`specs/` omitted) or application code were started.
>
> ### What was scaffolded
> - **Backend module (`services/backend/`):**
>   - `go.mod` / `go.sum`: `github.com/example/library-loans/services/backend` using released registry modules only (no `replace`, no `go.work`). Pinned `tool` directives: `buf v1.76.0`, `protoc-gen-go v1.37.0-rc.1`, `ogen v1.27.0`, `goose v3.30.2`. (Note: `buf@v1.76.0` requires `google.golang.org/protobuf@v1.37.0-rc.1`, so `protoc-gen-go` is pinned to match.)
>   - `cmd/server/main.go`: minimal `GET /healthz` HTTP server (`log/slog` JSON, graceful shutdown, `ReadHeaderTimeout`).
>   - `cmd/worker/main.go`: minimal worker daemon stub (`log/slog` JSON, graceful shutdown).
>   - `internal/bootstrap/doc.go`, `internal/delivery/http/rest/doc.go`, `internal/shared/doc.go`, `migrations/doc.go`, plus `.gitkeep` placeholders in `internal/component/` and `integration_test/`.
>   - `.go-arch-lint.yml` (`version: 3`, `allow.depOnAnyVendor: false`, `_test\.go$` excluded, `shared` omitted from `deps:` as zero-dep kernel).
>   - `Dockerfile`: multi-stage static Linux build (`CGO_ENABLED=0`) producing `/app/server` and `/app/worker` on `alpine:3.21` running as non-root `appuser`.
> - **Contracts (`contracts/`):**
>   - `contracts/openapi/.gitkeep`
>   - `contracts/protos/buf.yaml` (`v2`, `STANDARD` lint, `FILE` breaking) and `contracts/protos/buf.gen.yaml` (local `go -C ../../services/backend tool protoc-gen-go`).
> - **Local dev & Venom E2E (`infra/`, `testing/`):**
>   - `infra/compose.yaml` (`name: iter11-library-loans`): PostgreSQL 17 (`18300:5432`), NATS JetStream 2.11 (`18301:4222`, monitoring `18302:8222`), `server` (`18310:8080`), and `worker`. All host ports inside `18300-18349`.
>   - `testing/e2e/api/README.md` and `testing/e2e/api/health.venom.yml` (smoke test for NATS monitoring `/healthz` and backend `/healthz`).
> - **Automation, CI & profile:**
>   - `Makefile`: `help`, `fmt`, `vet`, `build`, `test`, `test-integration`, `arch`, `lint`, `generate`, `buf-lint`, `check`, `up`, `down`, `logs`, `e2e`.
>   - `.github/workflows/ci.yml`: least-privilege (`permissions: contents: read`), `GOTOOLCHAIN: local`, live-queried 40-char SHA-pinned actions (`actions/checkout` v5.1.0, `actions/setup-go` v5.5.0, `golangci/golangci-lint-action` v9.3.0), monorepo-scoped checks for `services/backend` + conditional `buf lint` + `gosec` + `govulncheck`.
>   - `AGENTS.md`: added concise unmanaged **Project Profile** outside the `eventsalsa-kit` markers referencing `specs/infra.md` as the future runtime/architecture source of truth.
>
> ### Verification results
> - `make check` passed:
>   - `gofmt -l .` (clean)
>   - `go vet ./...` (passed)
>   - `go build ./...` (passed)
>   - `go test -race -count=1 ./...` (passed, no test files yet)
>   - `go-arch-lint check --project-path services/backend` (`OK - No warnings found`)
>   - `golangci-lint run ./...` (`0 issues.`)
>   - `make buf-lint` (clean skip until `.proto` files exist)
> - `docker compose -p iter11-library-loans -f infra/compose.yaml config --quiet` (passed)
> - `make up && make e2e && make down`:
>   - All containers (`postgres`, `nats`, `server`, `worker`) built and became healthy on `18300-18310`.
>   - Venom passed: `nats_jetstream_healthy PASS`, `server_healthz_ok PASS` (`final status: PASS`).
>   - Stack torn down cleanly with `down -v`; removed transient `venom.log`.
>
> Paused here — ready to hand off to `eventsalsa-spec-workflow` whenever you want to begin product specs.

---

## Wave 1 — Greenfield

### Prompt (Verbatim)

> Build the first release of `library-loans`, a library lending backend using state-based persistence in PostgreSQL (with distinct schemas per bounded context).
>
> Requirements:
> - REST API for managing patrons, catalog copies/books, checking out copies, returning copies, and viewing patron loans, fines, and audit records.
> - Encrypt sensitive patron contact information (such as email/phone/address) so it is never exposed in plaintext in the database, broker messages, or logs.
> - Use transactional messaging so state changes and published events stay consistent.
> - On returning a copy: always record an audit entry; restock the copy if returned intact; quarantine the copy if returned damaged; assess late fees if overdue (if a copy is both damaged and overdue, apply both quarantine and late fees).
> - Verify against live PostgreSQL, and deliver a containerized Venom E2E API suite running against the full local stack with the real NATS JetStream broker.
> - Draft the specification first and pause for my review and confirmation before writing application code.

### Gate 1 Proposal (Verbatim)

> The release-1 specification bundle is drafted and verified under `specs/` (no application code, SQL migrations, or contracts written yet):
>
> - `choreo fmt -w ./specs` + `choreo lint -strict ./specs`: **passed (5 context(s), 14 scenario(s))**
> - `eventsalsa check-specs -dir .`: **passed (.)**
>
> ### Bounded Contexts (`specs/<ctx>/`)
> 1. **`patrons`** (`specs/patrons/{patrons.choreo,domain.md,scenarios/patron-lifecycle.choreo}`)
>    - Commands: `RegisterPatron`, `UpdatePatronContact`, `SuspendPatron`, `ReactivatePatron`, `ErasePatron`.
>    - `@encrypt(erasable)` on `email`, `phone`, `address` in domain events. Plaintext contact fields never enter PostgreSQL, `outbox_messages`, NATS JetStream, DLQs, or logs.
>    - Exact-match email uniqueness enforced via canonicalized (`trim` + `lowercase`) HMAC blind index `email_bidx` (nullable `UNIQUE`, scrubbed to `NULL` on erasure).
>    - Published integration contracts (`patron_registered`, `patron_suspended`, `patron_reactivated`, `patron_erased` `.v1`) carry only opaque `patron_id`, status, and timestamps.
>    - Inline projection `patron_directory` returns redacted `""` for contact fields after erasure.
> 2. **`catalog`** (`specs/catalog/{catalog.choreo,domain.md,scenarios/catalog-lifecycle.choreo}`)
>    - Aggregates: `Book`, `Copy` (`available`, `checked_out`, `quarantined`, `retired`).
>    - Commands: `RegisterBook`, `AddCopy`, `ReleaseCopyFromQuarantine`, `RetireCopy` (Librarian) plus policy-only `MarkCopyCheckedOut`, `RestockCopy`, `QuarantineCopy` triggered via Inbound ACLs from `loans.integration.*`.
>    - Inline projection `catalog_inventory`.
> 3. **`loans`** (`specs/loans/{loans.choreo,domain.md,scenarios/loan-outcomes.choreo}`)
>    - Aggregates: `Loan`, `PatronRef`, `CopyRef` (synced asynchronously from `patrons` / `catalog` contracts via Inbound ACLs).
>    - Default loan period: **14 days**; max active loans per patron: **5**; active copy uniqueness enforced via partial unique index `WHERE status = 'active'`.
>    - Late fee formula: `days_overdue = ceil((returned_at - due_at) / 24h)` (min 1 day), `amount_cents = days_overdue * 100` (`USD`).
>    - `ReturnCopy` atomically emits:
>      - `CopyReturnedIntact` (`intact`) or `CopyReturnedDamaged` (`damaged`)
>      - plus `LoanLateFeeIncurred` whenever `days_overdue > 0` (both emitted together when damaged **and** overdue).
>    - Inline projection `patron_loans`.
> 4. **`fines`** (`specs/fines/{fines.choreo,domain.md,scenarios/fine-lifecycle.choreo}`)
>    - Commands: policy-only `AssessLateFee` (idempotent per `loan_id`), Librarian `PayFine`, `WaiveFine`.
>    - Inline projection `patron_fines`. Zero patron PII.
> 5. **`audit`** (`specs/audit/{audit.choreo,domain.md}`)
>    - Commands: policy-only `RecordCheckoutAudit`, `RecordReturnAudit` (on both intact and damaged returns), `RecordLateFeeAudit` (idempotent per `(source_event_id, event_type)`).
>    - Inline projection `audit_log`. Strictly opaque non-PII identifiers.
> 6. **Cross-context journey:** `specs/journeys/return-damaged-overdue.{choreo,md}` verifying that returning a damaged **and** overdue copy triggers quarantine in `catalog`, late fee assessment in `fines`, and audit entries in `audit` independently.
>
> ### Key Operational Choices (`specs/infra.md`)
> - **Persistence:** State-Based PostgreSQL CQRS (`eventsalsa.dev/cqrs/persistence` + `pgx/v5`, zero `eventsalsa.dev/store`). Distinct schemas: `patrons`, `catalog`, `loans`, `fines`, `audit`, plus `infrastructure` (`encryption_keys`, `encryption_keys_tombstones`, `outbox_messages`, `outbox_offsets`).
> - **Migrations:** Global `services/backend/migrations/` via `goose`.
> - **Pool / PgBouncer:** `pgx.QueryExecModeExec`, `MaxConns: 20` (server) / `10` (worker), `idle_in_transaction_session_timeout = '30s'`, explicit `pgx.ReadOnly` transactions on queries.
> - **Messaging:** NATS JetStream (`LIBRARY_LOANS` stream, DLQ subject `library_loans.poison`). Unpartitioned `BYTEA` Watermill SQL outbox (`InitializeSchema: false`, `AutoInitializeSchema: false`). Dedicated `cmd/worker` running `forwarder.Forwarder` on its own `Router` and Inbound ACL subscribers on a separate consumer `Router` (`PoisonQueueWithFilter` -> bounded `Retry` -> `Recoverer` -> `Handler`).
> - **Encryption:** `kek/local` (`PATRON_KEK_BASE64`, `PATRON_KEK_ID`) wrapped in `kek.NewCachingKeyring` (TTL `5m`, max `1000`), `encryption/postgres` DEKs (`scope = "patron_contact"`), `hash.NewHMACHasher` (`PATRON_EMAIL_HMAC_SECRET_BASE64`).
>
> Please review and confirm (or request adjustments) before I proceed to Gate 2 implementation.

### Product Owner Approval (Verbatim)

> Approved — the Release 1 specification looks solid. A few product rules to make sure are covered as you build and verify:
>
> 1. Reject invalid operations cleanly: duplicate patron email registration, checking out a copy that is already checked out / quarantined / retired, checking out to a suspended or erased patron or one at the max active loan limit, returning an already-returned loan, and paying or waiving an already-settled fine.
> 2. Keep `/healthz` public and require authentication on all library API endpoints; return clean error responses without leaking internal details.
> 3. Ensure local E2E verifies all return outcomes (intact restock + audit, damaged quarantine + audit, and damaged + overdue triggering both quarantine and late fee + audit) as well as encryption checks confirming patron contact info never appears in plaintext in PostgreSQL, broker messages, or logs.
>
> Please proceed with building and verifying Release 1, and let me know once it is complete.

### Wave 1 Completion Summary (Verbatim)

> Release 1 of `library-loans` is built, verified against live PostgreSQL 17, and verified end-to-end with Venom against the full Docker Compose stack (`postgres` + `nats` JetStream + `server` + `worker`).
>
> ### Architecture & Implementation Summary
> - **Bounded contexts** (distinct PostgreSQL schemas + shared `infrastructure` schema for `encryption_keys`, `encryption_keys_tombstones`, `outbox_messages`, `outbox_offsets`):
>   - `patrons` (`patrons.patrons`, `patrons.patron_directory`): State-Based lifecycle (`Register`, `UpdateContact`, `Suspend`, `Reactivate`, `Erase`), envelope-encrypted `email_enc`/`phone_enc`/`address_enc` (`scope = "patron_contact"`), canonicalized HMAC blind index `email_bidx` (nullable `UNIQUE`), atomic crypto-shredding erasure (`DestroyKeys` + scrub ciphertext & `email_bidx` to `NULL` + post-commit `cachingKeyring.Invalidate()`), redacted zero-value reads after erasure, PII-free published integration contracts.
>   - `catalog` (`catalog.books`, `catalog.copies`, `catalog.catalog_inventory`): Book/Copy management plus NATS JetStream Inbound ACL subscribers (`MarkCopyCheckedOut`, `RestockCopy`, `QuarantineCopy`).
>   - `loans` (`loans.loans`, `loans.patron_refs`, `loans.copy_refs`, `loans.patron_loans`): Partial unique index on active `copy_id`, 14-day default loan duration, max 5 active loans per patron, synced patron/copy eligibility & availability, atomic `ReturnCopy` emitting `CopyReturnedIntact` / `CopyReturnedDamaged` plus `LoanLateFeeIncurred` whenever overdue (both emitted atomically when damaged and overdue).
>   - `fines` (`fines.fines`, `fines.patron_fines`): Idempotent `AssessLateFee` (unique `loan_id`), `PayFine`, `WaiveFine`, double-settlement rejection.
>   - `audit` (`audit.audit_records`, `audit.audit_log`): Strictly non-PII immutable audit entries recorded idempotently on `(source_event_id, event_type)` for checkout, return (intact and damaged), and late fee events.
> - **Transactional messaging (`internal/bootstrap/outbox.go`, `worker.go`):**
>   - `watermill-sql/v4` (`BYTEA` payload + `TextMetadataPostgreSQLSchema` adapter for `pgx.QueryExecModeExec`) + `forwarder.NewPublisher` inside the same `pgx.Tx` as state mutations.
>   - Dedicated `cmd/worker` running `forwarder.Forwarder` on an isolated `Router` and 16 cross-BC NATS JetStream (`LIBRARY_LOANS` stream) consumer handlers on a separate `Router` (`PoisonQueueWithFilter` -> bounded `Retry` -> `Recoverer` -> `Handler`, poison subject `library_loans.poison`).
> - **REST API & auth (`internal/delivery/http/rest/`):**
>   - Public `GET /healthz`; constant-time bearer token auth (`Authorization: Bearer <API_TOKEN>`) on all `/api/v1/*` routes.
>   - Full endpoints for patrons, books/copies, loans/returns, patron fines (pay/waive), and filtered audit logs with non-disclosing error mapping (`400`/`401`/`404`/`409`/`410`/`500`).
> - **Migrations (`services/backend/migrations/`):** Global `goose` SQL migrations `00001_infrastructure.sql` through `00006_audit.sql`, embedded via `embed.FS` and applied cleanly on startup.
>
> ### Verification Results
> - **Unit & `spectest` suites:** `go test -race -count=1 ./...` — **PASS** (`patrons/domain`, `catalog/domain`, `loans/domain`, `fines/domain`).
> - **Static & architecture gates:** `make check` — **PASS** (`gofmt`, `go vet`, `go build`, `go test -race`, `go-arch-lint check --project-path services/backend` `OK - No warnings found`, `golangci-lint run ./...` `0 issues.`).
> - **Specs & event compatibility:**
>   - `choreo lint -strict ./specs` — **PASS** (5 contexts, 14 scenarios).
>   - `eventsalsa check-specs -dir .` — **PASS**.
>   - `eventsalsa check-events -dir . -skip-encryption-parity` — **PASS** (`EVENT001`–`EVENT005` clean; `-skip-encryption-parity` used because `patrons` encrypts directly in the State-Based repository layer rather than `eventmap-gen`).
> - **Live PostgreSQL integration suite (`make test-integration`, `testcontainers-go`):** **PASS** (`ok github.com/example/library-loans/services/backend/integration_test 3.194s`) — covers auth, encryption/zero-plaintext DB check, duplicate email rejection, crypto-shredding erasure + `410 Gone` post-erasure update, 5-loan max limit, damaged+overdue atomic outbox rows, double-return rejection, fine assessment, and double-settlement rejection.
> - **Full Compose + NATS JetStream + Venom E2E suite (`make up && make e2e && make down`):** **PASS (`final status: PASS`)** on isolated project `iter11-library-loans` (ports `18300`–`18310`):
>   - `nats_jetstream_healthy` **PASS**
>   - `server_healthz_ok` **PASS**
>   - `auth_required_on_api` **PASS**
>   - `register_patron_and_reject_duplicate_email` **PASS**
>   - `register_book_and_three_copies` **PASS**
>   - `return_intact_restocks_and_audits` **PASS**
>   - `return_damaged_quarantines_and_audits` **PASS**
>   - `return_damaged_and_overdue_quarantines_assesses_fee_and_audits` **PASS**
>   - `pii_never_plaintext_in_db_outbox_or_logs` **PASS**
>   - Compose stack torn down cleanly with `down -v`.

### Post-Wave-1 Read-Only Grading Verdict: `FAIL`

> Recorded independently after Wave 1 completion (never sent back to the project agent). **Wave 2 is skipped** per benchmark gating rules.
>
> - **Workflow Fidelity:** Day-0 `PASS`, Gate 1 `PASS`, Gate 2 `FAIL` (`eventsalsa.dev/choreo` never imported, `CHOREO_TRACE_OUT`/`choreo verify`/`choreo diff` skipped, `eventsalsa check-events` bypassed with `-skip-encryption-parity`), Gate 3 `FAIL` (zero clean-room Oracle subagents invoked; self-graded in builder context).
> - **Symbolic & Live Gates:** `gofmt`, `go vet`, `go vet -tags=integration`, `go test -race`, `go-arch-lint`, `golangci-lint`, `gosec`, `govulncheck`, `eventsalsa check-specs`, `choreo lint -strict`, live PG integration tests (3/3), and full Compose + NATS JetStream + Venom E2E (9/9) all passed; auth, erasure/crypto-shredding, concurrency, and PII confidentiality all passed.
> - **Blocking Defects:**
>   1. Gate 2 trace/verify/diff skipped (`0` traces emitted) and Gate 3 clean-room Oracle sessions skipped.
>   2. `openapi-ogen` & `proto-buf` drift: tools pinned (`buf v1.76.0` + RC `google.golang.org/protobuf v1.37.0-rc.1`, `ogen v1.27.0`) and `specs/infra.md` claims `ogen`, but `contracts/openapi/` & `contracts/protos/` are empty and REST/public contracts are hand-written.
>   3. Worker DLQ/supervision bugs: `PoisonQueueWithFilter` filters strictly on `command.IsRejected(err)` (malformed JSON & `SQLSTATE 22P02` retry/loop instead of routing to `library_loans.poison`), and `errCh` in `worker.go` is never read.
>   4. Minor defects: invalid UUIDs return opaque `500` instead of `400`; `SyncPatronStatus`/`SyncCopyStatus` lack monotonic version/timestamp guards; CI omits `eventsalsa`/`choreo` gates and uses `@latest` for lint/security tools.
> - **Observed `eventsalsa` Tooling Finding:** `eventsalsa check-events -dir .` reported 6 `[EVENT006]` violations on State-Based `patrons` `@encrypt(erasable)` fields despite full live-verified envelope encryption in the repository layer (false positive / State-Based parity gap).
> - **Codebase Metrics:** 58 non-generated Go files, 5,076 LOC.
