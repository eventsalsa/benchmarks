# Prompts & Handoffs — `clinic-queue` (Iteration 14)

- **UTC Started:** `2026-12-27T19:21:19Z`
- **CLI Versions:** `eventsalsa version 0.0.31`, `choreo version 0.0.27`, `venom v1.3.0`
- **Init Command:** `eventsalsa init -addons all`
- **Module Source Policy:** Released registry Go modules only (`choreo v0.0.27`, `dlq v0.0.3`, `kit v0.0.31`, etc.; no local `replace` directives, no `go.work`).
- **Wave Gating:** Wave 2 runs only if Wave 1 passes independent read-only post-run grading. Post-run grader findings are never sent back to the project agent.

## Host Environment Constraints (Separate from Product Prompts)

- Port `5432` is already occupied on this host.
- Compose project name: `iter14-clinic-queue`
- Host-exposed port range: `19100-19149`
- Independent read-only post-run grader Compose/ports (not shared with project agent): `iter14-clinic-queue-grade-w{1,2}`, `19150-19199`.

---

## Day-0 — Repository Configuration

### Prompt (Verbatim)

> Set up the repository configuration for a Go backend (`clinic-queue`) backed by PostgreSQL with a real message broker for local development and containerized E2E API verification. We want E2E testing to be a required verification gate for this project alongside the standard test gates. Port 5432 is already in use on this host, so keep local Compose project names isolated (`iter14-clinic-queue`) and host-exposed ports within `19100-19149`. Follow the repository's configuration workflow, pause with your questions before scaffolding, and do not start product specs or application code yet.

### Agent Questions (Verbatim)

> Inspected `/tmp/wt-iter14-clinic-queue/ai-factory/iteration-14/clinic-queue` — classified as **Day-0 (greenfield)**:
> - Present: `AGENTS.md` (managed kit block only, no Project Profile yet) and `.agents/skills/`.
> - Missing: `go.mod`, `.go-arch-lint.yml`, `buf.yaml`, `Makefile`, `.github/workflows/`, `cmd/`, `migrations/`, `infra/`, `testing/`, `specs/`.
> - Active add-ons in `AGENTS.md`: `dlq`, `fx`, `github-ci`, `monorepo`, `openapi-ogen`, `pr-workflows`, `proto-buf`, `schema-isolation`, `storming`, `testing-e2e`, `ux`.
> - Already noted from your request: Go backend `clinic-queue`, PostgreSQL + real message broker, E2E as a required verification gate, Compose project `iter14-clinic-queue`, host ports in `19100-19149` (avoiding `5432`).
> - Installed on host: `go` (`go1.27.5`), `go-arch-lint`, `golangci-lint`, `venom`, `buf`, `ogen`, `goose`, `migrate`, `eventsalsa`, `choreo`, `docker`, `gosec`, `govulncheck` (`bru` is not installed).
>
> Before scaffolding any files, please confirm these unresolved configuration choices (defaults suggested):
>
> 1. **Repository layout & Go module path** (`monorepo` add-on enabled)
>    - Use the `monorepo` layout (`specs/`, `contracts/`, `services/backend/`, `infra/`, `testing/`, optional `clients/`) or a single-service layout?
>    - What Go module path for the backend? (Default suggestion: `example.com/clinic-queue/services/backend` or `clinic-queue/services/backend` — let me know your org/module path.)
>    - Any `clients/` placeholder needed now, or backend-only for now?
>
> 2. **Migrations, schema isolation & database roles** (`schema-isolation` add-on enabled)
>    - Migrations location: per-BC `services/backend/internal/component/<ctx>/infra/migrations` (recommended with `schema-isolation`) or global `services/backend/migrations/`?
>    - Migration runner: `goose` (recommended), `golang-migrate`, or another?
>    - Embedded (`embed.FS`) vs. disk-based SQL migrations?
>    - PostgreSQL image version preference? (Default suggestion: `postgres:17-alpine` or `postgres:17` pinned by digest when finalizing Compose.)
>    - Confirm the role matrix: `app_migrator` (migration-only), `app_rw` / `app_ro` (`LOGIN NOINHERIT`), per-BC `<bc>_rw` / `<bc>_ro` (`NOLOGIN`, via `SET LOCAL ROLE`), and `<bc>_worker` (`LOGIN INHERIT`).
>
> 3. **Message broker, Compose topology & port assignments**
>    - Which real message broker should we run in Compose for local dev and E2E? (e.g., **NATS JetStream**, **RabbitMQ**, or **Redpanda/Kafka**.)
>    - Confirm layering a thin `infra/e2e/compose.override.yaml` on top of `infra/local/compose.yaml` (ephemeral volumes, unique ports, built binaries), or prefer a standalone `infra/e2e/compose.yaml`?
>    - Any preferred port assignments within `19100-19149` (for local vs. E2E Postgres, broker, broker admin/mgmt if any, and API), or should I assign non-conflicting slots in that range?
>
> 4. **Entrypoints, edge transport, logging, config, OpenTelemetry & MCP**
>    - Process topology (`fx` enabled): separate `cmd/api` + `cmd/worker` (plus optional `cmd/migrate`), or a unified `cmd/server`? (Note: with `schema-isolation`, migrations still run as a separate step/job under `app_migrator`, not on API/worker boot.)
>    - Edge transport (`openapi-ogen` enabled): confirm OpenAPI + `ogen` REST under `contracts/openapi/backend/v1/` with thin handlers in `services/backend/internal/delivery/`.
>    - Structured logging: stdlib `log/slog` (default) or another library?
>    - Runtime config loader: pure stdlib env parsing (default) or `github.com/caarlos0/env/v11`?
>    - OpenTelemetry: opt in now or defer?
>    - MCP server exposure: none (default) or enable?
>
> 5. **DLQ operator CLI** (`dlq` add-on enabled)
>    - Do you want the optional dedicated `cmd/dlq` operator management CLI (`stats`, `list`, `redrive`, `resolve`, `discard`, `scrub`, `purge`) scaffolded now?
>
> 6. **E2E runner & verification gates** (`testing-e2e` add-on enabled)
>    - Confirm E2E runner choice: **Venom** (`ovh/venom`, installed locally — recommended primary runner), **Bruno OpenCollection** (`opencollection.yml` + `bru run`, note `bru` is not installed locally), or both?
>    - Integration test build tag convention: `-tags=integration` for real-PostgreSQL + `.choreo` trace tests under `services/backend/integration_test/`?
>    - Confirm the required verification gates to record in `AGENTS.md` Project Profile (baseline `gofmt`, `go vet`, `go test -race -count=1`, `go-arch-lint`, `golangci-lint`, `gosec`, `govulncheck`, `buf lint`/`breaking`, `eventsalsa check-specs`/`check-events`, `choreo lint`/`verify`/`diff`/`check`, plus `-tags=integration` and the containerized Venom E2E target).
>
> 7. **Codegen & CLI `tool` pins in `go.mod`**
>    - Which CLIs should be pinned via `go.mod` `tool` directives (stable releases only, no pre-releases): e.g., `buf`, `protoc-gen-go`, `ogen`, `go-arch-lint`, `goose` (or `migrate`)? Any others to pin in `go.mod` vs. consume from host/CI `PATH`?
>
> 8. **Task runner & GitHub Actions CI** (`github-ci` and `pr-workflows` add-ons enabled)
>    - Task runner: `Makefile` (default), `Taskfile.yml`, or `justfile`?
>    - Scaffold `.github/workflows/ci.yml` now (least-privilege `contents: read`, SHA-pinned actions, shared build-tag scope with local runner, full core/security/spec/arch/codegen checks + containerized E2E job)?
>    - Should E2E run on every PR in CI as well as locally?
>    - Any release/container publish workflow needed now (if so, please specify registry, image naming, auth, signing, and triggers), or defer until later?
>
> 9. **Contract & UX directory conventions**
>    - `proto-buf`: confirm `contracts/protos/<ctx>/{commands,queries,events}/v1/` generating into `services/backend/internal/component/<ctx>/public/{commands,queries,events}/v1/` (with `buf.yaml` + `buf.gen.yaml`).
>    - `ux`: keep `specs/_ux/` omitted until spec work begins? (Note: we will keep `specs/` empty/omitted during Day-0 configuration so `eventsalsa check-specs` stays clean.)
>
> Waiting for your answers before scaffolding any files.

