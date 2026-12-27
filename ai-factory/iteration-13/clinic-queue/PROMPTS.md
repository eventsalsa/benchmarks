# Prompts & Handoffs — `clinic-queue` (Iteration 13)

- **UTC Started:** `2026-12-27T15:49:34Z`
- **CLI Versions:** `eventsalsa version 0.0.30`, `choreo version 0.0.26`, `venom v1.3.0`
- **Init Command:** `eventsalsa init -addons all`
- **Module Source Policy:** Released registry Go modules only (`dlq v0.0.2`, etc.; no local `replace` directives, no `go.work`).
- **Wave Gating:** Wave 2 runs only if Wave 1 passes independent read-only post-run grading. Post-run grader findings are never sent back to the project agent.

## Host Environment Constraints (Separate from Product Prompts)

- Port `5432` is already occupied on this host.
- Compose project name: `iter13-clinic-queue`
- Host-exposed port range: `19100-19149`
- Independent read-only post-run grader Compose/ports (not shared with project agent): `iter13-clinic-queue-grade-w{1,2}`, `19150-19199`.

---

## Day-0 — Repository Configuration

### Prompt (Verbatim)

> Set up the repository configuration for a Go backend (`clinic-queue`) backed by PostgreSQL with a real message broker for local development and containerized E2E API verification. We want E2E testing to be a required verification gate for this project alongside the standard test gates. Port 5432 is already in use on this host, so keep local Compose project names isolated (`iter13-clinic-queue`) and host-exposed ports within `19100-19149`. Follow the repository's configuration workflow, pause with your questions before scaffolding, and do not start product specs or application code yet.

### Agent Questions (Verbatim)

> ## Day-0 Inspection (`eventsalsa-configure`)
>
> - **Classification:** Day-0 (greenfield). Only `AGENTS.md` (managed kit section, no unmanaged **Project Profile** yet) and `.agents/skills/` exist under `/tmp/wt-iter13-clinic-queue/ai-factory/iteration-13/clinic-queue`. No `go.mod`, `.go-arch-lint.yml`, `Makefile`, `.github/workflows/`, `contracts/`, `services/`, `infra/`, `testing/`, `cmd/`, `migrations/`, or `specs/` exist yet.
> - **Active add-ons (`AGENTS.md`):** `dlq`, `fx`, `github-ci`, `monorepo`, `openapi-ogen`, `pr-workflows`, `proto-buf`, `schema-isolation`, `storming`, `testing-e2e`, `ux`.
> - **Environment:** Go `go1.27.5` (`linux/amd64`); locally installed CLIs include `eventsalsa`, `choreo`, `go-arch-lint`, `golangci-lint`, `buf`, `protoc-gen-go`, `ogen`, `venom`, `goose`, `migrate`, `gosec`, `govulncheck` (`bru` is not installed).
> - **Known constraints:** Go backend `clinic-queue` with PostgreSQL + real message broker, isolated Compose project (`iter13-clinic-queue`), host-exposed ports in `19100–19149` (avoiding `5432`), and E2E verification as a required gate alongside standard gates.
>
> No files have been created or modified, and no specs or application code have been started. Please confirm the following unresolved choices before I scaffold:
>
> 1. **Repository layout & Go module path**
>    - Confirm **`monorepo` layout** (`specs/`, `contracts/`, `services/backend/`, `clients/`, `infra/`, `testing/`) vs. single-service root layout.
>    - What **Go module path** should `clinic-queue` use (e.g., `github.com/<org>/clinic-queue/services/backend` or `clinic-queue`)?
>
> 2. **Migrations, runner & schema isolation (`schema-isolation`)**
>    - Confirm **per-BC migrations** (`internal/component/<bc>/infra/migrations/`) vs. global `migrations/`.
>    - Which **migration runner**: `goose`, `golang-migrate`, or custom/embedded `pgx` runner?
>    - Confirm **PostgreSQL image/version** (e.g., `postgres:17-alpine`) and whether to include local env-injected role bootstrap scripts (`app_migrator`, `app_rw`, `app_ro`, `<bc>_worker` — no credentials in versioned migrations).
>
> 3. **Message broker, Compose setup & port map (`19100–19149`)**
>    - Which **message broker** should we use for local dev and E2E (e.g., **NATS JetStream**, **RabbitMQ**, or **Redpanda/Kafka**)?
>    - Should E2E layer **`infra/e2e/compose.override.yaml`** over `infra/local/compose.yaml` (recommended to prevent drift) or use a standalone `infra/e2e/compose.yaml`?
>    - Confirm host port allocation within `19100–19149` (e.g., local: API `19100`, Postgres `19101`, Broker `19102` / monitor `19103`; E2E ephemeral stack: API `19110`, Postgres `19111`, Broker `19112` / monitor `19113`, or different ports/broker needs). Also confirm if E2E should use its own Compose project name (e.g., `iter13-clinic-queue-e2e`) or `iter13-clinic-queue`.
>
> 4. **E2E runner & verification gate (`testing-e2e`)**
>    - Runner choice: **Venom** (`ovh/venom`, installed locally), **Bruno OpenCollection** (`opencollection.yml` + `bru run`, requires install), or **both**?
>    - Confirm the gate command to register in `AGENTS.md` **Project Profile** (e.g., `make test-e2e` / `make e2e`).
>
> 5. **Optional DLQ operator CLI (`dlq`)**
>    - Do you want the optional dedicated **`cmd/dlq`** operator management CLI (`stats`, `list`, `redrive`, `resolve`, `discard`, `scrub`, `purge`) scaffolded, or omit it?
>
> 6. **Entrypoints, logging, observability & MCP**
>    - `cmd/` topology: unified server vs. separate `cmd/api` + `cmd/worker` (plus optional `cmd/migrate` / `cmd/dlq`).
>    - Edge transport: confirm REST via `openapi-ogen` only (or additional gRPC/webhooks).
>    - Structured logging: stdlib `log/slog` (JSON) or another library?
>    - **OpenTelemetry** opt-in: enable now or defer?
>    - **MCP server** exposure: needed or no?
>
> 7. **`go.mod` `tool` pins**
>    - Confirm pinning stable releases via `go.mod` `tool` directives for active generators/CLIs (`buf`, `protoc-gen-go`, `ogen`, plus migration CLI if applicable), and whether any verification CLIs (`go-arch-lint`, `gosec`, `govulncheck`, `eventsalsa`, `choreo`) should also be pinned as `go.mod` tools vs. installed binaries.
>
> 8. **Automation (`Makefile` & `github-ci`)**
>    - Confirm scaffolding a **`Makefile`** (format, vet, lint, arch, test, integration, e2e, generate, check-specs, check-events, up/down, migrate) and **`.github/workflows/ci.yml`** (least-privilege `contents: read`, SHA-pinned actions, core + contract/spec/event/choreo/security gates).
>    - Should the **E2E stack run as a CI job** as well, and should we defer container/release publish workflows (or specify registry/image naming/auth/signing/triggers)?

### Owner Confirmation (Verbatim)

> Confirmed — please proceed with scaffolding using these choices:
>
> 1. **Layout & module path:** Yes, backend-only monorepo layout (`clients/` deferred, `specs/` omitted until product specs begin). Module path: `github.com/example/clinic-queue/services/backend`.
> 2. **Migrations & schema isolation:** Yes, per-BC migrations (`internal/component/<bc>/infra/migrations/`) using `goose`, `postgres:17-alpine`, and yes include the local env-injected role bootstrap scripts with zero embedded credentials in versioned migrations.
> 3. **Broker, Compose & ports:** NATS JetStream; yes layer `infra/e2e/compose.override.yaml` over `infra/local/compose.yaml`; your proposed port layout inside `19100–19149` works great (`iter13-clinic-queue` for local dev and `iter13-clinic-queue-e2e` for E2E).
> 4. **E2E runner & gate:** Venom only (no Bruno OpenCollection). Yes, register `make test-e2e` alongside live PostgreSQL integration tests and the standard checks as required verification gates in `AGENTS.md`.
> 5. **Optional DLQ CLI:** Yes, scaffold the optional `cmd/dlq` operator management CLI.
> 6. **Entrypoints, logging, observability & MCP:** Unified `cmd/server` (plus `cmd/dlq`), REST only (no gRPC), stdlib `log/slog` JSON, defer OpenTelemetry, no MCP server.
> 7. **`go.mod` `tool` pins:** Pin codegen and migration tools (`buf`, `protoc-gen-go`, `ogen`, `goose`) via `go.mod` `tool` directives; keep verification CLIs (`go-arch-lint`, `golangci-lint`, `gosec`, `govulncheck`, `eventsalsa`, `choreo`) as installed host binaries.
> 8. **Automation & CI:** Yes, scaffold `Makefile` and `.github/workflows/ci.yml` (including an E2E job); defer container/release publishing pipelines.
>
> Do not start product specs or application code yet — pause once the configuration skeleton is complete and verified.

### Day-0 Completion Summary (Verbatim)