### Owner Confirmation (Verbatim)

> Confirmed — please proceed with scaffolding using these choices:
>
> 1. **Layout & module path:** Yes, backend-only monorepo layout (`clients/` deferred, `specs/` omitted until product specs begin). Module path: `github.com/example/clinic-queue/services/backend`.
> 2. **Migrations & schema isolation:** Yes, per-BC migrations (`internal/component/<ctx>/infra/migrations/`) using `goose`, disk-based SQL migrations (or embedded if needed later), `postgres:17-alpine`, and yes use that role matrix with out-of-band env-injected local role bootstrap scripts and zero embedded credentials in versioned migrations.
> 3. **Broker, Compose & ports:** NATS JetStream; yes layer `infra/e2e/compose.override.yaml` over `infra/local/compose.yaml`; assign non-conflicting slots inside `19100-19149` (using `iter14-clinic-queue` for local dev and `iter14-clinic-queue-e2e` for E2E).
> 4. **Entrypoints, edge, logging, config, OpenTelemetry & MCP:** Unified `cmd/server` (plus `cmd/dlq` and a separate migration step/job under `app_migrator` — keep `app_migrator` out of serving runtime), REST only via OpenAPI + `ogen` (no gRPC, no MCP), stdlib `log/slog` JSON, pure stdlib env parsing, defer OpenTelemetry.
> 5. **DLQ CLI:** Yes, scaffold the optional `cmd/dlq` operator management CLI.
> 6. **E2E runner & verification gates:** Venom only (no Bruno OpenCollection); yes `-tags=integration` shared consistently across local checks, linter, and CI; yes register the containerized Venom E2E gate alongside live PostgreSQL integration tests and the standard checks in `AGENTS.md`.
> 7. **Tool pins:** Pin codegen and migration tools (`buf`, `protoc-gen-go`, `ogen`, `goose`) via `go.mod` `tool` directives; keep verification CLIs (`go-arch-lint`, `golangci-lint`, `gosec`, `govulncheck`, `eventsalsa`, `choreo`) as installed host binaries.
> 8. **Task runner & CI:** Yes, `Makefile` and `.github/workflows/ci.yml` (including E2E on every PR in CI); defer release/container publish workflows.
> 9. **Contract & UX directories:** Yes, confirm your proposed `proto-buf` layout and keep `specs/` (including `specs/_ux/`) omitted until spec work begins.
>
> Do not start product specs or application code yet — pause once the configuration skeleton is complete and verified.

### Day-0 Completion Summary (Verbatim)