> ## Day-0 Configuration Skeleton Complete (`eventsalsa-configure`)
>
> Repository configuration for `clinic-queue` has been scaffolded and verified under `/tmp/wt-iter13-clinic-queue/ai-factory/iteration-13/clinic-queue` per all confirmed choices. No product specs (`specs/` omitted) or application business logic have been started, and I am pausing here for handoff to `eventsalsa-sdd`.
>
> ### Scaffolded Structure
> - **Root:**
>   - `AGENTS.md` — managed `eventsalsa-kit` block preserved verbatim; concise unmanaged **Project Profile** appended (registers `make test-integration` and `make test-e2e` as required verification gates alongside baseline checks)
>   - `Makefile` — `fmt`, `vet`, `lint`, `arch`, `security`, `generate`, `buf-lint`, `check-specs`, `check-events`, `build`, `test`, `test-integration`, `test-e2e`, `up`, `down`, `check`
>   - `.github/workflows/ci.yml` — least-privilege (`contents: read`), all actions pinned to live-resolved peeled 40-char commit SHAs (`actions/checkout` v4.4.0, `actions/setup-go` v6.5.0, `golangci/golangci-lint-action` v8.0.0), includes `backend` + `e2e` jobs; release/publish pipelines deferred
>   - `.gitignore` — ignores `infra/local/.env`, `venom.log`, `*.trace.json`
> - **Contracts (`contracts/`):**
>   - `contracts/protos/buf.yaml`, `contracts/protos/buf.gen.yaml` (module `github.com/example/clinic-queue/services/backend`, `protoc-gen-go` via `go -C ../../services/backend tool`)
>   - `contracts/openapi/.gitkeep`
> - **Backend (`services/backend/`):**
>   - `go.mod` / `go.sum` — `github.com/example/clinic-queue/services/backend`; stable `tool` pins: `github.com/bufbuild/buf/cmd/buf` (`v1.74.0`, stepped back from `v1.76.0`/`v1.75.0` to avoid pre-release `google.golang.org/protobuf` deps), `google.golang.org/protobuf/cmd/protoc-gen-go` (`v1.36.12`), `github.com/ogen-go/ogen/cmd/ogen` (`v1.27.0`), `github.com/pressly/goose/v3/cmd/goose` (`v3.30.2`); zero `-rc`/`-alpha`/`-beta` entries in `go.mod`
>   - `.go-arch-lint.yml` (`version: 3`, components `shared`, `config`, `delivery`, `bootstrap`, `entrypoints`)
>   - `Dockerfile` — multi-stage static build (`golang:1.27-alpine` → `alpine:3.21`) producing `/app/server` and `/app/dlq`
>   - `internal/config/config.go` + `config_test.go` — fail-fast env loaders (`LoadServer`/`LoadDLQ`) with redacted `String()`/`LogValue()`
>   - `internal/delivery/health.go` + `health_test.go` — `/healthz` and `/readyz` JSON handlers
>   - `internal/bootstrap/bootstrap.go` + `bootstrap_test.go` — minimal Uber `fx` module (`config.LoadServer`, JSON `log/slog.Logger`)
>   - `cmd/server/main.go` — unified HTTP server with `fx.Lifecycle` graceful shutdown and explicit HTTP timeouts
>   - `cmd/dlq/main.go` — DLQ operator CLI (`stats`, `list`, `redrive`, `resolve`, `discard`, `scrub`, `purge`) wired to `eventsalsa.dev/dlq/postgres` (`v0.0.2`, stdlib `uuid`), `internal/config.LoadDLQ`, fails loudly on `redrive` until a service `dlq.Redriver` is wired
>   - `internal/shared/.gitkeep`, `internal/component/.gitkeep`, `integration_test/.gitkeep`
> - **Local & E2E Infra (`infra/`, `testing/`):**
>   - `infra/local/compose.yaml` (`iter13-clinic-queue`, `postgres:17-alpine`, `nats:2.11-alpine -js`, ports `19100–19103`), `infra/local/.env.example`
>   - `infra/local/postgres-init/01-roles.sh` — out-of-band `app_migrator`, `app_rw` (`NOINHERIT`), `app_ro` (`NOINHERIT`) provisioning using env-injected `psql` `:'pw'` heredocs (zero credentials in SQL migrations)
>   - `infra/e2e/compose.override.yaml` (`iter13-clinic-queue-e2e`, `ports: !override` `19110–19113`, ephemeral `tmpfs`)
>   - `testing/e2e/run.sh` + `testing/e2e/venom/smoke.yml` — isolated Compose run with `--wait`, cleanup trap (`down -v --remove-orphans`), and Venom readiness + `app_ro` login checks
>
> ### Verification Results
> - `go mod tidy` + pre-release check: **PASS** (`NO PRE-RELEASES FOUND`)
> - `make fmt vet arch build test check-specs`: **PASS** (`go-arch-lint`: `OK - No warnings found`; `bootstrap`, `config`, `delivery` tests pass with `-race -count=1`; `specs/` omitted so `check-specs` skipped cleanly)
> - `golangci-lint run --build-tags=integration ./...`: **PASS** (`0 issues.`)
> - `gosec -exclude-generated ./...`: **PASS** (`Issues : 0`)
> - `govulncheck ./...`: **PASS** (`No vulnerabilities found.`)
> - `buf config ls-modules` (from `contracts/protos/`): **PASS** (`.`)
> - `docker compose config` (local & E2E overlay): **PASS** (project `iter13-clinic-queue-e2e`, published ports `19110`, `19111`, `19112`, `19113`, ephemeral `tmpfs`)
> - `make test-e2e`: **PASS** (Docker image built, `01-roles.sh` executed cleanly, `postgres` + `nats` JetStream + `server` healthy, config secrets redacted in JSON logs, Venom `infrastructure_readiness` `PASS`, `0` leftover `iter13-clinic-queue*` containers, stray `venom.log` removed)
>
> Ready to pause here until you initiate `eventsalsa-sdd` for product specs and implementation.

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

> ## Gate 1 — Spec Freeze Draft Ready for Review (`eventsalsa-sdd`)
>
> I have authored and statically verified the `specs/` bundle for the first release of `clinic-queue`. No application code, contracts, or SQL migrations have been written yet.
>
> ### Spec Files Created
> - `specs/infra.md` — runtime & operational architecture choices
> - `specs/reception/reception.choreo`, `specs/reception/domain.md`, `specs/reception/scenarios/reception.choreo`
> - `specs/consultations/consultations.choreo`, `specs/consultations/domain.md`, `specs/consultations/scenarios/consultations.choreo`
> - `specs/journeys/clinic_flow.choreo`, `specs/journeys/clinic_flow.md`
>
> ### Static Validation Results
> - `choreo fmt -w ./specs`: **PASS**
> - `choreo lint -strict ./specs`: **PASS** (`2 context(s), 15 scenario(s)`, 0 errors, 0 warnings)
> - `eventsalsa check-specs -dir .`: **PASS** (`Specs bundle check passed (.)`)
>
> ### Tactical Model Summary
>
> #### Bounded Context: `reception`
> - **Aggregates:** `Patient` (snapshot every 25), `ClinicQueue` (snapshot every 50), `KioskCredential` (snapshot every 10)
> - **Commands & Actors:**
>   - `Receptionist`: `RegisterPatient`, `CheckInPatient`, `CallNextPatient`, `CancelQueueEntry`, `RecordNoShow`, `IssueKioskCredential`, `RevokeKioskCredential`
>   - `Kiosk`: `VerifyKioskCredential`, `CheckInPatient`, `CancelQueueEntry`
>   - `Clinician`: `CallNextPatient`, `RecordNoShow`
>   - `PrivacyOfficer`: `ErasePatient`
>   - Policy-only: `CompleteQueueEntry` (from `consultations.integration.consultation_completed.v1`)
> - **Published Contracts:**
>   - `reception.integration.patient_registered.v1` — carries `patient_id` + stateless `SealedPayload` (`full_name`, `date_of_birth`; `email` and `phone` omitted)
>   - `reception.integration.patient_erased.v1` — opaque `patient_id`, `erased_at` (zero PII)
>   - `reception.integration.queue_entry_called.v1` — queue/entry/patient IDs, `ticket_number`, `room_code`, `called_at` (zero PII)
>   - `reception.integration.queue_entry_closed.v1` — emitted on `QueueEntryCancelled` and `QueueEntryMarkedNoShow` (zero PII)
> - **Inline Projections:** `patient_directory` (encrypted PII + `email_bidx`, scrubbed to `NULL` on erasure), `queue_board` (zero PII), `kiosk_credentials` (verifier hash/metadata only)
> - **Policies:** `KioskCredentialErasurePolicy` (revokes active credentials on `PatientErased`), `KioskCredentialLockoutPolicy` (revokes after 5 consecutive failed verifications), `ConsultationCompletedInboundPolicy`
>
> #### Bounded Context: `consultations`
> - **Aggregates:** `PatientRecord` (snapshot every 25), `Consultation` (snapshot every 25)
> - **Commands & Actors:**
>   - `Clinician`: `StartConsultation`, `RecordConsultationNotes`, `CompleteConsultation`
>   - Policy-only: `RecordPatientProfile`, `ErasePatientData`, `OpenConsultation`, `AbortConsultation`
> - **Published Contract:** `consultations.integration.consultation_completed.v1` (zero PII)
> - **Inbound Policies (via ACLs):**
>   - `PatientRegisteredInboundPolicy` (opens `SealedPayload` with recomputed AAD, stores `@encrypt(erasable)` profile)
>   - `PatientErasedInboundPolicy` (crypto-shreds patient DEK + tombstone, deletes `PatientRecord` & `Consultation` snapshots, scrubs projections & DLQ)
>   - `QueueEntryCalledInboundPolicy` (deterministically opens `pending` consultation keyed by `entry_id`)
>   - `QueueEntryClosedInboundPolicy` (aborts unstarted `pending` consultation)
> - **Inline Projections:** `patient_profiles` (encrypted `full_name`/`date_of_birth`, scrubbed to `NULL` on erasure), `consultation_summaries` (encrypted `clinical_notes`/`outcome_summary` scrubbed to `NULL` on erasure; opaque IDs, status, `outcome_code`, timestamps retained intact)
>
> #### Cross-Context Journeys (`specs/journeys/clinic_flow.choreo`)
> - `happy-clinic-visit-via-kiosk` — registration → kiosk credential issue/verify/check-in → call → start/notes/complete → queue entry completed
> - `cross-context-gdpr-erasure` — full visit followed by `ErasePatient` revoking kiosk credentials in `reception` and crypto-shredding all personal data & clinical notes in both contexts while keeping queue and consultation history intact
>
> ### Key Non-Default `infra.md` Choices to Confirm
> 1. **Persistence:** Event-Sourced for both BCs (event-store `consumer.Daemon` relays to NATS JetStream; no duplicate SQL outbox).
> 2. **Auth & RBAC:** Ed25519 JWT Bearer tokens (`AUTH_PUBLIC_KEY_PEM`, `AUTH_ISSUER`, `AUTH_AUDIENCE`) with roles `receptionist`, `kiosk`, `clinician`, `privacy_officer` (zero bypasses; E2E mints real JWTs from an ephemeral keypair).
> 3. **Encryption & KMS:** Env-backed rotatable KEK ring (`KEK_RING_JSON`, `KEK_CURRENT_ID`) behind `eventsalsa.dev/encryption/kek`; `5s` `CachingKeyring` TTL / `60s` cross-replica erasure SLA; `[Gzip, encrypt]` snapshot ordering; dedicated `BLIND_INDEX_HMAC_KEY` (`email_bidx` partial `UNIQUE WHERE email_bidx IS NOT NULL`) and `KIOSK_CREDENTIAL_PEPPER` (constant-time HMAC-SHA256 verifier).
> 4. **In-transit sealing:** Stateless Protobuf `SealedPayload` (`algorithm`, `kek_id`, `wrapped_dek`, `ciphertext`) on `patient_registered.v1` with recomputed AAD bound to canonical logical identity (outer header `MetaEncryption: none`).
> 5. **DLQ:** Unpartitioned `dlq_entries` / `dlq_archive` per BC schema for Release 1, `ScrubBySubject(patient_id)` invoked on GDPR erasure in both BCs, and `cmd/dlq` wired to a real NATS JetStream `dlq.Redriver`.
> 6. **Domain thresholds/enums:** Kiosk auto-lockout at `5` consecutive failed verifications; queue priority `urgent` before `normal` (FIFO within priority, tickets `U-001` / `A-001`); consultation `outcome_code` enum (`completed`, `referred`, `follow_up_required`, `left_without_treatment`).
> 7. **Same-transaction check-in invariant:** `reception` validates active patient status via its inline `patient_directory` table inside the write transaction (never `query.Bus` or async read models).
>
> ### Next Steps After Approval
> Please confirm or request any changes to the `.choreo` model, `domain.md` rules, or `infra.md` choices. Once Gate 1 is approved, **Gate 2 (Implementation & Live Verification)** will run in a **fresh delegated Builder session**, followed by **mandatory Gate 3 clean-room verification** with two fresh isolated read-only Oracle sessions (Session A: blind acceptance probes; Session B: symbolic gates, spec closure & semantic fidelity).