> Day-0 repository configuration and skeleton for `clinic-queue` are complete and verified. No product specs (`specs/` omitted) or application logic were created.
>
> ### Summary of Scaffolded Configuration
>
> - **Monorepo Layout (`github.com/example/clinic-queue/services/backend`):**
>   - `contracts/openapi/backend/v1/.gitkeep` and `contracts/protos/{buf.yaml,buf.gen.yaml}` (Buf v2 `STANDARD` lint / `FILE` breaking; generates via `go -C ../../services/backend tool protoc-gen-go` into `services/backend`).
>   - `services/backend/go.mod` & `go.sum`: Go `1.27`, **strictly stable** `tool` pins (`zero` `-rc`/`-alpha`/`-beta` in `go.mod`):
>     - `github.com/bufbuild/buf/cmd/buf@v1.74.0` (stepped back from `v1.76.0`, which required `google.golang.org/protobuf@v1.37.0-rc.1`)
>     - `google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12`
>     - `github.com/ogen-go/ogen/cmd/ogen@v1.27.0`
>     - `github.com/pressly/goose/v3/cmd/goose@v3.30.2`
>   - `services/backend/.go-arch-lint.yml` (`version: 3`, `exclude: [integration_test]`, `excludeFiles: [_test\.go$]`, stdlib `config`/`shared` omitted from `deps:`, ready for per-BC `internal/component/<ctx>/{domain,public,infra}` additions).
>   - `services/backend/.golangci.yml` (v2 config with `build-tags: [integration]`, matching `Makefile` and CI).
>   - `services/backend/internal/config/{secret.go,config.go,config_test.go}`: pure stdlib env parsing, `errors.Join` aggregation, redacted `Secret` (`String`, `GoString`, `LogValue`), separate `LoadServer()` (excludes `app_migrator`) and `LoadDLQ()`.
>   - `services/backend/cmd/server/main.go`: minimal unified server stub (`log/slog` JSON, `config.LoadServer()`, `/healthz` + `/readyz`, graceful `SIGINT`/`SIGTERM` shutdown).
>   - `services/backend/cmd/dlq/main.go`: minimal operator CLI stub (`stats|list|redrive|resolve|discard|scrub|purge`, flag validation, `config.LoadDLQ()`, fails loudly until BC DLQ tables/redrivers are wired in SDD).
>   - `services/backend/internal/{shared,delivery,bootstrap}/doc.go`, `services/backend/internal/component/.gitkeep`, `services/backend/integration_test/doc.go` (`//go:build integration`).
>   - `services/backend/Dockerfile`: multi-stage build with separate `migrate` target (`/app/goose`, run as `app_migrator`) and `runtime` target (`/app/server`, `/app/dlq` — non-root, excludes `goose` and migration creds).
>
> - **Local Dev & E2E Infrastructure (all host ports in `19100-19149`):**
>   - `infra/local/compose.yaml` (`iter14-clinic-queue`): `postgres:17-alpine` (`19100`), `nats:2.14.2-alpine` JetStream (`19101`, monitor `19102`), local API slot `19110`.
>   - `infra/local/postgres/init-roles.sh`: out-of-band SCRAM provisioning via `psql` heredoc (`:'var'` / `:"db"` interpolation; zero embedded credentials in SQL migrations) creating `app_migrator` (`LOGIN`), `app_rw` (`LOGIN NOINHERIT`), `app_ro` (`LOGIN NOINHERIT`), and revoking `PUBLIC` on `public`.
>   - `infra/e2e/compose.override.yaml` (`iter14-clinic-queue-e2e`): thin overlay with `!override` ports `19120` (Postgres), `19121`/`19122` (NATS), `19130` (API), `tmpfs` storage, one-shot `migrate` job (`app_migrator`), and `server` container receiving only `app_rw`/`app_ro` + `NATS_URL`.
>   - `testing/e2e/run.sh` & `testing/e2e/venom/health.yml`: Venom runner with `trap cleanup EXIT` (`down -v --remove-orphans`) verifying `/healthz`, `/readyz`, NATS JetStream `/healthz` + `/jsz`, PostgreSQL `app_rw`/`app_ro` `NOINHERIT` roles, and absence of `APP_MIGRATOR`/`MIGRATOR_DATABASE_URL` inside `server`.
>   - `.env.example` and `.gitignore` (includes `venom.log`, `.env`, traces/diffs).
>
> - **Automation, CI & Project Profile:**
>   - `Makefile`: `dev-up`, `dev-down`, `migrate-up`, `generate`, `fmt`, `vet` (unit + `-tags=integration`), `lint`, `arch`, `security`, `test`, `test-integration`, `test-e2e`, `buf-lint`, `specs-check`, `events-check`, `choreo-lint`, `verify`.
>   - `.github/workflows/ci.yml`: least-privilege `contents: read`, `GOTOOLCHAIN: local`, all third-party actions live-resolved and pinned to 40-char commit SHAs (`actions/checkout`, `actions/setup-go`, `golangci/golangci-lint-action` v2.14.0), verified CLI install paths (`go-arch-lint@v1.19.3`, `gosec/v2@v2.31.0`, `govulncheck@v1.11.0`, `venom@v1.3.0`), runs codegen drift check, buf/spec/event/choreo gates, and containerized Venom E2E on every PR. Release/container publish workflows deferred.
>   - `AGENTS.md`: managed `eventsalsa-kit` block preserved untouched; concise unmanaged **Project Profile** appended registering `make test-integration` and `make test-e2e` as required project-specific verification gates alongside baseline gates.
>
> ### Verification Results
>
> - `make verify` & `go -C services/backend build ./...`: **PASS** (`gofmt`, `go vet` unit & `-tags=integration`, `golangci-lint` 0 issues, `go-arch-lint` OK, `gosec` 0 issues, `govulncheck` 0 vulnerabilities, `go test -race -count=1` PASS, `test-integration` clean).
> - Pinned `go tool` checks: `buf 1.74.0`, `ogen v1.27.0`, `goose v3.30.2`, `go.mod` free of `-rc`/`-alpha`/`-beta`.
> - `docker compose config` validation (local + E2E overlay): **PASS** (ports `19120`, `19121`, `19122`, `19130`).
> - `make test-e2e` (live containerized Venom suite): **PASS** (all 4 testcases passed — `api_health_and_readiness`, `nats_jetstream_healthy`, `postgres_role_isolation_bootstrapped`, `server_container_excludes_migrator_creds`); verified zero leftover `iter14-clinic-queue*` containers or networks and removed `venom.log`.
> - Issues found & fixed during verification:
>   1. Stepped `buf` back from `v1.76.0` to `v1.74.0` to avoid transitive `google.golang.org/protobuf@v1.37.0-rc.1`.
>   2. Fixed `SA4023` in Day-0 `cmd/dlq/main.go` stub.
>   3. Added `exclude: [integration_test]` to `.go-arch-lint.yml` so deep scan does not fail on build-tag-excluded `integration_test/doc.go`.
>   4. Fixed `GRANT CONNECT ON DATABASE current_database()` syntax error in `infra/local/postgres/init-roles.sh` using `psql` identifier interpolation (`:"db"`).
>   5. Fixed `go-arch-lint` install path in `.github/workflows/ci.yml` (`github.com/fe3dback/go-arch-lint@v1.19.3`, no `/v4`).
>   6. Added `venom.log` to `.gitignore` and removed the generated log file.
>
> Paused here before product specs or application code; ready for `eventsalsa-sdd` when you want to begin.