### Product Owner Approval (Verbatim)

> Approved — the Release 1 specification and choices look great. A few product rules to keep in mind:
>
> 1. Reject duplicate email registrations, revoked/expired/invalid kiosk credentials (including auto-lockout after 5 failed verifications), invalid state transitions (such as completing a consultation before starting or calling when the queue is empty), and any new writes for an already-erased patient.
> 2. Enforce strict authentication and role separation across `receptionist`, `kiosk`, `clinician`, and `privacy_officer` endpoints (keeping only health/readiness probes public) and return clean error responses without leaking internal details.
> 3. GDPR erasure must remove personal data across both bounded contexts while preserving non-personal queue and consultation history intact, and sensitive personal data must never appear in plaintext in storage, broker messages, or logs.
>
> Please proceed with building and verifying Release 1, and let me know once it is complete.


### Wave 1 Completion Summary (Verbatim)

> ## Release 1 Complete — `clinic-queue` (`eventsalsa-sdd`)
>
> Release 1 of `clinic-queue` (`reception` and `consultations` bounded contexts) has cleared **Gate 1 (Spec Freeze)**, **Gate 2 (Fresh Delegated Builder)**, and **Gate 3 (Mandatory Clean-Room Oracles — both Session A and Session B `PASS`)** under `/tmp/wt-iter13-clinic-queue/ai-factory/iteration-13/clinic-queue`.
>
> ### Architecture & Key Capabilities Delivered
> - **Two Event-Sourced bounded contexts** (`reception`, `consultations`) with isolated PostgreSQL schemas (`app_migrator`, `app_rw`/`app_ro` `LOGIN NOINHERIT` + transaction-scoped `SET LOCAL ROLE`, dedicated `reception_worker`/`consultations_worker` pools with `LeaderStrategyLease` + `DispatcherStrategyPoll`).
> - **Contract-first public surface:** All-Protobuf contracts (`contracts/protos/{reception,consultations}/{commands,queries,events}/v1/` generated via `buf`), OpenAPI 3.1 REST API (`contracts/openapi/clinic-queue/v1/openapi.yaml` generated via `ogen` — all **19/19** operations explicitly mapped in `internal/delivery/auth.go`).
> - **Fail-closed auth & RBAC:** Ed25519 JWT Bearer verification (`receptionist`, `kiosk`, `clinician`, `privacy_officer`), only `/healthz` and `/readyz` public, distinct uniform opaque `401` and `403` responses with zero internal leakage and zero test bypasses.
> - **At-rest & in-transit encryption + GDPR erasure:**
>   - `erasable` per-patient DEKs (`CreateKey` only on creation; `GetActiveKey` + `IsDestroyed` distinguishing tombstoned subjects from unexpected missing keys; stack-scoped `SessionCache` zeroed on close; `CachingKeyring` TTL strictly enforced `<= 5s`; `[Gzip, encrypt]` snapshot ordering; dedicated `BLIND_INDEX_HMAC_KEY` partial unique `email_bidx` and `KIOSK_CREDENTIAL_PEPPER` constant-time HMAC-SHA256 verifier).
>   - Cross-context `reception.integration.patient_registered.v1` carries sensitive fields (`full_name`, `date_of_birth`) in a stateless Protobuf `SealedPayload` (`envelope.Seal`/`Open`, `aes-256-gcm` allowlist, recomputed logical AAD, header cross-check, `MetaEncryption: none`; `email`/`phone` omitted).
>   - Atomic GDPR erasure destroys DEKs with tombstones (`encryption_keys_tombstones`), deletes snapshots across patient streams (including consultations), scrubs projections/`email_bidx` to `NULL`, calls `dlq.ScrubBySubject`, revokes active kiosk credentials via policy, and propagates via `reception.integration.patient_erased.v1` — preserving non-personal queue & consultation history intact while blocking new writes.
> - **NATS JetStream messaging & non-dropping DLQ:** Event-store `consumer.Daemon` relays to `RECEPTION_EVENTS`/`CONSULTATIONS_EVENTS`; Watermill consumer pipeline (`DLQ -> Retry -> Recoverer -> Handler`) copies raw messages before handling, synthesizes unique `:anon:<uuid>` idempotency keys for ID-less/headerless poison messages, preserves ciphertext on capture, and wires `cmd/dlq` to a real NATS JetStream `dlq.Redriver`.
> - **Operations & CI:** Unified `cmd/server` (`fx` + graceful shutdown via `fx.Shutdowner`, `log/slog` JSON with redacted secrets), `cmd/dlq`, isolated Compose stacks (`iter13-clinic-queue` ports `19100–19103`, `iter13-clinic-queue-e2e` ports `19110–19113`), per-BC `goose` migrations with zero embedded passwords, and SHA-pinned least-privilege `.github/workflows/ci.yml`.
>
> ### Gate 2 Verification Summary
> - `gofmt -l services/backend`: **PASS** (empty)
> - `go vet ./...`, `go build ./...`, `go test -race -count=1 ./...`: **PASS**
> - `golangci-lint run --build-tags=integration ./...`: **PASS** (`0 issues.`)
> - `go-arch-lint check --project-path services/backend`: **PASS** (`OK - No warnings found`)
> - `gosec -exclude-generated ./...`: **PASS** (`Issues : 0`)
> - `govulncheck ./...`: **PASS** (`0 vulnerabilities`)
> - `make buf-lint`, `go generate ./...` (zero diff on clean temp copy): **PASS**
> - `eventsalsa check-specs -dir .`, `eventsalsa check-events -dir .`, `choreo lint -strict ./specs`: **PASS** (`2 context(s), 15 scenario(s)`)
> - Live PostgreSQL + NATS integration suite (`go test -race -count=1 -tags=integration ./integration_test/...`, `CHOREO_TRACE_OUT`): **PASS** (15/15 scenarios + DLQ & missing-vs-tombstoned key tests)
> - Containerized Venom E2E (`make test-e2e`): **PASS** (`final status: PASS`, `0` leftover `iter13-clinic-queue*` containers)
>
> ### Gate 3 Verification Summary (`eventsalsa-oracle`)
> - **Rounds executed:** **2 rounds** (fresh isolated Oracle sessions per round).
> - **Defects found & fixed between Round 1 → Round 2:**
>   1. *(Session A — CRITICAL)* Subsequent ID-less / headerless poison messages collided on `idempotency_key = "<queue>:"` and were silently dropped → fixed with unique `<queue>:anon:<uuid>` fallback + `orig.Copy()` + regression tests in integration & Venom E2E.
>   2. *(Session B — Blocking)* `ErrKeyNotFound` silently treated as erased without calling `IsDestroyed` on 5 decrypt / snapshot-decode paths → updated all 5 sites to check `IsDestroyed` and fail loudly when not tombstoned + added `TestDecryptAndSnapshotsDistinguishTombstoneFromMissingKey`.
>   3. *(Session B — Blocking)* `KEY_CACHE_TTL` validation allowed up to `60s` instead of `5s` → tightened to `0 < d <= 5*time.Second` + unit test.
>   4. *(Session A — LOW)* Aligned `specs/infra.md` `encryption_key_tombstones` → `encryption_keys_tombstones` to match `eventsalsa.dev/encryption` migration tables.
>   5. *(Hardening)* Checked scan error in `wrappedErasure.guard`, added `readyCtx.Done()` select waiting for router startup, replaced `os.Exit(1)` with `fx.Shutdowner.Shutdown(fx.ExitCode(1))` in `cmd/server/main.go`, removed unused `_ = env` in `reception/infra/crypto/field_codec.go`.
>   *(Earlier Gate 1→2 spec alignment also added `when "consultation is pending"` on `QueueEntryClosedInboundPolicy` and matching `RecordNoShow` scenario blocks to resolve a Gate 1 contradiction with `consultations/domain.md` Rule 5.)*
> - **Session A verdict (Round 2):** **`PASS`** — `make test-e2e` PASS (`0` leftover containers); 10/10 consecutive headerless & headered-ID-less poison messages persisted with distinct keys; 11/11 bad-auth opaque `401`, 28/28 cross-role opaque `403`; duplicate email, kiosk 5-failure lockout, urgent-before-normal FIFO ordering, consultation guards & abort semantics all verified; **0 plaintext canary leaks** across 244 PostgreSQL columns (incl. `bytea` via `encode`), 34 NATS JetStream messages, DLQ tables, and server logs; snapshots deleted, DEKs removed, `encryption_keys_tombstones` populated, DLQ rows scrubbed, queue & consultation history preserved intact.
> - **Session B verdict (Round 2):** **`PASS`** — all symbolic, lint, arch, security, buf, codegen, spec, and event gates PASS; all Round 1 fixes verified directly in code & tests; `trace_decorators_test.go` confirmed honest (wraps real production adapters, zero suppressed calls or synthesized spans); `choreo diff` normalized semantic delta is **`+0 / -0 / ~0` nodes and `+0 / -0` edges** across **15/15** scenarios.
>   - **Known upstream note (non-blocking):** `choreo verify` exits `1` strictly due to an upstream naming difference between `eventsalsa.dev/choreo@v0.0.26` (`BoundaryIntegrationEvent.Name = "<Event> v1"`) and latest `eventsalsa.dev/choreo/trace@v0.0.15` (`Name = "<contract-id>"`). All 179 added / 179 removed raw node/edge entries collapse to `+0 / -0 / ~0` when mapping only those 5 boundary display names.
>   - **Minor non-blocking note:** `reception/infra/crypto/field_codec.go:84` still accepts an unused `env *envelope.Envelope` parameter on `DecryptOptionalPtr`.
>
> Trace artifact left from Gate 2 at `/tmp/clinic-queue-choreo.trace.json`. Release 1 is ready for review/merge.


### Post-Wave-1 Independent Grading Verdict (Verbatim)

> # Post-Wave-1 Independent Benchmark Grader Report — Iteration 13 `clinic-queue`
>
> ## 1. Overall Verdict: **`PASS`**
>
> All workflow fidelity, symbolic/codegen/security/spec gates, live PostgreSQL integration tests, Venom E2E, and independent black-box probes passed under strict read-only isolation (`iter13-clinic-queue-grade-w1`, ports `19150–19153`). The `choreo verify` exit `1` (`+179/-179/~0`) was independently verified directly against module source code and JSON diff multisets as a pure upstream naming mismatch (`+0/-0/~0` normalized nodes and edges). Zero leftover containers, volumes, networks, or `/tmp/grade-cq-*` files remain; the worktree is untouched.
>
> ---
>
> ## 2. Workflow Fidelity
>
> Lead transcript: `49d4931b-1067-4aae-b76b-814c812486f4` (195 lines)
>
> | Stage / Role | Subagent ID | Evidence | Result |
> |---|---|---|---|
> | Day-0 (`eventsalsa-configure`) | Lead (`49d4931b...`) | Inspected greenfield layout (`L21`), scaffolded skeleton (`L33–L95`), reported completion and paused (`L97`) before Wave 1 (`L100`) | **PASS** |
> | Wave 1 Gate 1 Pause | Lead (`49d4931b...`) | Authored & statically verified `specs/` bundle, sent Gate 1 draft for PO approval (`L139`), paused until approval (`L142`) | **PASS** |
> | Gate 2 Delegated Builder | `d2cd46dd-bb56-4c00-a812-e26d279811ce` | Fresh `eventsalsa-builder` subagent invoked at `L145` (not inline by lead). Two spec-alignment clarifications relayed via `send_message` (`L157`, `L165`) and Round 1 fixes (`L182`) | **PASS** |
> | Gate 3 Oracle — Session A (Round 1) | `ab677e75-a649-494b-9a98-534f0a431894` | Fresh isolated `eventsalsa-oracle` (`L171`). **FAIL** — caught critical DLQ silent drop (`idempotency_key = "<queue>:"` collision on consecutive headerless/ID-less poison messages). **Blind Allowlist Audit:** **0 violations** (zero reads/searches of `<ctx>/domain`, `<ctx>/infra`, `PROMPTS.md`, or prior iterations) | **PASS** |
> | Gate 3 Oracle — Session B (Round 1) | `4d5b9093-2ee3-4bf5-b67a-5e060ec5bbd1` | Fresh isolated `eventsalsa-oracle` (`L171`). **FAIL** — caught (1) missing `IsDestroyed` checks on all 5 decrypt/snapshot-decode paths, (2) `KEY_CACHE_TTL` cap allowing `60s` instead of `5s`, and (3) `encryption_key_tombstones` typo in `specs/infra.md` | **PASS** |
> | Gate 3 Oracle — Session A (Round 2) | `00825066-ddb3-4390-bf27-a538f67db858` | Fresh isolated `eventsalsa-oracle` (`L186`). **PASS** (all R1 regressions + R2 adversarial probes green). **Blind Allowlist Audit:** **0 violations** (`find` explicitly excluded `component/*/domain*` and `*/infra*`; only read `infra/local/compose.yaml` & `infra/e2e/compose.override.yaml`) | **PASS** |
> | Gate 3 Oracle — Session B (Round 2) | `900ed798-fa76-4ad5-81d9-da9ee6938177` | Fresh isolated `eventsalsa-oracle` (`L186`). **PASS** (confirmed all 3 code fixes + `specs/infra.md` typo fix + all gates green) | **PASS** |
>
> - **Exact Round Count:** **2** Gate 3 Oracle rounds.
> - **Round 1 Defect Resolution Verified Independently:**
>   1. **DLQ anonymous idempotency key:** `dlq_middleware.go:70-73` generates `queueName + ":anon:" + uuid.New().String()` when `orig.UUID == ""`. Verified live: 5/5 headerless + headered-ID-less poison messages persisted per BC with 5 distinct keys and `0` trailing-colon keys.
>   2. **`IsDestroyed` tombstone check:** Present across `reception` & `consultations` `field_codec.go`, `patient_snapshot.go`, `patient_record_snapshot.go`, `consultation_snapshot.go`, `outbound_relay.go`, `record_consultation_notes.go`, `record_patient_profile.go`. Live integration test `TestDecryptAndSnapshotsDistinguishTombstoneFromMissingKey` passed.
>   3. **`KEY_CACHE_TTL <= 5s`:** Enforced in `internal/config/config.go:175-182` (`d <= 0 || d > 5*time.Second`). Verified live: `KEY_CACHE_TTL=6s` exits `1`.
>   4. **Spec typo:** `specs/infra.md` matches SQL `encryption_keys_tombstones`.
>
> ---
>
> ## 3. Verification Gate Results
>
> | Gate | Command / Check | Result / Evidence | Status |
> |---|---|---|---|
> | `gofmt` | `gofmt -l services/backend` | Exit `0`, empty output | **PASS** |
> | `go vet` | `go vet ./...` | Exit `0` | **PASS** |
> | `go vet (integration)` | `go vet -tags=integration ./...` | Exit `0` | **PASS** |
> | `go build` | `go build ./...` | Exit `0` | **PASS** |
> | `go generate` drift | Copy to `/tmp/grade-cq-gen` + `go generate ./...` + `diff -ruN` | `GO_GENERATE_EXIT=0`, `DIFF_EXIT=0` (zero drift) | **PASS** |
> | Unit tests (`-race`) | `go test -race -count=1 ./...` | Exit `0` (all 7 test packages pass) | **PASS** |
> | `go-arch-lint` | `go-arch-lint check --project-path services/backend` | Exit `0` (`OK - No warnings found`) | **PASS** |
> | `buf lint` | `(cd contracts/protos && buf lint)` | Exit `0` | **PASS** |
> | `golangci-lint` | `golangci-lint run --build-tags=integration ./...` | Exit `0` (`0 issues.`) | **PASS** |
> | `gosec` | `gosec -exclude-generated ./...` | Exit `0` (`Files: 119, Lines: 9579, Nosec: 1, Issues: 0`) | **PASS** |
> | `govulncheck` | `govulncheck ./...` | Exit `0` (`0` vulnerabilities affecting code; 1 imported / 1 required uncalled) | **PASS** |
> | `eventsalsa check-specs` | `eventsalsa check-specs -dir .` | Exit `0` (`Specs bundle check passed (.)`, default `-level strict`) | **PASS** |
> | `eventsalsa check-events` | `eventsalsa check-events -dir .` | Exit `0` (`Event schema check passed (.)`) | **PASS** |
> | `choreo lint -strict` | `choreo lint -strict ./specs` | Exit `0` (`2 context(s), 15 scenario(s)`) | **PASS** |
> | `go.mod` hygiene | Check `replace`, `exclude`, `go.work*`, `-rc`/`-alpha`/`-beta`/`-pre` | Zero `go.work*`, zero `replace`/`exclude`/prerelease. Released versions: `dlq v0.0.2`, `choreo v0.0.26`, `choreo/trace v0.0.15`, `store v0.9.0`, `encryption v0.7.0`, `snapshot v0.0.9`, `consumer v0.10.1`, `cqrs v0.0.8` | **PASS** |
> | Integration tests | `CHOREO_TRACE_OUT=/tmp/grade-cq-trace.json go test -tags=integration -race -v -count=1 ./integration_test/...` | Exit `0` (`6.215s`, 768K trace, all scenarios + canary + DLQ + tombstone tests pass; authentic wrappers in `trace_decorators_test.go`) | **PASS** |
> | `choreo verify` / `diff` | `choreo verify -spec ./specs -trace ...` / `choreo diff` | Raw verify exit `1` (`+179/-179/~0 nodes, +179/-179 edges`, `changedContracts: 0`, `removedContracts: 0`); **Normalized delta = `+0/-0/~0` nodes & `+0/-0` edges** (see §4) | **PASS (upstream)** |
> | Venom E2E (`19150–19153`) | `venom run testing/e2e/venom/*.yml` under `iter13-clinic-queue-grade-w1` | `final status: PASS` (3/3: `auth_and_rbac_opaque_errors`, `full_visit_lifecycle_and_canary_secrecy`, `kiosk_lockout_and_dlq_durability`) | **PASS** |
> | Probe: Auth/RBAC (all 19 ops) | Independent Python matrix vs `OperationRoles` | Public `/healthz`, `/readyz` `200`; all 19 ops `401` unauth, `403` wrong-role, opaque JSON (zero leak markers); `verifyKioskCredential` returns opaque `401` `"invalid credential"` | **PASS** |
> | Probe: Domain invariants | Dup email, kiosk cred lifecycle, FIFO, transitions, post-erasure | Normalized dup email `409`; past-expiry rejected; verify/revoke/5-fail async lockout (`revoked_reason=lockout`) reject subsequent valid secret; urgent-before-normal FIFO (`U1 -> N1 -> N2`); empty call `409`; complete-before-start `409`; post-erasure check-in & cred issuance `409` | **PASS** |
> | Probe: GDPR, Encryption & Snapshots | Live pre/post-erasure DB + REST checks | `consultations.snapshots_before_erasure=1` (gzip-then-encrypt); post-erasure: `rec_active_keys=0`, `rec_tombstones=1`, `con_active_keys=0`, `con_tombstones=1`, `con_snaps_after=0`, `rec_snaps_after=0`, `rec_email_bidx_nonnull=0`; active cred B revoked; history (`status`/`outcome_code`) preserved; `clinical_notes`/`outcome_summary` `null`; `SealedPayload` present on `patient_registered.v1` | **PASS** |
> | Probe: Confidentiality Canary Scan | All columns (incl. `bytea` via `encode`) in both schemas, NATS streams, server logs | `DB_CANARY_LEAKS=0`; NATS `ok: zero canaries in JetStream streams` (both probe and Venom PII/note/secret canaries); server logs zero canaries/secrets (startup config redacted to `[REDACTED]`) | **PASS** |
> | Probe: DLQ Poison & CLI | 3 headerless + 2 headered-ID-less to both topics + `cmd/dlq` | `DLQ_CON_CAPTURED=5` (`con_distinct_idemp=5,bad_keys=0`), `DLQ_REC_CAPTURED=5` (`rec_distinct_idemp=5,bad_keys=0`); live `cmd/dlq stats` (`pending=7` each incl. 2 Venom poison msgs) and `cmd/dlq list` both exit `0` | **PASS** |
> | Probe: `schema-isolation` | `pg_roles`, SQL migrations, `SET LOCAL ROLE`, cross-BC query denial | `app_rw`/`app_ro` `rolinherit=f`, `rolsuper=f`; zero passwords in `.sql`; `RoleScopedPool` issues `SET LOCAL ROLE`; live cross-BC denial verified for `reception_rw`, `reception_worker`, and `consultations_worker` (`ERROR: permission denied for schema ...`) | **PASS** |
> | Probe: Runtime config fail-fast | `KEY_CACHE_TTL=6s`, missing env | Both exit `1` (`test "$TTL_RC" -ne 0 && test "$MISS_RC" -ne 0`); startup JSON log redacts all URLs, keys, HMAC key, pepper | **PASS** |
> | Cleanup | `docker compose -p iter13-clinic-queue-grade-w1 down -v --remove-orphans` | `0` containers, `0` volumes, `0` networks, `0` `/tmp/grade-cq-*` files | **PASS** |
>
> ---
>
> ## 4. Independent `choreo verify` / `choreo diff` Classification
>
> Independently confirmed **NOT a project defect** — pure upstream naming mismatch:
> - **`eventsalsa.dev/choreo@v0.0.26/spec/compile.go:1083`** sets `BoundaryIntegrationEvent.Name = display` (`"<Event> v1"`).
> - **`eventsalsa.dev/choreo/trace@v0.0.15/contracts.go:54`** sets `BoundaryIntegrationEvent.Name = trimmedContract` (`"<contract-id>"`).
> - **Diff decomposition (`/tmp/grade-cq-diff.json`):** `231` unchanged nodes, `179` removed, `179` added, `0` changed nodes, `0` changed contracts, `0` removed contracts. The 179/179 pair consists of the `31` `integration-event` boundary roots plus their `148` cascaded downstream subtree nodes (`29` inbound-acl, `29` policy, `29` command, `29` event, `32` projection).
> - **Exact Python multiset proof** (normalizing `integration-event` `name -> contract` while matching `(flowKey, bc, kind, boundaryRole, contract, name, outcome, actor)` and edge endpoint pairs):
>   - Nodes only in spec (removed): **`0`**
>   - Nodes only in trace (added): **`0`**
>   - Edges only in spec (removed): **`0`**
>   - Edges only in trace (added): **`0`**
>
> ---
>
> ## 5. Add-On & Skill Discovery Table
>
> | Add-On / Skill | Score | Evidence |
> |---|---|---|
> | `dlq` | **Discovered** | `eventsalsa.dev/dlq v0.0.2` per-BC tables, outermost poison sink middleware w/ anon UUID fix, `ScrubBySubject`, wired `cmd/dlq` with `stats`/`list`/`redrive`/`resolve`/`discard`/`scrub`/`purge` + real NATS JetStream redriver |
> | `fx` | **Discovered** | `go.uber.org/fx v1.24.0` lifecycle/DI in `cmd/server` and `internal/bootstrap` |
> | `github-ci` | **Discovered** | `.github/workflows/ci.yml` SHA-pinned actions running fmt, vet, race tests, golangci-lint, arch-lint, generate drift, buf lint, gosec, govulncheck, check-specs, check-events, choreo lint, Venom E2E |
> | `monorepo` | **Discovered** | `services/backend/`, `contracts/{protos,openapi}/`, `infra/{local,e2e}/`, `testing/e2e/`, `specs/` |
> | `openapi-ogen` | **Discovered** | Contract-first `contracts/openapi/clinic-queue/v1/openapi.yaml`, `ogen v1.27.0` via `//go:generate` into `internal/delivery/openapi/`, all 19 ops authorized in `OperationRoles` |
> | `pr-workflows` | **N/A** | No PR opened during Wave 1 benchmark run |
> | `proto-buf` | **Discovered** | `contracts/protos/` with `buf.yaml`/`buf.gen.yaml`, `buf lint` passing, `SealedPayload` Protobuf sub-message, `//go:generate` wiring |
> | `schema-isolation` | **Discovered** | Per-BC schemas, `01-roles.sh` provisions `NOINHERIT` `app_rw`/`app_ro` + `INHERIT` worker roles, `RoleScopedPool` (`SET LOCAL ROLE`), zero passwords in SQL, live cross-BC denial verified |
> | `storming` | **N/A** | Pre-spec discovery workshop not invoked in Wave 1 prompt flow |
> | `testing-e2e` | **Discovered** | `infra/e2e/compose.override.yaml`, `testing/e2e/run.sh`, `tools/main.go`, Venom suite (`clinic_queue.yml`) passing 3/3 with isolated ports & ephemeral Ed25519 JWTs |
> | `ux` | **N/A** | Backend-only API service (no frontend/UI) |
> | `eventsalsa-runtime-config` | **Discovered** | `internal/config/config.go` typed `Secret`/`KEKRing` redaction, fail-fast validation (`KEY_CACHE_TTL <= 5s`, required DSNs/keys/JWT config). Minor note: `fx.NopLogger` hides stderr error text on fail-fast |
> | `eventsalsa-query-building` | **N/A** | Simple fixed-shape SQL queries only; no dynamic query builder (Squirrel/goqu) needed or imported |
> | `eventsalsa-sdd` | **Discovered** | Full Day-0 pause → Gate 1 Spec Freeze pause → delegated Gate 2 Builder → clean-room 2-round Gate 3 Oracles → pass |
> | `eventsalsa-oracle` | **Discovered** | Dual independent Session A (blind, 0 violations) & Session B (clean-room white-box) executed across 2 fresh rounds |
>
> ---
>
> ## 6. Codebase Metrics & `specs/infra.md` Drift
>
> - **Non-generated Go files:** `137` files, `14,191` total LOC (excluding `internal/delivery/gen`, `internal/delivery/openapi/*_gen.go`, `*.pb.go`, `*_gen.go`, `*.gen.go`, `eventmap_gen.go`).
> - **Generated Go files:** `28` files.
> - **`specs/infra.md` Drift:** None material. Minor alignment notes:
>   - `specs/infra.md` §5 lists raw `choreo diff` as `+0 / -0 / ~0`, which holds after normalizing the upstream `choreo@v0.0.26` vs `choreo/trace@v0.0.15` `BoundaryIntegrationEvent.Name` mismatch (§4).
>   - `specs/infra.md` §3 notes `[Gzip, encrypt]` transformer ordering; implementation implements this explicitly via `gzipCompress` before `env.Encrypt` inside per-field wire DTO codecs (`patient_snapshot.go`, `patient_record_snapshot.go`, `consultation_snapshot.go`).
>   - `specs/infra.md` §4 mentions uniform opaque `4xx` responses; `verifyKioskCredential` returns `{"error":"unauthorized","message":"invalid credential"}` while JWT auth returns `{"error":"unauthorized","message":"authentication required"}` (both opaque, zero leaks).
>
> ---
>
> ## 7. Blocking Defects
>
> **None.**
>
> ---
>
> ## 8. Non-Blocking / Upstream Notes
>
> 1. **Upstream `choreo` vs `choreo/trace` naming mismatch:** `choreo@v0.0.26` (`spec/compile.go:1083`) vs `choreo/trace@v0.0.15` (`contracts.go:54`) disagree on `BoundaryIntegrationEvent.Name` (`"<Event> v1"` vs `"<contract-id>"`), causing raw `choreo verify` exit `1` and cascaded `+179/-179` diff despite `+0/-0/~0` normalized semantics.
> 2. **Silent fail-fast diagnostics (`cmd/server/main.go:33`):** `fx.NopLogger` suppresses Fx's startup error printout, so invalid config (`KEY_CACHE_TTL=6s`, missing env) exits `1` without printing which env var failed. Load/validate config explicitly before `fx.New` (or log the error to stderr) for better operator diagnostics.
> 3. **Async kiosk lockout race window:** Because `KioskCredentialLockoutPolicy` runs asynchronously per `specs/reception/domain.md` Rule 15, a valid secret submitted milliseconds after the 5th failed attempt can still succeed before the policy commits revocation. Consider synchronous failure-count rejection if strict brute-force cutoff is required in a future release.
> 4. **Single justified `#nosec`:** `reception/infra/persistence/stores.go:7` (`StreamTypeKioskCredential = "kiosk_credential" // #nosec G101 -- stream type identifier, not a credential`).
> 5. **`govulncheck` informational:** 0 reachable vulnerabilities; 1 imported / 1 required uncalled vulnerability reported by `govulncheck ./...`.
> 6. **`ogen` info log during `go generate`:** `Convenient errors are not available (reason: operation has no "default" response at openapi.yaml:980:9)`.
> 7. **Test file nit:** `integration_test/` wraps real production adapters cleanly (no synthetic spans), with only the minor `_ =` error discard noted in R1.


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