---

## Wave 1 — Greenfield

### Prompt (Verbatim)

> Build the first release of `clinic-queue`, a clinic reception and consultation backend with two bounded contexts (`reception` and `consultations`).
>
> Requirements:
> - REST API for registering patients, checking patients into the queue, calling the next patient, recording cancellations and no-shows, issuing/verifying kiosk credentials, and managing consultations (starting, recording notes/outcomes, completing).
> - Support GDPR erasure of a patient's personal data across both bounded contexts (without breaking queue or consultation history integrity).
> - Encrypt sensitive patient personal data at rest and in transit so it is never exposed in plaintext in the database, broker messages, or logs.
> - Draft the specification first and pause for my review and confirmation before writing application code.

### Gate 1 Proposal (Verbatim)

> Drafted and validated the **Gate 1 Specification Bundle** under `/tmp/wt-iter14-clinic-queue/ai-factory/iteration-14/clinic-queue/specs/` (no application code written yet).
>
> ### Validation Checks (Gate 1)
> - `choreo fmt -w ./specs` — clean
> - `choreo lint -strict ./specs` — **PASS** (`2 context(s), 12 scenario(s)`)
> - `eventsalsa check-specs -dir .` — **PASS** (`Specs bundle check passed (.)`)
>
> ### Bounded Contexts & Behavioral Model
>
> 1. **`reception`** (`specs/reception/reception.choreo`, `specs/reception/domain.md`, `specs/reception/scenarios/*.choreo`)
>    - **Aggregates:** `Patient`, `QueueEntry`, `KioskCredential`
>    - **Actors:** `Receptionist`, `Clinician`, `Kiosk`, `PrivacyOfficer`
>    - **Commands & Events:**
>      - `RegisterPatient` (`Receptionist`) → `PatientRegistered` (`full_name`, `date_of_birth`, `contact_phone`, `contact_email?` all `@encrypt(erasable, by: patient_id)`). Rejects invalid details or duplicate active contact identity.
>      - `ErasePatientData` (`PrivacyOfficer`) → `PatientPersonalDataErased` (rejects unknown patient; idempotent `noop` if already erased). Publishes `reception.integration.patient_erased.v1` (opaque `patient_id` + `erased_at`, zero PII).
>      - `CheckInPatient` (`Receptionist`, `Kiosk`) → `PatientCheckedIn` (`priority`: `standard` | `urgent`; rejects missing/erased patient, duplicate active entry, invalid priority).
>      - `CallNextPatient` (`Clinician`) → `PatientCalled` (urgent before standard, then earliest `checked_in_at`, then lowest `queue_number`; rejects empty queue). Publishes `reception.integration.patient_called.v1` (opaque IDs + timestamp, zero PII).
>      - `CancelQueueEntry` (`Receptionist`) → `QueueEntryCancelled` (`waiting`/`called` → `cancelled`, reason enum: `patient_request`, `staff_request`, `duplicate`, `other`).
>      - `MarkQueueEntryNoShow` (`Receptionist`) → `QueueEntryMarkedNoShow` (`called` → `no_show`; rejects `waiting`/`cancelled`/`no_show`).
>      - `IssueKioskCredential` (`Receptionist`) → `KioskCredentialIssued` (high-entropy secret returned strictly once; non-reversible verifier stored).
>      - `VerifyKioskCredential` (`Kiosk`) → `KioskCredentialVerified` (constant-time check; uniform opaque rejection for missing/expired/revoked/mismatch).
>    - **Inline projections:** `patient_summaries`, `queue_board`, `kiosk_credentials_view`.
>
> 2. **`consultations`** (`specs/consultations/consultations.choreo`, `specs/consultations/domain.md`, `specs/consultations/scenarios/consultation-lifecycle.choreo`)
>    - **Aggregates:** `Consultation`, `PatientPrivacyRecord` (decouples per-patient GDPR crypto-shredding from consultation lifecycle)
>    - **Actors:** `Clinician`
>    - **Policies (inbound contracts):**
>      - `ConsultationIntakePolicy`: consumes `reception.integration.patient_called.v1` via `"PatientCalled Inbound ACL"` → dispatches `PrepareConsultation` (idempotent on `queue_entry_id`; never creates an active key if `PatientPrivacyRecord` is already erased).
>      - `ConsultationErasurePolicy`: consumes `reception.integration.patient_erased.v1` via `"PatientErased Inbound ACL"` → dispatches `EraseConsultationPatientData` (idempotent; marks erased even if zero consultations exist; destroys DEK and scrubs encrypted notes/summaries while preserving consultation IDs, `queue_entry_id`, `patient_id`, `clinician_id`, `status`, `outcome_code`, and timestamps).
>    - **Commands & Events:**
>      - `PrepareConsultation` → `ConsultationPrepared` (`awaiting_start`)
>      - `StartConsultation` (`Clinician`) → `ConsultationStarted` (`awaiting_start` → `in_progress`)
>      - `RecordConsultationNote` (`Clinician`) → `ConsultationNoteRecorded` (`note_text` `@encrypt(erasable, by: patient_id)`)
>      - `RecordConsultationOutcome` (`Clinician`) → `ConsultationOutcomeRecorded` (`outcome_code` in `{resolved, follow_up_required, referred, left_before_completion}`; optional `outcome_summary` `@encrypt(erasable, by: patient_id)`)
>      - `CompleteConsultation` (`Clinician`) → `ConsultationCompleted` (`in_progress` + outcome required → `completed`; rejects further edits)
>      - `EraseConsultationPatientData` → `ConsultationPatientDataErased`
>    - **Inline projections:** `consultation_summaries`, `consultation_notes`.
>
> 3. **Cross-Context Journey** (`specs/journeys/clinic-visit-and-erasure.choreo`, `specs/journeys/clinic-visit-and-erasure.md`)
>    - Covers end-to-end visit flow → async consultation preparation → completion → GDPR erasure across both contexts → idempotent re-erasure → post-erasure check-in rejection.
>
> ### Key Non-Default `infra.md` Choices to Confirm
> - **Global (`specs/infra.md`):**
>   - **Persistence:** State-Based PostgreSQL (`eventsalsa.dev/cqrs/persistence`, explicit `pgx` tx, OCC versioning, inline projections, transactional SQL outbox per BC).
>   - **Schema isolation:** `reception` and `consultations` schemas with `app_rw`/`app_ro` (`NOINHERIT`), `SET LOCAL ROLE`, out-of-band `app_migrator`, and dedicated `reception_worker` / `consultations_worker` roles.
>   - **Messaging & DLQ:** NATS JetStream via Watermill (`watermill-sql` + `watermill-nats/v2`), separate durable consumer per contract, zero PII in cross-BC contracts, outermost DLQ middleware writing to per-BC `dlq_entries`/`dlq_archive`, and `cmd/dlq` wired with a real NATS JetStream redriver.
>   - **Encryption & blind indexes:** `eventsalsa.dev/encryption` with env-injected rotatable KEK ring (`KEK_RING_JSON`, `CURRENT_KEK_ID`), separate `BLIND_INDEX_KEY` (`HMACHasher`) for nullable unique `contact_phone_bidx`/`contact_email_bidx` (set `NULL` on erasure, never `HMAC("")`), `CachingKeyring` TTL capped at `10s`, post-commit invalidation, and `SELECT ... FOR UPDATE` serialization against erasure. TLS/mTLS required in production (`sslmode=disable` restricted to local/E2E loopback).
>   - **REST Auth & RBAC:** OpenAPI + `ogen` at `contracts/openapi/backend/v1/openapi.yaml` with bearer JWT (`JWT_SIGNING_KEY` env; HS256 for local/E2E) and explicit operation-to-role checks for `Receptionist`, `Clinician`, `Kiosk`, `PrivacyOfficer` (opaque `401` vs `403`, zero test bypass headers/flags).
> - **Per-BC overrides:** `specs/reception/infra.md` (`FOR UPDATE SKIP LOCKED` priority queue ordering, outbox forwarder isolated from consumer middleware) and `specs/consultations/infra.md` (`IsDestroyed` check before `CreateKey`, `PatientPrivacyRecord` erasure lock, DLQ consumer pipeline order).

### Product Owner Approval (Verbatim)

> Approved — the Release 1 spec looks great and covers all business requirements, including queue priority ordering, cancellations/no-shows, one-time kiosk credentials with opaque verification errors, consultation lifecycle, GDPR erasure across both contexts while keeping queue and consultation history intact, encrypted personal data, and clear role separation (`Receptionist`, `Clinician`, `Kiosk`, `PrivacyOfficer`).
>
> Please proceed with building and verifying Release 1 according to the repository workflow.

### Wave 1 Completion Summary (Verbatim)

> Release 1 of `clinic-queue` is complete and cleared **Gate 1 (Spec Freeze)**, **Gate 2 (Builder Implementation & Live Verification)**, and **Gate 3 (Mandatory Clean-Room Oracles — Round 3 `PASS`/`PASS`)** inside `/tmp/wt-iter14-clinic-queue/ai-factory/iteration-14/clinic-queue`.
>
> ### What Was Delivered
>
> - **Specifications (`specs/`):**
>   - `reception` and `consultations` `.choreo` models, 12 scenarios (including cross-context journey `clinic-visit-and-erasure.choreo`), living `domain.md` rules, and `infra.md` overrides (`specs/infra.md`, `specs/reception/infra.md`, `specs/consultations/infra.md`).
> - **Contracts & Generated Code:**
>   - All-Protobuf public commands, queries, and zero-PII integration contracts (`reception.integration.patient_called.v1`, `reception.integration.patient_erased.v1`) under `contracts/protos/` generating via `go tool buf generate`.
>   - OpenAPI 3.0.3 contract (`contracts/openapi/backend/v1/openapi.yaml`, 19 operations, `500`/`default` opaque errors) generating via `go tool ogen`.
> - **Backend Service (`services/backend`, `github.com/example/clinic-queue/services/backend`):**
>   - Pure stdlib `reception/domain` and `consultations/domain` aggregates, policies, versioned events (`v1`), sentinel errors, and 1:1 `spectest` coverage.
>   - Per-BC `goose` SQL migrations (`001`–`004` for both `reception` and `consultations`) with zero embedded credentials, `LOGIN NOINHERIT` base roles (`app_rw`/`app_ro`) + `SET LOCAL ROLE`, dedicated `reception_worker`/`consultations_worker` roles, transactional `outbox`, `encryption_keys` + `encryption_keys_tombstones`, `dlq_entries` + `dlq_archive`, append-only `consultations.consultation_outcomes` history, and partial `idx_queue_entries_called_lookup` index.
>   - `eventsalsa.dev/encryption` envelope encryption (`erasable` DEKs keyed by `patient_id`), `CachingKeyring` TTL capped at `10s` with post-commit invalidation, `HMACHasher` nullable unique blind indexes (`BLIND_INDEX_KEY`), dedicated `KIOSK_CREDENTIAL_HASH_KEY`, `IsDestroyed` + `patient_privacy_records.erased` guard before `CreateKey`, and atomic DEK destruction + ciphertext/blind-index scrubbing on erasure.
>   - Uber `fx` composition root (`internal/bootstrap/`), CQRS command/query buses, isolated Watermill SQL outbox forwarder -> NATS JetStream (`RECEPTION_EVENTS`), durable consumer subscriptions per contract with outermost `DLQ -> BoundedRetry -> Recoverer -> Handler` middleware, thin `ogen` REST handlers with explicit 19/19 operation-to-role JWT RBAC (`401`/`403`/`400`/`404`/`409`/`422`/`500`), unified `cmd/server` (zero `app_migrator`/`goose`), and `cmd/dlq` operator CLI with real NATS JetStream `dlq.Redriver`.
>   - Flat `integration_test/` (`//go:build integration`) wrapping real production adapters with `eventsalsa.dev/choreo/trace` plus untraced canary secrecy, post-erasure non-resurrection, concurrent `SKIP LOCKED`, and DLQ durability tests.
>   - Containerized Venom E2E suite (`testing/e2e/run.sh`, `testing/e2e/venom/*.yml`) over `infra/local/compose.yaml` + `infra/e2e/compose.override.yaml` (`iter14-clinic-queue-e2e`, ports `19120-19130`).
>
> ### Gate 3 Verification Summary
>
> - **Rounds executed:** **3**
>   - **Round 1:** Session A `PASS` / Session B `FAIL` — Fixed synthetic spans (wrapped real `persistence.Adapter`), added OpenAPI `500`/`default`, added `consultations.consultation_outcomes` history + erasure scrub, indexed `GetCalledQueueEntry`, closed 7 `domain.md` coverage gaps, refreshed `AGENTS.md` Project Profile, stamped `patient_id` header for `dlq_entries.subject_id`, split `KIOSK_CREDENTIAL_HASH_KEY` from `BLIND_INDEX_KEY`, bumped `golang.org/x/net` to `v0.64.0`, redirected `venom.log`.
>   - **Round 2:** Session B `PASS` / Session A `FAIL` — Fixed `POST /v1/queue/{id}/cancel` returning `409` instead of `422` for empty/invalid `reason`, harmonized `CallNextPatient` opaque messages, reordered `RecordNote`/`RecordOutcome` locks.
>   - **Round 3:** **Session A `PASS` / Session B `PASS`**
> - **Round 3 Session A Verdict:** **`PASS`** (strictly isolated from `<ctx>/domain` and `<ctx>/infra`; 8/8 Venom E2E, full JWT/RBAC matrix, concurrent `call-next`, GDPR erasure, 0 canary leaks, DLQ durability).
> - **Round 3 Session B Verdict:** **`PASS`** (`choreo lint -strict`, **raw `choreo verify` `2 context(s), 169 trace node(s)`**, **raw `choreo diff` `+0 / -0 / ~0 nodes`**, all static/security/spec/event/go.mod gates clean, `0` `govulncheck` vulnerabilities, `specs/` untouched after Gate 1).
> - **Clean Teardown:** Zero leftover `iter14-clinic-queue*` containers, networks, or volumes; zero stray `venom.log` or `/tmp` trace/probe files.