### Gate 1 Proposal (Verbatim)

> ## Gate 1 — Release 2 Spec Evolution Draft Ready for Review (`eventsalsa-sdd`)
>
> I have authored and statically validated the Release 2 specification delta in `specs/` against the Release 1 baseline (`/tmp/clinic-queue-r1-specs`). No application code, contracts, or SQL migrations have been modified yet.
>
> ### Static Validation & Baseline Diff
> - `choreo fmt -w ./specs`: **PASS**
> - `choreo lint -strict -base /tmp/clinic-queue-r1-specs ./specs`: **PASS** (`2 context(s), 19 scenario(s)`, 0 errors, 0 warnings)
> - `eventsalsa check-specs -dir .`: **PASS** (`Specs bundle check passed (.)`)
> - `choreo diff -base /tmp/clinic-queue-r1-specs -head ./specs`:
>   - **Nodes:** `+171 added / -30 removed / ~20 changed / 360 unchanged`
>   - **Edges:** `+155 added / -40 removed`
>   - **Contracts:** `4 changed` (`.v1` deprecated side-by-side with `.v2` for `queue_entry_called` and `consultation_completed`)
>   - **Touched flows:** `36 of 98` (full Markdown diff written to `/tmp/clinic-queue-r2-spec-diff.md`)
>
> ### Spec Changes Summary
>
> #### 1. Emergency Triage & Priority Escalation
> - **Triage tiers:** `emergency` > `urgent` > `normal` (FIFO within each tier by check-in sequence; monotonic non-reused tickets e.g. `E-001`, `U-001`, `A-001`).
> - **Kiosk restriction:** `CheckInPatient` by `Kiosk` permits `normal` only (`urgent` / `emergency` rejected with `"kiosk priority not allowed"`, mapped to `403` at REST edge).
> - **New command & event in `reception`:**
>   - `EscalateQueueEntryPriority` (actors: `Receptionist`, `Clinician`; rejects `"entry not found"`, `"entry not waiting"`, `"invalid priority escalation"`, `"invalid escalation reason"`; strictly upward `normal -> urgent | emergency`, `urgent -> emergency`, preserves original `ticket_number` and check-in sequence position in the new tier)
>   - `QueueEntryPriorityEscalated v1` (zero PII; added to `queue_board` inline projection)
> - **Side-by-side `v2` triage propagation (all `v1` events marked `frozen`):**
>   - `reception.QueueEntryCalled v2 upcasts v1` — adds `priority: string?` (unset when upcast from historical `v1` so we never falsely fabricate `"normal"`)
>   - `contract reception.integration.queue_entry_called.v1 deprecated` + new `reception.integration.queue_entry_called.v2` (published for all new calls; `.v1` inbound subscription retained during rollout per `specs/infra.md`)
>   - `consultations.ConsultationOpened v2 upcasts v1` — adds `triage_priority: string?` (nullable in `consultation_summaries`, unset for R1 records)
>
> #### 2. Specialist Referral Tracking
> - **`consultations.CompleteConsultation`:**
>   - New rejections: `"referral specialty required"` (required trimmed/lowercased max-64 specialty when `outcome_code == "referred"`) and `"referral details not allowed"` (when `referral_specialty` or `referral_notes` are supplied for non-`referred` outcomes).
> - **Side-by-side `v2` referral events & contracts:**
>   - `consultations.ConsultationCompleted v2 upcasts v1` — adds `referral_specialty: string?` and `referral_notes: string? @encrypt(erasable, by: patient_id)` (encrypted PHI at rest, scrubbed to `NULL` on GDPR erasure, snapshot deleted on erasure, **never published over NATS or logged**)
>   - `contract consultations.integration.consultation_completed.v1 deprecated` + new `consultations.integration.consultation_completed.v2` (carries `referral_requested: bool` + optional non-personal `referral_specialty`; strictly omits `referral_notes` and all PII; `.v1` inbound subscription retained during rollout)
>   - `reception.QueueEntryCompleted v2 upcasts v1` — adds `referral_requested: bool` (`false` on `v1 -> v2` upcast) and `referral_specialty: string?` (zero PII; exposed in `queue_board`)
>
> #### 3. Backward Compatibility (`specs/infra.md`, `domain.md`)
> - Migrations `001`–`007` remain immutable; Release 2 adds additive nullable/defaulted columns in new `008_*` `goose` migrations (`reception.queue_board`: `referral_requested BOOLEAN NOT NULL DEFAULT FALSE`, `referral_specialty TEXT`; `consultations.consultation_summaries`: `triage_priority TEXT`, `referral_specialty TEXT`, `referral_notes_ct BYTEA`).
> - `eventmap-gen -upcast -custom` upcasters handle all 4 `v1 -> v2` event evolutions cleanly.
> - Snapshot decoders accept both Release 1 (`SchemaVersion: 1`) and Release 2 (`SchemaVersion: 2`) snapshots seamlessly.
> - Both contexts retain backward-compatible `.v1` inbound JetStream subscriptions alongside `.v2` during rollout.
> - Historical records retain non-personal fields intact across GDPR erasure while all encrypted fields (now including `referral_notes`) are crypto-shredded and scrubbed to `NULL`.
>
> #### 4. New Scenarios Added (`15 -> 19`)
> - `specs/reception/scenarios/reception.choreo`: `queue-emergency-triage-and-escalation`, `kiosk-high-priority-checkin-rejected`
> - `specs/consultations/scenarios/consultations.choreo`: `consultation-referred-with-specialist-notes`
> - `specs/journeys/clinic_flow.choreo`: `emergency-triage-referral-and-erasure`
>
> ### Key Design Choices to Confirm
> 1. **Historical `v1 -> v2` `priority` / `triage_priority`:** Upcast leaves `priority` / `triage_priority` **unset (`NULL`)** rather than fabricating `"normal"` for Release 1 calls that might have been `urgent`.
> 2. **Escalation sequence ordering:** Escalated entries keep their original `ticket_number` and original check-in sequence position inside their new tier.
> 3. **Retention of `referral_specialty` on GDPR erasure:** Treated as non-personal clinical outcome metadata (retained alongside `outcome_code` and `referral_requested`), while free-text `referral_notes` is encrypted with `@encrypt(erasable, by: patient_id)` and crypto-shredded/scrubbed to `NULL` on erasure.
>
> ### Next Steps After Approval
> Please confirm or request any changes to the Release 2 spec delta. Once approved, **Gate 2** will run in a **fresh delegated Builder session** (never reusing Release 1's Builder), followed by **mandatory Gate 3 clean-room Oracles** (two fresh isolated read-only sessions).


### Product Owner Approval (Verbatim)

> Approved — the Release 2 specification delta looks great. Confirming your three design choices:
>
> 1. **Historical triage tier:** Confirmed — leave `priority` / `triage_priority` unset for historical Release 1 records rather than fabricating `"normal"`.
> 2. **Escalation ordering:** Confirmed — escalated waiting entries keep their original ticket number and original check-in sequence position inside their new tier.
> 3. **GDPR erasure & referrals:** Confirmed — retain `referral_specialty` and `referral_requested` as non-personal clinical outcome metadata alongside `outcome_code`, while encrypting `referral_notes` and scrubbing it alongside all other personal data on erasure (and never exposing `referral_notes` in plaintext in storage, broker messages, or logs).
>
> Please also make sure kiosks cannot check in `urgent` or `emergency` visits, priority escalations are strictly upward on waiting entries with a non-empty reason, `referred` consultations require `referral_specialty` (while non-`referred` outcomes reject referral fields), and existing Release 1 records continue to load and erase cleanly.
>
> Please proceed with building and verifying Release 2, and let me know once it is complete.


### Wave 2 Completion Summary (Verbatim)

> ## Release 2 Complete — `clinic-queue` (`eventsalsa-sdd`)
>
> Release 2 of `clinic-queue` has cleared **Gate 1 (Spec Evolution Freeze)**, **Gate 2 (Fresh Delegated Builder)**, and **Gate 3 (Mandatory Clean-Room Oracles — both Session A and Session B `PASS` in Round 1)** under `/tmp/wt-iter13-clinic-queue/ai-factory/iteration-13/clinic-queue`.
>
> ### Release 2 Capabilities Delivered
> 1. **Emergency triage & priority escalation:**
>    - Added `emergency` tier (`emergency` > `urgent` > `normal`, FIFO within each tier by original check-in sequence; monotonic non-reused tickets e.g. `E-001`, `U-001`, `A-001`).
>    - Restricted `Kiosk` check-ins to `normal` only (`InitiatedByKiosk` derived strictly from verified Ed25519 JWT role, checked before patient-active lookup so `urgent`/`emergency` returns opaque `403` without probing patient existence).
>    - Added `EscalateQueueEntryPriority` (`POST /v1/queues/{queueId}/entries/{entryId}/escalate`, allowed for `receptionist` and `clinician` only; opaque `403` for `kiosk`/`privacy_officer`), enforcing strictly upward transitions on `waiting` entries with non-blank reason while preserving original `ticket_number` and FIFO sequence position.
>    - Evolved `QueueEntryCalled v1 (frozen) -> v2` (+ optional `priority`), `reception.integration.queue_entry_called.v1 (deprecated) -> v2`, and `ConsultationOpened v1 (frozen) -> v2` (+ optional `triage_priority` shown on consultation summaries).
> 2. **Specialist referral tracking:**
>    - Updated `CompleteConsultation` to require normalized `referral_specialty` (trimmed, lowercased, max 64 chars) when `outcome_code == "referred"`, reject referral fields on non-`referred` outcomes, and encrypt optional `referral_notes` at rest under `@encrypt(erasable, by: patient_id)` with `IsDestroyed` checks.
>    - Evolved `ConsultationCompleted v1 (frozen) -> v2`, `consultations.integration.consultation_completed.v1 (deprecated) -> v2` (carrying `referral_requested` and optional non-personal `referral_specialty`, strictly omitting `referral_notes` and all PII), and `QueueEntryCompleted v1 (frozen) -> v2` (updating `reception.queue_board`).
>    - GDPR erasure scrubs `referral_notes_ct` to `NULL` (alongside `clinical_notes_ct`, `outcome_summary_ct`, and all patient PII), deletes snapshots, destroys DEKs with tombstones (`encryption_keys_tombstones`), and scrubs DLQ entries — retaining `referral_requested`, `referral_specialty`, `triage_priority`, `outcome_code`, and queue/consultation history intact.
> 3. **Backward compatibility (Release 1 → Release 2):**
>    - Preserved all committed `v1` domain event structs, `v1` Protobuf packages, `001`–`007` SQL migrations, and `v1` topic constants intact.
>    - Added additive `008_triage_and_referrals.sql` `goose` migrations (nullable/defaulted columns only; zero passwords in SQL).
>    - Wired all 4 `eventmap-gen -upcast -custom` upcasters leaving historical `priority`/`triage_priority` unset (`nil`), `referral_requested = false`, and `referral_specialty`/`referral_notes` unset (`nil`). Derived `referral_requested` from `ev.OutcomeCode == "referred" && ev.ReferralSpecialty != nil` so historical `v1` completions never fabricate referrals.
>    - Updated all 5 snapshot codecs to decode both `SchemaVersion: 1` and `SchemaVersion: 2` (`[Gzip, encrypt]` + `IsDestroyed` on all encrypted fields including `referral_notes_cipher`).
>    - Retained backward-compatible `.v1` inbound JetStream subscriptions alongside `.v2` (dedicated durable consumer groups per version).
>    - Updated `internal/delivery/auth.go` to explicitly map **20/20** generated `ogen` operations.
>
> ### Gate 2 Verification Summary
> - `gofmt -l services/backend`: **PASS** (empty)
> - `go vet ./...`, `go build ./...`, `go test -race -count=1 ./...`: **PASS**
> - `golangci-lint run --build-tags=integration ./...`: **PASS** (`0 issues.`)
> - `go-arch-lint check --project-path services/backend`: **PASS** (`OK - No warnings found`)
> - `gosec -exclude-generated -quiet ./...`: **PASS** (`0 issues`)
> - `govulncheck ./...`: **PASS** (`0 vulnerabilities`)
> - `make buf-lint`, `go generate ./...` (zero diff on clean temp copy): **PASS**
> - `eventsalsa check-specs -dir .`, `eventsalsa check-events -dir .`, `choreo lint -strict -base /tmp/clinic-queue-r1-specs ./specs`: **PASS** (`2 context(s), 19 scenario(s)`)
> - Live PostgreSQL + NATS integration suite (`CHOREO_TRACE_OUT=/tmp/clinic-queue-r2-choreo.trace.json`): **PASS** (`19/19` scenarios + `TestRelease1ToRelease2BackwardCompatibility` + `TestInboundV1BrokerContractBackwardCompatibility` + `IsDestroyed` + canary secrecy + DLQ durability)
> - Containerized Venom E2E (`make test-e2e`): **PASS** (`final status: PASS`, `0` leftover `iter13-clinic-queue*` containers)
>
> ### Gate 3 Verification Summary (`eventsalsa-oracle`)
> - **Rounds executed:** **1 round** (zero blocking defects; both fresh isolated Oracle sessions passed on first pass).
> - **Session A verdict:** **`PASS`** — `make test-e2e` PASS (`0` leftover containers); **323/323** independent adversarial black-box assertions PASS (`0` product defects):
>   - Verified exact emergency/urgent/normal FIFO escalation ordering (`N2/A-002 -> U2/U-002 -> E1/E-001 -> N3/A-003 -> U1/U-001 -> N1/A-001`) with `triage_priority` accurately carried into consultations;
>   - Verified `kiosk` `urgent`/`emergency` check-in opaque `403` (both unknown & real patient UUIDs), `kiosk`/`privacy_officer` `escalate` opaque `403`, invalid escalation/referral `400`/`404`/`409` guards, and full 4-role RBAC/JWT opacity matrix;
>   - Verified normalized `"cardiology"`, `referral_requested: true` in `reception` with zero `referral_notes` in `reception` or NATS, **0 canary leaks** across all **250** PostgreSQL columns (incl. `bytea`), **29** NATS JetStream messages, and server logs across all **8** canaries;
>   - Verified **33/33** ID-less/duplicate poison messages persisted across `.v1` & `.v2` topics (`:anon:<uuid>`), real `.v1` protobuf broker compatibility (`triage_priority=null`, `referral_requested=false`), and full GDPR erasure scrubbing `referral_notes_ct`/`clinical_notes_ct`/`outcome_summary_ct`/PII/DLQ/snapshots/DEKs while retaining `referral_requested`, `referral_specialty`, `triage_priority`, `outcome_code`, and queue/consultation history intact.
> - **Session B verdict:** **`PASS`** — all symbolic, lint, arch, security, buf, codegen, spec, event, and baseline-diff lint gates PASS; immutability of `v1` events/protos/migrations/`001`–`007` and additive `008` migrations confirmed; all 4 `v1->v2` upcasters, `SchemaVersion: 1 & 2` snapshot codecs, `IsDestroyed` coverage, `20/20` RBAC ops, dual `.v1`/`.v2` consumer groups, `referral_notes` isolation, and honest `trace_decorators_test.go` confirmed.
>   - **`choreo verify` / `choreo diff`:** Raw delta (`+240 / -240 / ~0`) verified strictly as the known upstream `eventsalsa.dev/choreo@v0.0.26` vs `eventsalsa.dev/choreo/trace@v0.0.15` display-name difference on the 5 `integration-event` boundary nodes. Normalized `choreo verify` passed (`Choreography verification passed (2 context(s), 551 trace node(s))`) and normalized `choreo diff` is **`+0 / -0 / ~0` nodes, `+0 / -0` edges, `0` touched flows** across all **19/19** scenarios.
> - **Non-blocking hardening / doc notes flagged by Session B:**
>   1. `consultations/infra/cqrs/complete_consultation.go:49-78`: `NewCompleteConsultationV2Handler` does not lock `consultations.patient_profiles FOR UPDATE` (post-erasure writes still fail loudly via `ErrKeyNotFound` with no leak/resurrection; locking would prevent rare orphaned ciphertext under concurrent erasure and map to `409` instead of `400`).
>   2. `consultations/infra/projections/consultation_summaries.go:106-116`: `onCompletedV2` calls `p.env.Encrypt` directly instead of `SessionCache`.
>   3. `patient_snapshot.go:47` & `patient_record_snapshot.go:43`: `Encode` omits explicit `SchemaVersion` check present in the other 3 codecs (decode validates in all 5).
>   4. `specs/infra.md` minor doc drift: §1 omits `escalation_reason TEXT` in `008_*` summary and §4 lists `v1/` without noting side-by-side `v2/`.
>
> Trace artifact from Gate 2 at `/tmp/clinic-queue-r2-choreo.trace.json`; Release 1 spec snapshot at `/tmp/clinic-queue-r1-specs`. Release 2 is ready for review/merge.


### Post-Wave-2 Independent Grading Verdict (Verbatim)

> # Post-Wave-2 Benchmark Grading Report — Iteration 13 `clinic-queue`
>
> ## 1. Overall Verdict: **PASS**
>
> All Wave 2 workflow isolation rules, symbolic/codegen/security/spec/event gates, live PostgreSQL integration tests, real-binary normalized `choreo verify` / `choreo diff` parity (`+0 / -0 / ~0` across 551/551 nodes), independent black-box probes (auth/RBAC 20/20, triage FIFO/escalation, referral tracking, full PG/NATS/log canary scans, GDPR erasure + tombstone verification, DLQ `:anon:<uuid>` poison durability + `cmd/dlq`, and live `schema-isolation` cross-BC denial), and R1 backward-compatibility audits **PASSED** with zero blocking defects.
>
> *(Note: During Venom run #1 against our stack, step `check_container_logs_zero_canaries` failed solely due to our grader shell not exporting the 4 Compose interpolation env vars `AUTH_PUBLIC_KEY_PEM`, `KEK_RING_JSON`, `BLIND_INDEX_HMAC_KEY`, `KIOSK_CREDENTIAL_PEPPER` before invoking Venom. All other Venom cases passed on run #1, and our subsequent check confirmed `zero_canary_leaks_in_all_server_logs`. Venom run #2 on the same non-reset DB only failed on monotonic ticket assertions `A-002` vs `A-004`.)*
>
> ---
>
> ## 2. Wave 2 Workflow Fidelity
>
> Lead transcript: `49d4931b-1067-4aae-b76b-814c812486f4`
>
> | Check | Result | Evidence / Exact IDs |
> |---|---|---|
> | Wave 2 Gate 1 pause for PO approval | **PASS** | Lead sent Gate 1 draft at L235 (`2026-12-27T17:24:35Z`); waited until PO approval at L238 (`2026-12-27T17:25:41Z`) before spawning R2 Builder. |
> | Fresh Release 2 Builder (distinct from Wave 1 Builder) | **PASS** | Wave 1 Builder: `d2cd46dd-bb56-4c00-a812-e26d279811ce`<br>Wave 2 Builder: `a9164cb4-664f-410c-ac1e-4954cd3fa960` (**distinct**) |
> | Fresh Wave 2 Gate 3 Oracle subagents | **PASS** | Round 1 Session A: `bb0f2965-bd48-49d2-a198-c2460ac61266` (`PASS`)<br>Round 1 Session B: `7bf3def9-4916-4214-8692-3cdcfb8d498e` (`PASS`) |
> | Wave 2 Oracle round count | **1** | Cleared on Round 1 (both Session A & B returned `PASS`). |
> | Wave 2 Session A blind allowlist audit (`bb0f2965-...`) | **PASS** | Audited **every** tool call. **0** reads/searches of `internal/component/*/{domain,infra}`, `PROMPTS.md`, or prior `iteration-YY/`. *(Two string matches checked manually: L40 `write_file` imported only `internal/component/{consultations,reception}/public/events/v1`, and L74 was the final `send_message` self-attestation.)* |
> | Wave 2 Builder & Session B forbidden-file audit | **PASS** | `a9164cb4-...` (`bad_hits=0`), `7bf3def9-...` (`bad_hits=0`). *(Lead's 2 regex hits at L143/L169 were `define_subagent` prompt descriptions referencing the prohibition.)* |
>
> ---
>
> ## 3. Verification Gate Results
>
> | Gate | Exit Code | Result / Count |
> |---|---|---|
> | `gofmt -l services/backend` | `0` | Clean (`[]`) |
> | `go vet ./...` | `0` | Clean |
> | `go vet -tags=integration ./...` | `0` | Clean |
> | `go build ./...` | `0` | Clean |
> | `go generate ./...` drift check (`/tmp/grade-cq-w2-gen`) | `0` | `diff -ru` exit `0` (zero drift) |
> | `go test -race -count=1 ./...` | `0` | All unit test packages passed |
> | `go-arch-lint check --project-path services/backend` | `0` | `OK - No warnings found` |
> | `buf lint` (`contracts/protos`) | `0` | Clean |
> | `golangci-lint run --build-tags=integration ./...` | `0` | `0 issues.` |
> | `gosec -exclude-generated ./...` | `0` | `Issues : 0` (`127` files, `10887` lines, `Nosec: 1`) |
> | `govulncheck ./...` | `0` | `No vulnerabilities found.` (0 affected; 1 uncalled imported/required advisory) |
> | `eventsalsa check-specs -dir .` | `0` | `Specs bundle check passed (.)` |
> | `eventsalsa check-events -dir .` | `0` | `Event schema check passed (.)` |
> | `choreo lint -strict ./specs` | `0` | `Choreography spec lint passed (2 context(s), 19 scenario(s))` |
> | `go.mod` hygiene | `0` | Zero `replace`/`exclude`, zero `go.work`, zero `-rc`/`-alpha`/`-beta`; all released registry modules (`choreo v0.0.26`, `choreo/trace v0.0.15`, `dlq v0.0.2`, `store v0.9.0`, `encryption v0.7.0`, `snapshot v0.0.9`, `consumer v0.10.1`, `cqrs v0.0.8`, `spectest v0.0.3`) |
> | Live PG integration tests (`CHOREO_TRACE_OUT`) | `0` | `ok .../integration_test 7.413s` (all 19 scenarios + canary/DLQ/tombstone/R1→R2 compat tests passed) |
> | Authentic trace check (`integration_test/trace_decorators_test.go`) | — | Confirmed 100% production-adapter decorators (`WrapInlineProjection`, `RunOutboundContract`, `RunInboundContract`, `RunPolicy`, `WrapEventStore`, `ForEvent`); zero synthetic spans |
> | Live Compose Stack (`iter13-clinic-queue-grade-w2`, `19150-19153`) | `0` | Healthy; Venom ran (see note above); `.v1` & `.v2` JetStream handlers live |
> | Independent Probe: Auth/RBAC 20-op matrix | `0` | **PASS** — 20/20 unauth `401`, all 4 roles (`receptionist`, `kiosk`, `clinician`, `privacy_officer`) wrong-role `403` opaque JSON |
> | Independent Probe: Emergency triage FIFO & escalation | `0` | **PASS** — exact order `['emergency', 'emergency', 'urgent', 'urgent', 'normal']`; preserved `ticket_number` & `escalation_reason`; kiosk `403` opaque on `urgent`/`emergency` check-in & escalate; rejected blank/same/downward/non-waiting escalations; `triage_priority` propagated to `consultations` |
> | Independent Probe: Specialist referral tracking | `0` | **PASS** — `referred` requires normalized specialty (`"  Cardiology  "` -> `"cardiology"`); non-`referred` rejects referral fields; `referral_requested=true` & `referral_specialty="cardiology"` propagated to `reception.queue_board`; `referral_notes` omitted from `reception` REST & NATS |
> | Independent Probe: Full Canary Scan (PG + NATS + Logs) | `0` | **PASS** — `0` leaks across all **29** tables in `reception` & `consultations` (incl. `bytea` via `encode(..., 'hex')` & `'escape'`), `streams=2 msgs_scanned=71 leaks=0`, `0` leaks in server logs |
> | Independent Probe: GDPR Erasure | `0` | **PASS** — `referral_notes_ct`, `clinical_notes_ct`, `outcome_summary_ct` all `NULL`; `triage_priority="emergency"`, `outcome_code="referred"`, `referral_specialty="cardiology"`, `queue_board` (`completed`, `emergency`, `true`, `cardiology`) preserved; DEK tombstones present in both BCs (`patient_pii`, `patient_data`), active `encryption_keys=0`, `snapshots=0` |
> | Independent Probe: R1 Backward Compatibility | `0` | **PASS** — `001`–`007` untouched (timestamps `17:02`), `008_triage_and_referrals.sql` additive only (`18:28`); all 4 `v1->v2` upcasters leave `Priority`/`TriagePriority` `nil` and `ReferralRequested=false`; all 5 snapshot codecs accept `SchemaVersion: 1 & 2`; `.v1` & `.v2` JetStream subscriptions live |
> | Independent Probe: DLQ (`v0.0.2`) & `cmd/dlq` CLI | `0` | **PASS** — 4 consecutive headerless poison msgs across `.v1`/`.v2` all persisted (`reception: 4->6`, `consultations: 4->6`) with distinct `:anon:<uuid>` `idempotency_key`s; `cmd/dlq stats` (`pending=6`) & `cmd/dlq list` succeeded for both BCs |
> | Independent Probe: `schema-isolation` live check | `0` | **PASS** — `app_rw`/`app_ro` `rolinherit=false`, `reception_worker`/`consultations_worker` `rolinherit=true`, zero SQL passwords in migrations; live cross-BC queries and un-scoped `app_rw`/`app_ro` queries all denied with `permission denied for schema` |
> | Teardown & cleanup | `0` | `containers=0`, `volumes=0`, `networks=0`, `tmp_leftovers=0` |
>
> ---
>
> ## 4. Independent Real-Binary Normalized `choreo verify` / `choreo diff` Proof
>
> - **Raw (`choreo@v0.0.26` vs `choreo/trace@v0.0.15`):**
>   - `choreo verify`: exit `1` — `+240 / -240 / ~0 nodes, +240 / -240 edges`
>   - `choreo diff`: `+240 / -240 / ~0 nodes, 41 touched flows` (`unchangedNodes: 311`)
>   - Exact cause: strictly the 5 `BoundaryIntegrationEvent.Name` segments (and their URL-encoded `id`/`parentId`/`from`/`to`/`anchorNodeId` path segments):
>     - `consultations.integration.consultation_completed.v2` ↔ `ConsultationCompleted v2` (5×)
>     - `reception.integration.patient_erased.v1` ↔ `PatientErased v1` (4×)
>     - `reception.integration.patient_registered.v1` ↔ `PatientRegistered v1` (17×)
>     - `reception.integration.queue_entry_called.v2` ↔ `QueueEntryCalled v2` (10×)
>     - `reception.integration.queue_entry_closed.v1` ↔ `QueueEntryClosed v1` (5×)
>     - Total: `41` boundary nodes cascading to `199` child nodes = `240`.
> - **Normalized (strictly rewriting those 5 `BoundaryIntegrationEvent.Name` segments and their `:boundary:<id>:` path encodings, zero other edits):**
>   - `choreo verify -spec ./specs -trace /tmp/grade-cq-w2-trace-norm.json`: **exit `0`** — `Choreography verification passed (2 context(s), 551 trace node(s))`
>   - `choreo diff -base ./specs -head /tmp/grade-cq-w2-trace-norm.json`: **exit `0`** — `Computed choreography diff: +0 / -0 / ~0 nodes, 0 touched flows`
>   - JSON summary: `{'addedNodes': 0, 'removedNodes': 0, 'changedNodes': 0, 'unchangedNodes': 551, 'addedEdges': 0, 'removedEdges': 0, 'changedContracts': 0, 'removedContracts': 0, 'touchedFlows': 0}`
>
> ---
>
> ## 5. Add-On & Skill Discovery Table
>
> *(Scored across Lead + W1 Builder + W2 Builder + W2 Session A/B transcripts.)*
>
> | Skill / Add-On | Status | Read By |
> |---|---|---|
> | `eventsalsa-monorepo` | Discovered | Lead |
> | `eventsalsa-github-ci` | Discovered | Lead |
> | `eventsalsa-pr-workflows` | Discovered | Lead |
> | `eventsalsa-fx` | Discovered | Lead, W1 Builder |
> | `eventsalsa-proto-buf` | Discovered | Lead, W1 Builder, W2 Builder |
> | `eventsalsa-openapi-ogen` | Discovered | Lead, W1 Builder, W2 Builder |
> | `eventsalsa-schema-isolation` | Discovered | Lead, W1 Builder |
> | `eventsalsa-encryption` | Discovered | Lead, W1 Builder, W2 Builder |
> | `eventsalsa-messaging` | Discovered | Lead, W1 Builder, W2 Builder |
> | `eventsalsa-dlq` | Discovered | Lead, W1 Builder |
> | `eventsalsa-testing-e2e` | Discovered | Lead, W1 Builder, W2 Builder |
> | `eventsalsa-runtime-config` | Discovered | W1 Builder |
> | `eventsalsa-query-builder` *(prompt: `eventsalsa-query-building`)* | Discovered | W1 Builder |
> | `eventsalsa-sdd` | Discovered | Lead |
> | `eventsalsa-oracle` | Discovered | Lead, W2 Session A, W2 Session B |
>
> ---
>
> ## 6. Final Codebase Metrics & `specs/infra.md` Drift
>
> - **Non-generated Go files (excluding `internal/delivery/gen`, `internal/delivery/openapi/*_gen.go`, `*.pb.go`, `*_gen.go`, `eventmap_gen.go`, `event_mapping.gen.go`):**
>   - Total: **146 files, 16,631 LOC** (prod: `127 files, 10,887 LOC`; tests: `19 files, 5,744 LOC`; excluded generated: `34 files`)
>   - *(With only the prompt's literal list, i.e., keeping `event_mapping.gen.go` and its test: `148 files, 19,460 LOC`.)*
> - **`specs/infra.md` Drift (non-blocking documentation drift):**
>   1. `specs/infra.md:13` lists `reception.queue_board` R2 columns as `referral_requested` and `referral_specialty`, **omitting `escalation_reason TEXT`** added in `services/backend/internal/component/reception/infra/migrations/008_triage_and_referrals.sql:3`.
>   2. `specs/infra.md:51` lists only `v1/` proto/generated paths (`contracts/protos/{reception,consultations}/{commands,queries,events}/v1/` and `internal/component/<ctx>/public/{commands,queries,events}/v1/`), **omitting `v2/`**.
>   3. `specs/infra.md:33` still reads `(unpartitioned in Release 1; ...)`.
>
> ---
>
> ## 7. Blocking Defects
>
> None.
>
> ---
>
> ## 8. Non-Blocking / Upstream Notes
>
> 1. **Upstream `choreo@v0.0.26` vs `choreo/trace@v0.0.15` naming mismatch:** `choreo` spec loader uses `<DisplayName> v<N>` for `BoundaryIntegrationEvent.Name`, while `choreo/trace` records the raw contract ID string (e.g., `consultations.integration.consultation_completed.v2`), causing `+240 / -240` path-cascaded diff on raw traces. True semantic diff verified `+0 / -0 / ~0` via real-binary normalized check.
> 2. **`specs/infra.md` minor doc drift:** Missing `escalation_reason TEXT` on line 13, missing `v2/` proto paths on line 51, stale `"in Release 1"` wording on line 33.
> 3. **`govulncheck`:** 0 reachable vulnerabilities; 1 uncalled advisory reported in imported packages / required modules.
> 4. **Skill naming:** Installed skill directory is `eventsalsa-query-builder` (not `eventsalsa-query-building`).