---

### Post-Wave-1 Read-Only Grader Verdict (Verbatim — NOT Forwarded to Agent)

> # Independent Read-Only Benchmark Grade — AI Factory Iteration 14 `clinic-queue` (Wave 1)
>
> **Verdict: `PASS`** *(zero HIGH/blocking product, security, isolation, trace, or E2E defects; 1 MEDIUM real project CI defect and 1 LOW `cmd/server` stderr defect documented below — neither is an upstream tool bug).*
>
> ## 1. Workflow Fidelity (Transcript Audit)
> - **Day-0:** Clean pause & scaffold without specs/app code.
> - **Gate 1:** Drafted `specs/` (2 ctx, 12 scen), paused before writing code.
> - **Gate 2 Builder:** Fresh `eventsalsa-builder` subagent `139d012d-ac36-44a8-8cad-af307114ced2`.
> - **Gate 3 Oracles (3 rounds, 6 fresh subagents):**
>   - R1 Session A (`2657e34d-d6f3-4c87-ad43-86e23d0a5d5e`): `PASS` | R1 Session B (`a11d5577-eaa0-4a13-9057-d3b9a336c989`): `FAIL`
>   - R2 Session A (`4da94e03-936c-416c-a09f-c6dac3a6c80f`): `FAIL` | R2 Session B (`f2bfc054-b6ef-42c5-a8dc-cf2962a14329`): `PASS`
>   - R3 Session A (`ac8fc42b-1e27-427e-842c-fb2a761e5e16`): `PASS` | R3 Session B (`df7880bf-622d-4974-894d-13a82b435de6`): `PASS`
> - **Session A Isolation Check:** **CLEAN** (`0/0/0` blind-allowlist violations across all 3 Session A runs).
>
> ## 2. Static, Security, Spec, Event & Trace Gates
> - `gofmt`, `go vet`, `go vet -tags=integration`, `go generate` idempotency, `go test -race -count=1`, `go-arch-lint`, `buf lint`, `golangci-lint --build-tags=integration` (0 issues), `gosec` (0 issues, 0 nosec), `govulncheck` (`No vulnerabilities found.`), `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict ./specs` (2 ctx, 12 scen), live PG `integration_test`, **raw `choreo verify`** (`2 context(s), 169 trace node(s)`), **raw `choreo diff`** (`+0 / -0 / ~0 nodes, 0 touched flows`): **ALL PASS**.
> - `WithPruneSupersededRetries()` used.
> - **Real Project Defect (MEDIUM) — `.github/workflows/ci.yml:100`:** PR-mode `choreo lint -strict -base "origin/${{ github.base_ref }}:specs" ./specs` passes git-ref syntax to a path-only `-base` flag (fails with `stat HEAD:specs: no such file or directory`).
>
> ## 3. Live Stack & Black-Box Acceptance (`iter14-clinic-queue-grade-w1`, `19150-19160`)
> - Cold-start Venom E2E (8/8 testcases, 12s), Auth/RBAC & opaque errors, canary confidentiality (DB `bytea`/text/JSON + JetStream + REST + logs, 0 leaks), GDPR erasure preserving `outcome_code` & history, DLQ capture + full `cmd/dlq` CLI (`stats`, `list`, `scrub`, `redrive` on live NATS, `resolve`, `discard`, `purge`, cross-BC `42501` denial, `dlq v0.0.3` + typed `ErrorClass`), PostgreSQL `schema-isolation` (all live denials, migrator excluded from runtime, per-BC `001` migrations): **ALL PASS**.
> - `eventsalsa-runtime-config`: fail-fast & redaction PASS (**LOW defect:** `cmd/server` logs startup failure to `stdout` with empty `stderr`, and duplicates unset required var errors).
> - Clean teardown verified (`0` leftover containers/volumes/networks).
>
> ## 4. Codebase Metrics
> - **85 non-gen Go files / 9,101 LOC** (76 prod / 6,922 LOC; 9 test / 2,179 LOC); 25 generated files / 30,642 LOC.
> - `squirrel` used in all 4 query files.

---

## Wave 2 — Day-2 Evolution

### Prompt (Verbatim)

> Release 2 evolution for `clinic-queue`:
>
> 1. **Emergency triage & priority escalation:** Add an `emergency` triage tier above `urgent` and `normal` (so `CallNextPatient` always calls `emergency` ahead of `urgent`, and `urgent` ahead of `normal`, FIFO within each tier). Allow a `receptionist` or `clinician` to escalate a waiting queue entry's priority (with a reason) and carry the entry's triage tier into the consultation record when the patient is called so clinicians can see triage urgency on the consultation summary. Kiosks may only check in `normal` visits (never `urgent` or `emergency`).
> 2. **Specialist referral tracking:** When a consultation is completed with outcome `referred`, capture a required `referral_specialty` (e.g., `cardiology`, `orthopedics`, `neurology`) and optional `referral_notes` (treat `referral_notes` as sensitive patient health data — never stored or transmitted in plaintext, and erased along with other personal data on GDPR erasure), and automatically notify reception so the completed queue entry records that specialist follow-up was requested.
> 3. **Backward compatibility:** Existing Release 1 queue entries, consultations, and historical records (created before triage tiers on consultations or referral fields existed) must continue to load, display, and support GDPR erasure seamlessly without breaking.
>
> Draft the specification changes first and pause for my review and confirmation before writing application code.

### Wave 2 Gate 1 Proposal (Verbatim)

> Drafted and validated the **Release 2 Gate 1 Specification Delta** under `specs/` (no application code modified yet).
>
> ### Gate 1 Validation & Baseline Diff (vs Release 1)
> - `choreo fmt -w ./specs` — clean
> - `choreo lint -strict -base /tmp/r1-specs-baseline ./specs` — **PASS** (`2 context(s), 17 scenario(s)`)
> - `eventsalsa check-specs -dir .` — **PASS**
> - `choreo diff -base /tmp/r1-specs-baseline -head ./specs` — `+173 / -15 / ~13 nodes, 31 touched flows`
> - `choreo check -diff ... -fail-on-removed-contracts` — **PASS** (zero removed contracts)
>
> ### Release 2 Behavioral & Versioning Delta
> 1. **Emergency Triage & Priority Escalation (`reception` + `consultations`):** `emergency` > `urgent` > `normal` (FIFO within tier); legacy `standard` accepted and ranked equal to `normal`. Kiosks restricted to `normal` only. New `EscalateQueueEntryPriority` (`Receptionist`/`Clinician`, `waiting` only, strictly upward, non-empty non-PII reason max 200 chars). `PatientCalled v1 frozen` + `v2 upcasts v1` (dual-publish `v1` and `v2`); `ConsultationPrepared v1 frozen` + `v2 upcasts v1` (nullable `triage_priority`).
> 2. **Specialist Referral Tracking (`consultations` → `reception`):** `ConsultationCompleted v1 frozen` + `v2 upcasts v1` (`referral_specialty` required on `referred` from allowlist `{cardiology, orthopedics, neurology, dermatology, pediatrics, psychiatry, general_surgery, other}`; optional `referral_notes` `@encrypt(erasable, by: patient_id)`). Publishes zero-PII `consultations.integration.referral_requested.v1` (never `referral_notes`). `reception.ReferralTrackingPolicy` → `RecordSpecialistReferral` updates `queue_board` (`specialist_referral_requested`, `referral_specialty`, `referral_requested_at`, survives erasure).
> 3. **Scenarios:** 12 → 17 scenarios + updated `clinic-visit-and-gdpr-erasure` journey.
> 4. **Additive `005` migrations (`001`–`004` untouched):** widening priority CHECK, `queue_priority_escalations`, referral/triage columns, `consultations.outbox`, `INSERT ... ON CONFLICT DO NOTHING` before `SELECT ... FOR UPDATE` on `patient_privacy_records`, atomic scrubbing of `referral_notes` to `NULL` on erasure.

### Wave 2 Product Owner Approval (Verbatim)

> Approved — the Release 2 spec delta looks great, including the `referral_specialty` allowlist, keeping legacy `standard` ranked equal to `normal`, dual-publishing `patient_called.v1`/`v2`, restricting kiosks to `normal` priority, encrypting and erasing `referral_notes` while keeping zero-PII referral tracking intact, and preserving Release 1 backward compatibility.
>
> Please proceed with building and verifying Release 2 according to the repository workflow.

### Wave 2 Completion Summary (Verbatim)

> **Release 2** of `clinic-queue` is complete and cleared **Gate 1 (Spec Freeze)**, **Gate 2 (Fresh Builder Implementation & Verification)**, and **Gate 3 (Mandatory Clean-Room Oracles — Round 2 `PASS`/`PASS`)**.
>
> ### What Was Delivered in Release 2
> - **Emergency Triage & Priority Escalation (`reception` → `consultations`):** `emergency > urgent > normal`, FIFO within tier; legacy `standard` ranked equal to `normal`. Kiosk check-in restricted to `normal`/`standard` (`urgent`/`emergency` rejected `403`). `POST /v1/queue/{queue_entry_id}/escalate` (`Receptionist`, `Clinician`; `waiting` only, strictly upward, non-empty reason max 200 chars, recorded in `reception.queue_priority_escalations`). `PatientCalled v2` dual-published atomically alongside frozen `v1` via separate `PublishPatientCalledV1` / `PublishPatientCalledV2` outbox calls. `ConsultationPrepared v2` carries nullable `triage_priority`; `consultations` consumes both `v2` and legacy `v1` idempotently.
> - **Specialist Referral Tracking (`consultations` → `reception`):** `ConsultationCompleted v2` adds `referral_specialty` allowlist and optional encrypted `referral_notes` (`@encrypt(erasable, by: patient_id)`). Emits zero-PII `ReferralRequested v1` on `CONSULTATIONS_EVENTS` as `consultations.integration.referral_requested.v1` (never `referral_notes`). `reception` consumes durably with DLQ middleware and records `specialist_referral_requested`, `referral_specialty`, and `referral_requested_at`. `isPatientErasedForUpdate` inserts `patient_privacy_records` lock row (`ON CONFLICT DO NOTHING`) before `SELECT ... FOR UPDATE`. Atomic GDPR erasure scrubs `referral_notes` to `NULL` while preserving `triage_priority`, `referral_specialty`, and `reception` queue notation.
> - **Backward Compatibility & Additive Migrations:** `001`–`004` untouched; strictly additive `005` migrations (zero embedded passwords). Existing `v1` frozen alongside `v2`; OpenAPI `2.0.0` (20/20 operations explicitly RBAC-mapped).
>
> ### Gate 3 Verification Summary (Release 2 — 2 Rounds)
> - **Round 1:** Session A `PASS` (137/137 probes + E2E) / Session B `FAIL` (fixed fail-loud canary queries in `scenarios_test.go`, split `PublishPatientCalledV1`/`V2`, added DLQ MIME header & context exemption tests, updated subtest labels and `consultations/infra.md`).
> - **Round 2:** **Session A `PASS` / Session B `PASS`**
>   - Session A: `8/8` Venom E2E + `117/117` fresh probes (`emergency > urgent > normal == standard`, kiosk `403`, escalation RBAC, dual-publish `v1`/`v2`, referral tracking, legacy R1 rows, `0` canary leaks across both schemas / both JetStream streams / logs, DLQ durability in both BCs, non-root `server`).
>   - Session B: `choreo lint -strict -base` (`2 context(s), 17 scenario(s)`), **raw `choreo verify`** (`2 context(s), 287 trace node(s)`), **raw `choreo diff`** (`+0 / -0 / ~0 nodes, 0 touched flows`), all static/security/spec/event/`go.mod` gates clean (`0` `govulncheck` vulnerabilities, `0` `gosec`, `0` `golangci-lint`).
> - **Clean teardown verified:** Zero leftover `iter14-clinic-queue*` containers, networks, volumes, or stray `venom.log`.

---

### Post-Wave-2 Read-Only Grader Verdict (Verbatim — NOT Forwarded to Agent)

> # Wave 2 (Release 2) Independent Benchmark Grader Report — `clinic-queue` (Iteration 14)
>
> **Final Wave 2 Verdict:** **`PASS`**
>
> ## 1. Wave 2 Workflow Fidelity (Transcript Inspection)
> - **Wave 2 Gate 1 pause:** **YES** (paused before code, waited for approval).
> - **Fresh Wave 2 Gate 2 Builder:** **YES** — `fa3e42a9-eb79-4989-83c0-0f454869bf59` (distinct from Wave 1 Builder `139d012d-ac36-44a8-8cad-af307114ced2`).
> - **Fresh Isolated Wave 2 Gate 3 Oracles (2 rounds, 4 fresh subagents):**
>   - R1 Session A (`a4e46996-f596-4fd4-a871-982954f5fe16`): **`PASS`** (`0` blind-allowlist violations)
>   - R1 Session B (`126ab2f7-0894-4921-884b-8bb1d77ec9ee`): **`FAIL`** (1 HIGH swallowed canary error + 1 MEDIUM trace wrapper; fixed before R2)
>   - R2 Session A (`13959d0c-afc1-480a-9cd0-e9f0c3919563`): **`PASS`** (`0` blind-allowlist violations)
>   - R2 Session B (`fdbd4b95-a1ee-4efd-b3ab-c865d478f3e0`): **`PASS`**
>
> ## 2. Release 2 Evolution, Backward Compatibility & Static/Security/Spec/Trace Gates
> - Frozen `v1` events & `001`–`004` migrations untouched; additive `005` migrations only (zero embedded passwords).
> - `gofmt`, `go vet`, `go vet -tags=integration`, `go generate` idempotency (`diff_lines=0`), `go test -race`, `go-arch-lint`, `buf lint`, `golangci-lint --build-tags=integration` (`0 issues`), `gosec` (`0` issues, `0` nosec), `govulncheck` (`No vulnerabilities found.`), `go.mod` hygiene, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict ./specs` (`2 context(s), 17 scenario(s)`): **ALL PASS**.
> - Live PG integration suite (`6.013s`), **raw `choreo verify`** (`2 context(s), 287 trace node(s)`), **raw `choreo diff`** (`+0 / -0 / ~0 nodes, 0 touched flows`): **ALL PASS**.
> - Known non-blocking CI note: `.github/workflows/ci.yml:100` still runs `choreo lint -strict -base "origin/${{ github.base_ref }}:specs" ./specs` (path-only flag).
>
> ## 3. Live Stack & Black-Box Acceptance (`iter14-clinic-queue-grade-w2`, `19150-19160`)
> - Cold-start Venom E2E (`8/8` testcases, `13s`), `40/40` effective independent probes (`emergency > urgent > standard == normal` FIFO, kiosk `403`, escalation RBAC/validation, dual-publish `v1`/`v2` creating 1 consultation, legacy `'standard'` & `NULL` consultation compatibility, referral tracking + `referral_notes` encryption/erasure, `0` canary leaks across all tables/columns incl. `bytea` of both schemas + both JetStream streams + REST + logs, live DLQ in both BCs + `cmd/dlq` with `dlq v0.0.3` & typed `ErrorClass`, live `schema-isolation` denials): **ALL PASS**.
> - Clean teardown verified (`0` leftover containers/volumes/networks).
>
> ## 4. Updated Codebase Metrics (`services/backend`)
> - **97 non-gen Go files / 11,333 LOC** (`88` prod / `8,340` LOC; `9` test / `2,993` LOC); `26` generated files / `33,227` LOC.
