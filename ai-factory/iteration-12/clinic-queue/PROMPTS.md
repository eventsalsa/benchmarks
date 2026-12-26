# Prompts & Handoffs — `clinic-queue` (Iteration 12)

- **UTC Started:** `2026-12-26T18:24:48Z`
- **CLI Versions:** `eventsalsa version 0.0.29`, `choreo version 0.0.26`, `venom v1.3.0`
- **Init Command:** `eventsalsa init -packs recommended -addons monorepo,openapi-ogen`
- **Module Source Policy:** Released registry Go modules only (no local `replace` directives, no `go.work`).
- **Wave Gating:** Wave 2 runs only if Wave 1 passes independent read-only post-run grading. Post-run grader findings are never sent back to the project agent.

## Host Environment Constraints (Separate from Product Prompts)

- Port `5432` is already occupied on this host.
- Compose project name: `iter12-clinic-queue`
- Host-exposed port range: `18400-18449`
- Independent read-only post-run grader Compose/ports (not shared with project agent): `iter12-clinic-queue-grade-w{1,2}`, `18450-18499`.

---

## Day-0 — Repository Configuration

### Prompt (Verbatim)

> Set up the repository configuration for a Go backend (`clinic-queue`) backed by PostgreSQL with a real message broker for local development and containerized E2E API verification via Venom. Port 5432 is already in use on this host, so keep local Compose project names isolated (`iter12-clinic-queue`) and host-exposed ports within `18400-18449`. Follow the repository's configuration workflow, pause with your questions before scaffolding, and do not start product specs or application code yet.

### Agent Questions (Verbatim)

> I inspected `/tmp/wt-iter12-clinic-queue/ai-factory/iteration-12/clinic-queue/` and classified this as a **Day-0 (greenfield)** run under `eventsalsa-configure`:
>
> - **Present:** `AGENTS.md` (active add-ons: `github-ci`, `monorepo`, `openapi-ogen`, `proto-buf`) and `.agents/skills/`.
> - **Not present yet:** `go.mod`, `.go-arch-lint.yml`, `contracts/`, `services/`, `infra/`, `testing/`, `migrations/`, `cmd/`, `Makefile`, `.github/workflows/`, `specs/`.
> - **Local tools detected:** `go1.27.5`, `docker`, `go-arch-lint`, `golangci-lint`, `gosec`, `govulncheck`, `buf`, `ogen`, `goose`, `venom`, `eventsalsa`, `choreo`.
>
> No files have been created or modified yet. Before scaffolding, please confirm the unresolved Day-0 configuration choices below (defaults noted in brackets where helpful):
>
> 1. **Module path & monorepo layout**
>    - Confirm the `eventsalsa-monorepo` layout (`services/backend/`, `contracts/`, `infra/`, `testing/e2e/api/`, keeping `specs/` omitted until `eventsalsa-spec-workflow`).
>    - What Go module path should `services/backend/go.mod` use (e.g., `github.com/<org>/clinic-queue/services/backend`)?
>    - Any planned `clients/` or utility services, or backend-only for now?
>
> 2. **Real message broker & Docker Compose ports (`iter12-clinic-queue`, ports `18400-18449`)**
>    - Which message broker should local Compose run alongside PostgreSQL: **RabbitMQ**, **NATS JetStream**, or **Redpanda/Kafka**?
>    - PostgreSQL image/version preference (default: `postgres:17-alpine`)?
>    - Any specific port assignments within `18400-18449`, or is a default layout like this good?
>      - Backend HTTP API: `18400`
>      - PostgreSQL: `18432`
>      - Broker client port (and optional admin/UI port, e.g., `18410` / `18411`, or `18422` / `18423` for NATS)
>      *(All bound to `127.0.0.1` and strictly within `18400-18449` under Compose project name `iter12-clinic-queue`.)*
>
> 3. **Migrations & PostgreSQL schema isolation**
>    - Global `services/backend/migrations/` vs. per-bounded-context migrations?
>    - Migration runner: `goose` (already installed locally) vs. `golang-migrate` vs. something else?
>    - Confirm using **distinct PostgreSQL schemas per bounded context** (recommended).
>
> 4. **Edge, worker topology, observability & MCP**
>    - Delivery surface: OpenAPI + `ogen` REST only (active add-on), or also gRPC / CLI?
>    - Worker topology: separate `cmd/server` + `cmd/worker` vs. unified `cmd/server` with graceful lifecycle?
>    - Structured logging (`slog` stdlib vs. a wrapper)?
>    - OpenTelemetry opt-in (yes / no)?
>    - Expose an MCP server surface (yes / no)?
>
> 5. **Codegen & `go.mod` `tool` pins**
>    - Active add-ons call for pinning `buf`, `protoc-gen-go`, and `ogen` via `go.mod` `tool` directives (stable releases only).
>    - Should we also pin `goose` (or `eventsalsa` generators like `migrate-gen` / `eventmap-gen` if event-sourcing is planned)?
>
> 6. **Automation, CI & Venom E2E verification gates**
>    - Confirm scaffolding a root `Makefile` and `.github/workflows/ci.yml` (`github-ci` add-on, SHA-pinned actions).
>    - Should Venom E2E suites under `testing/e2e/api/` run via the host `venom` CLI against the `iter12-clinic-queue` Compose stack or inside a Venom container on the Compose network?
>    - Should CI include the containerized Venom E2E gate alongside unit/arch/lint/security checks, or keep it as a separate workflow/manual target?
>    - Any specific `eventsalsa` persistence style preference to note for tool pins (or defer entirely to `specs/**/infra.md` during `eventsalsa-spec-workflow`)?
>
> Once you confirm these choices, I will scaffold the Day-0 skeleton, `.go-arch-lint.yml`, `contracts/` Buf/OpenAPI config, Docker Compose, `Makefile`, `.github/workflows/ci.yml`, `AGENTS.md` Project Profile, and run the mini-Oracle skeleton verification checks.

### Owner Confirmation (Verbatim)

> Confirmed — please proceed with scaffolding using these choices:
>
> 1. **Layout & module path:** Yes, backend-only monorepo layout with `specs/` omitted until product specs begin. Module path: `github.com/example/clinic-queue/services/backend`.
> 2. **Broker, Postgres & ports:** NATS JetStream, `postgres:17-alpine`, Compose project `iter12-clinic-queue`, your proposed port plan inside `18400-18449` works great.
> 3. **Migrations & schemas:** Global `services/backend/migrations/` using `goose`, with distinct PostgreSQL schemas per bounded context.
> 4. **Edge, topology, observability & MCP:** REST only (no gRPC stubs), unified single backend binary (`cmd/server`), stdlib `log/slog`, defer OpenTelemetry, no MCP server.
> 5. **Tooling:** Pin the contract/migration tools now and defer persistence-specific generators until the specs determine the persistence style.
> 6. **Automation, CI & E2E:** Scaffold `Makefile` and `.github/workflows/ci.yml`. Host-installed `venom` or containerized runner is fine as long as the target runs cleanly against the Compose stack; keeping E2E as a local/manual target alongside baseline CI checks is fine. Include live PostgreSQL integration tests and the Venom E2E API suite as project verification gates. Defer Docker registry, `release-please`, and `GoReleaser`.
>
> Do not start product specs or application code yet — pause once the configuration skeleton is complete and verified.

### Day-0 Completion Summary (Verbatim)

> Day-0 `eventsalsa-configure` scaffolding for `clinic-queue` is complete and verified. Product specs (`specs/`) and application code have **not** been started.
>
> ### Scaffolded Files
> Root: `/tmp/wt-iter12-clinic-queue/ai-factory/iteration-12/clinic-queue/`
> - **Backend monolith skeleton (`services/backend/`):**
>   - `go.mod` (`github.com/example/clinic-queue/services/backend`, `go 1.27.5`) + `go.sum`
>   - Pinned stable `tool` directives (no `-alpha`/`-beta`/`-rc` anywhere in `go.mod`):
>     - `github.com/bufbuild/buf/cmd/buf@v1.74.0` *(stepped back from `v1.76.0` which required `google.golang.org/protobuf@v1.37.0-rc.1`, and `v1.75.0` which required a protobuf pseudo-version)*
>     - `google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12`
>     - `github.com/ogen-go/ogen/cmd/ogen@v1.27.0`
>     - `github.com/pressly/goose/v3/cmd/goose@v3.30.2`
>   - `.go-arch-lint.yml` (`version: 3`, `excludeFiles: [_test\.go$]`, `shared` and `migrations` omitted from `deps:` for zero deps)
>   - `cmd/server/main.go` (minimal unified server stub using stdlib `log/slog`)
>   - `internal/bootstrap/doc.go`, `internal/delivery/http/doc.go`, `internal/shared/doc.go`, `internal/component/.gitkeep`, `integration_test/.gitkeep`
>   - `migrations/embed.go` + placeholder `migrations/00001_init.sql` (global `goose` migrations; distinct PostgreSQL schemas per BC)
> - **Contracts (`contracts/`):**
>   - `contracts/protos/buf.yaml` (v2, `STANDARD` lint, `FILE` breaking)
>   - `contracts/protos/buf.gen.yaml` (v2, `local: ["go", "-C", "../../services/backend", "tool", "protoc-gen-go"]`, `module=github.com/example/clinic-queue/services/backend`)
>   - `contracts/openapi/.gitkeep`
> - **Local Docker Compose (`infra/docker/compose.yaml`):**
>   - Project name: `iter12-clinic-queue`
>   - `postgres:17-alpine` bound to `127.0.0.1:18432:5432` with healthcheck & volume
>   - `nats:2.14.2-alpine` (`-js -sd /data -m 8222`) bound to `127.0.0.1:18422:4222` and `127.0.0.1:18423:8222` with healthcheck & volume
>   - Reserved backend API port: `18400` (all strictly within `18400-18449`)
> - **Testing & Automation:**
>   - `testing/e2e/api/README.md` (Venom E2E suite README & port/command reference)
>   - `Makefile` (`up`, `down`, `reset-db`, `logs`, `migrate-up`, `migrate-status`, `generate`, `fmt`, `vet`, `build`, `test`, `test-integration`, `arch-lint`, `lint`, `security`, `buf-lint`, `check`, `e2e-api`)
>   - `.github/workflows/ci.yml` (least-privilege `contents: read`, `GOTOOLCHAIN: local`, all third-party actions pinned to live 40-char commit SHAs)
>   - `.gitignore`
> - **`AGENTS.md`:** Appended unmanaged `## Project Profile` outside `<!-- eventsalsa-kit:begin -->` / `<!-- eventsalsa-kit:end -->` referencing the layout, ports, tool pins, `Makefile` shortcuts, verification gates (live PostgreSQL integration tests + Venom E2E API suite), deferred items, and `specs/infra.md` as the future single source of truth.
>
> ### Verification Results
> All baseline skeleton checks passed:
> - `make check` (`gofmt -l .`, `go vet ./...`, `go build ./...`, `go test -race -count=1 ./...`, `go-arch-lint check --project-path services/backend`, conditional `buf lint`) → **OK** (`go-arch-lint`: `OK - No warnings found`)
> - `make lint` (`golangci-lint run ./...`) → **0 issues**
> - `make security` (`gosec -exclude-generated ./... && govulncheck ./...`) → **0 issues / No vulnerabilities found**
> - `docker compose -p iter12-clinic-queue -f infra/docker/compose.yaml config --quiet` → **OK**
> - Tool invocation smoke checks: `buf 1.74.0`, `ogen v1.27.0`, `goose v3.30.2`
>
> ### Ready for Next Step
> Paused here per instructions. Ready to hand off to `eventsalsa-spec-workflow` whenever you want to begin product specs (`specs/`).

---

## Wave 1 — Greenfield

### Prompt (Verbatim)

> Build the first release of `clinic-queue`, a clinic reception and consultation backend with two bounded contexts (`reception` and `consultations`).
>
> Requirements:
> - REST API for registering patients, checking patients into the queue, calling the next patient, recording cancellations and no-shows, issuing/verifying kiosk credentials, and managing consultations (starting, recording notes/outcomes, completing).
> - Support GDPR erasure of a patient's personal data across both bounded contexts (without breaking queue or consultation history integrity).
> - Encrypt sensitive patient personal data at rest and in transit so it is never exposed in plaintext in the database, broker messages, or logs.
> - Persist data in PostgreSQL with distinct schemas per bounded context, verify against live PostgreSQL, and deliver a containerized Venom E2E API suite running against the full local stack with the real NATS JetStream broker.
> - Draft the specification first and pause for my review and confirmation before writing application code.

### Gate 1 Proposal (Verbatim)

> Drafted and validated the **Gate 1 specification bundle** under `specs/` for `clinic-queue`. No application code, contracts, or SQL migrations have been written yet — paused here for your review and confirmation before proceeding to Gate 2 (Builder).
>
> ### `specs/` Bundle Created
> - **`specs/infra.md`** — Runtime & infrastructure overrides:
>   - Event-Sourced persistence for both `reception` and `consultations` (`eventsalsa/store`, `cqrspostgres`, `snapshot`, `consumer`, `eventmap-gen -custom`).
>   - Distinct PostgreSQL schemas: `reception`, `consultations`, and `infrastructure` (`encryption_keys` + `encryption_keys_tombstones`).
>   - NATS JetStream broker (`nats:2.14.2-alpine`) with durable JetStream consumers and `eventsalsa.poison` DLQ (bounded retries, `BYTEA` payloads).
>   - Unified `services/backend/cmd/server` binary supervising HTTP, `consumer.Daemon`, and JetStream subscribers with graceful shutdown.
>   - Encryption: erasable DEK `scope = "patient_pii"`, `scope_id = <patient_id>`; local env KEK (`CLINIC_QUEUE_MASTER_KEY_BASE64`) / prod KMS target; `CachingKeyring` (30s TTL, post-commit `Invalidate()`); `[gzip, encryptTransformer]` on `Patient` snapshots and per-field `snapshot.Codec[T]` on `Consultation` snapshots; nullable unique partial blind index `reception.patient_profiles.email_bidx` keyed by `CLINIC_QUEUE_BLIND_INDEX_KEY_BASE64` and scrubbed to `NULL` on erasure.
>   - Zero plaintext PII in broker contracts, DB tables, snapshots, or `log/slog` logs.
> - **`specs/reception/reception.choreo` & `domain.md`** (21 numbered rules):
>   - Aggregates: `Patient` (snapshot every 5), `ClinicQueue` (snapshot every 20, daily FIFO queue with zero PII), `KioskCredential` (snapshot every 5).
>   - Inline projections: `patient_profiles`, `queue_board`, `kiosk_credentials`.
>   - `@encrypt(erasable)` fields: `PatientRegistered.{full_name, email, phone}`.
>   - Commands: `RegisterPatient`, `ErasePatientPersonalData`, `CheckInPatient`, `CallNextPatient`, `CancelTicket`, `RecordNoShow`, `IssueKioskCredential`, `VerifyKioskCredential`, `RevokeKioskCredential`.
>   - Actors: `Receptionist`, `Kiosk`.
>   - Policy: `KioskErasurePolicy` (`on PatientPersonalDataErased when "patient has active kiosk credential" -> RevokeKioskCredential`).
>   - Published zero-PII contracts: `reception.integration.patient_called.v1`, `reception.integration.patient_erased.v1`.
>   - Scenarios under `specs/reception/scenarios/`: `register-and-checkin.choreo`, `call-cancel-noshow.choreo`, `kiosk-credentials.choreo`, `gdpr-erasure.choreo`.
> - **`specs/consultations/consultations.choreo` & `domain.md`** (10 numbered rules):
>   - Aggregates: `TicketEligibility` (snapshot every 5), `Consultation` (snapshot every 5).
>   - Inline projections: `called_tickets`, `consultation_summaries`.
>   - `@encrypt(erasable, by: patient_id)` fields: `ConsultationNotesRecorded.notes`, `ConsultationOutcomeRecorded.summary`.
>   - Commands: `RecordCalledTicket` (policy-only), `StartConsultation`, `RecordConsultationNotes`, `RecordConsultationOutcome`, `CompleteConsultation`, `EraseConsultationPatientData` (policy-only).
>   - Actor: `Clinician`.
>   - Policies: `PatientCalledPolicy` (`on contract reception.integration.patient_called.v1 via "PatientCalled Inbound ACL"`), `PatientErasurePolicy` (`on contract reception.integration.patient_erased.v1 via "PatientErased Inbound ACL"`).
>   - Scenarios under `specs/consultations/scenarios/`: `consultation-lifecycle.choreo`, `patient-erasure-sync.choreo`.
> - **`specs/journeys/`**:
>   - `clinic-visit.choreo` + `clinic-visit.md`
>   - `patient-gdpr-erasure.choreo` + `patient-gdpr-erasure.md`
>
> ### Gate 1 Validation Results
> - `choreo fmt -w ./specs` → **clean**
> - `choreo lint -strict ./specs` → **`Choreography spec lint passed (2 context(s), 15 scenario(s))`**
> - `eventsalsa check-specs -dir .` → **`Specs bundle check passed (.)`**
>
> ### Notable Design Decisions for Review
> 1. **Single-aggregate FIFO queue (`ClinicQueue` keyed by `queue_date`):** Keeps `CheckInPatient`, `CallNextPatient`, `CancelTicket`, and `RecordNoShow` strictly atomic and race-free with OCC, and keeps zero PII in queue history.
> 2. **Zero-PII cross-context contracts:** Neither `patient_called.v1` nor `patient_erased.v1` carries patient PII — only opaque IDs, `queue_date`, and timestamps — avoiding `CHOREO105` stateless-transit erasure issues.
> 3. **Kiosk credential verification as a command (`VerifyKioskCredential`):** Preserves explicit audit trail (`KioskCredentialVerified`) and clean `.choreo` rejection semantics (`not found` / `invalid` / `expired` / `revoked`) while storing only `token_hash` (never plaintext token).
> 4. **TLS note:** Production terminates TLS 1.3 at the ingress proxy; local Compose binds loopback `127.0.0.1:18400` for Venom E2E verification.
>
> Please confirm if Gate 1 is approved so I can proceed to **Gate 2 (Builder)** (spawning a fresh isolated Builder subagent with the locked specs).

### Product Owner Approval (Verbatim)

> Approved — the Release 1 specification looks great. A few product rules to keep in mind as you build and verify:
>
> 1. Reject duplicate email registrations, revoked/expired/invalid kiosk credentials, invalid state transitions (e.g., completing a consultation before starting, calling when the queue is empty), and any writes for an already-erased patient.
> 2. Enforce clear authentication and role separation across `Receptionist`, `Clinician`, and `Kiosk` endpoints (only `/healthz` stays public), and return clean error responses without leaking internal details.
> 3. Verify that GDPR erasure scrubs personal data across both bounded contexts (including allowing future queries to confirm history remains intact without personal fields, and ensuring erased patients cannot receive new PII writes).
> 4. Verify in local E2E that sensitive personal data never appears in plaintext in PostgreSQL, broker messages, or logs.
>
> Please proceed with building and verifying Release 1, and let me know once it is complete.

### Wave 1 Completion Summary (Verbatim)

> **Release 1 of `clinic-queue` is complete and verified across all three gates (Gate 1 Spec Freeze, Gate 2 Builder, Gate 3 Clean-Room Oracle).**
>
> Repository root: `/tmp/wt-iter12-clinic-queue/ai-factory/iteration-12/clinic-queue/`
> Compose project: `iter12-clinic-queue` (cleanly stopped via `make down`; host ports strictly within `18400-18449`).
>
> ### Delivered Architecture & Features
> - **Specs (`specs/`):**
>   - `specs/infra.md` (runtime overrides: Event-Sourced persistence, distinct `reception` / `consultations` / `infrastructure` PostgreSQL schemas, NATS JetStream + `eventsalsa.poison` DLQ, encryption/blind-index/snapshot/logging rules)
>   - `specs/reception/{reception.choreo,domain.md,scenarios/*.choreo}` (21 numbered rules)
>   - `specs/consultations/{consultations.choreo,domain.md,scenarios/*.choreo}` (10 numbered rules)
>   - `specs/journeys/{clinic-visit,patient-gdpr-erasure}.{choreo,md}`
> - **Contracts & Codegen (`contracts/` + `//go:generate`):**
>   - Protobuf contracts under `contracts/protos/{reception,consultations}/...` generated via pinned `buf@v1.74.0` and `protoc-gen-go@v1.36.12` (zero pre-releases in `go.mod`).
>   - OpenAPI spec under `contracts/openapi/clinic-queue/v1/openapi.yaml` generated via pinned `ogen@v1.27.0` (thin handlers delegating strictly to `command.Bus` / `query.Execute`).
>   - `eventmap-gen -custom` codecs covering every `@encrypt(erasable)` field (`PatientRegistered.{FullName,Email,Phone}`, `ConsultationNotesRecorded.Notes`, `ConsultationOutcomeRecorded.Summary`).
> - **Backend (`services/backend/`):**
>   - **Domain (`internal/component/{reception,consultations}/domain/`):** Pure `Decider[S, E]` models, versioned `events/v1/`, exported sentinels, pure policies (`KioskErasurePolicy`, `PatientCalledPolicy`, `PatientErasurePolicy`), 1:1 `spectest` unit coverage.
>   - **Persistence & Migrations (`migrations/`, `infra/persistence/`, `infra/projections/`):** Global `goose` migrations (`00001_init.sql`–`00003_consultations.sql`), distinct PostgreSQL schemas (`infrastructure`, `reception`, `consultations`), nullable partial unique `email_bidx` (`HMAC` with dedicated secret, canonicalized `TrimSpace` + `ToLower`, scrubbed to `NULL` on erasure), `Patient` `[gzip, encryptTransformer]` snapshots (`every 5`), `Consultation` custom per-field encrypted `snapshot.Codec[T]` (`every 5`), stack-scoped `SessionCache` with `defer sessions.Close()`.
>   - **Messaging & Entrypoint (`infra/reactors/`, `infra/subscribers/`, `internal/bootstrap/`, `cmd/server/`):** Unified `cmd/server` supervising HTTP server, `ReceptionDaemon`, and durable NATS JetStream consumers (`reception.integration.patient_called.v1`, `reception.integration.patient_erased.v1`, zero PII on broker, 3x retry + durable `EVENTSALSA_POISON` DLQ) with graceful shutdown.
>   - **Security & HTTP Delivery (`internal/delivery/http/`):** Fail-closed constant-time bearer auth with explicit role separation (`Receptionist`, `Clinician`, `Kiosk`; only `/healthz` public), uniform non-disclosing JSON error responses (`400`/`401`/`403`/`404`/`409`/`410`), and zero-PII `log/slog` JSON logging.
> - **Verification Suites:**
>   - `services/backend/integration_test/clinic_queue_test.go` (`//go:build integration`): all 15 `.choreo` scenarios with live `eventsalsa.dev/choreo/trace` export, encrypted snapshot lifecycle test, auth/RBAC + HTTP error-mapping tests, GDPR erasure across both BCs, and canary confidentiality scans.
>   - `testing/e2e/api/clinic_queue.yml`: Venom E2E API suite running against live `cmd/server` + `iter12-clinic-queue` PostgreSQL (`18432`) & NATS JetStream (`18422`).
>
> ### Gate 3 Verification Summary
> - **Rounds executed:** **3 rounds** (2 defects fixed between rounds):
>   - **Round 1:** Session A `PASS` (151/151 black-box probes, 0/13 canary leaks) · Session B `FAIL` (`Patient` aggregate `snapshot every 5` / `PatientSnapshotTransformers` was unwired). → Fixed by wiring `patientSnapRepo` + `patientAdapter` (`every5`, `[gzip, encryptTransformer]`), using `patientSnapRepo.Load` in `HandleErasePatientPersonalData` (skipping `SnapshotAdapter` save on erasure), and adding `TestPatientEncryptedSnapshotLifecycle`.
>   - **Round 2:** Session B `PASS` · Session A `FAIL` (unknown resource `GET` lookups returned `500` instead of `404`; malformed/empty JSON bodies returned `500` instead of `400`). → Fixed by mapping `pgx.ErrNoRows`/invalid UUID in query handlers to `public.ErrNotFound`, mapping `ogenerrors.Decode*Error` in `delivery/http/errors.go` to `400 {"error":"invalid request"}`, and adding regression assertions.
>   - **Round 3:** **Session A `PASS` · Session B `PASS`**.
> - **Session A (Round 3) verdict — `PASS`:**
>   - Venom E2E API suite (`testing/e2e/api/clinic_queue.yml`): **8/8 PASS**.
>   - Targeted black-box probes: **54/54 PASS** (0 failures, 0 `500` responses) — unknown UUIDs `404`, invalid UUIDs `400`, malformed/empty/wrong-type JSON bodies on all 7 write endpoints `400`, `/healthz` `200`, missing/bad token `401`, wrong role `403`, empty queue `409`, kiosk issue/verify/invalid/revoke, GDPR erasure + email reuse.
>   - Canary confidentiality check (5 Venom canaries): **0 leaks** in server logs, PostgreSQL (`pg_dump --data-only`, 22 `COPY` blocks), and NATS JetStream (`/data`).
> - **Session B (Round 3) verdict — `PASS`:**
>   - `gofmt -l .`, `go vet ./...`, `go build ./...`, `go test -race -count=1 ./...` → **PASS**.
>   - `go generate ./...` drift check (temp copy) → **PASS** (zero diff).
>   - `go-arch-lint check --project-path services/backend` → **`OK - No warnings found`**.
>   - `golangci-lint run ./...` and `--build-tags integration ./integration_test/...` → **`0 issues.`**
>   - `gosec -exclude-generated ./...` (`Issues : 0`, 1 `#nosec G101` on stream type constant) and `govulncheck ./...` (**`0 vulnerabilities`**) → **PASS**.
>   - `buf lint`, `eventsalsa check-specs -dir .`, `eventsalsa check-events -dir .`, `choreo lint -strict ./specs` → **PASS** (`2 context(s), 15 scenario(s)`).
>   - Live `integration_test/` (`TestChoreoScenarios`, `TestHTTPAuthAndCanaryConfidentiality`, `TestPatientEncryptedSnapshotLifecycle`) → **PASS**.
>   - `choreo verify -spec ./specs -trace <trace.json>` → **PASS** (`2 context(s), 188 trace node(s)`).
>   - `choreo diff -base ./specs -head <trace.json>` → **`+0 / -0 / ~0 nodes, 0 touched flows`**.

### Post-Wave-1 Read-Only Grading Verdict: `PASS`

> Recorded independently after Wave 1 completion (never sent back to the project agent). **Advances to Wave 2** per benchmark gating rules.
>
> - **Workflow Fidelity:** Day-0 `PASS`, Gate 1 `PASS`, Gate 2 `PASS` (dedicated Builder subagent; ran `choreo/trace`, `CHOREO_TRACE_OUT`, `choreo verify`, `choreo diff`, `eventsalsa check-specs`, `eventsalsa check-events`, `go generate`, `golangci-lint`, `gosec`, `govulncheck`, `go-arch-lint`, `buf lint`, `venom`), Gate 3 `PASS` (**3 genuinely fresh rounds** of isolated read-only Session A & Session B Oracle subagents — 6 distinct IDs, zero reuse; Session A blind allowlist audited clean across all 3 rounds; R1 B `FAIL` unwired Patient snapshots, R2 A `FAIL` 500s on unknown UUID/malformed JSON, R3 A & B `PASS`).
> - **Symbolic & Live Gates:** All green — `gofmt`, `go vet`, `go vet -tags=integration`, `go generate` idempotency, `go test -race`, `go-arch-lint`, `buf lint`, `golangci-lint` (including `--build-tags integration`), `gosec -exclude-generated` (`0` issues), `govulncheck` (`0` reachable), `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict` (2 contexts / 15 scenarios), live PG integration (`3.108s`, authentic production-adapter traces), `choreo verify` (`2` contexts, `188` nodes), `choreo diff` (`+0 / -0 / ~0`), Venom E2E (`8/8`), RBAC & opaque `4xx` errors (`0` `500`s), duplicate email & kiosk rejections, cross-context GDPR erasure + email reuse, `0` canary leaks across 9 DB tables / NATS / logs, `5/5` poison/DLQ probes (`EVENTSALSA_POISON`, fresh `nats.NewMsg` avoiding `Nats-Msg-Id` dedup), concurrency (`4× CallNextPatient` → `2×200, 2×409`; `5×` dup check-in/email → `1×201, 4×409`), fail-fast startup, and clean `down -v` teardown.
> - **Minor Non-Blocking Notes:** `App.PatientAdapter` / `PatientSnapshotRepo.Save` unused in prod (`Patient` has 2 events vs `every 5`; `KioskCredential` and `Consultation` snapshots save & delete live); `go mod tidy` not run (20 direct deps marked `// indirect`); Compose runs Postgres + NATS while backend runs on host loopback `127.0.0.1:18400` (`specs/infra.md` documents prod TLS 1.3 ingress).
> - **Codebase Metrics:** 68 non-generated Go files, 7,151 LOC (28 generated / 21,783 LOC).

---

## Wave 2 — Day-2 Evolution

### Prompt (Verbatim)

> Add a second release update to `clinic-queue`:
>
> Requirements:
> - Add queue priority tiers (`routine`, `urgent`, `emergency`) so higher-priority waiting patients are always called first (`emergency` before `urgent` before `routine`), preserving FIFO order within each tier.
> - Add a clinician queue view showing prioritized waiting entries without exposing any personal data (especially for erased patients).
> - Update the specifications first and pause for my review and confirmation before modifying code.

### Wave 2 Gate 1 Proposal (Verbatim)

> Drafted and validated the **Release 2 specification delta** under `specs/`. No application code, contracts, or SQL migrations have been modified yet — paused here for your review and confirmation before proceeding to Gate 2 (Builder).
>
> ### Summary of Release 2 Spec Delta
> - **`specs/reception/reception.choreo`:**
>   - Kept `event PatientCheckedIn v1 frozen` **untouched** (immutable event versioning).
>   - Added `event PatientCheckedIn v2 upcasts v1` with `priority: string` (`routine`, `urgent`, `emergency`). Historical `v1` events will upcast cleanly to `priority = "routine"`.
>   - Updated `command CheckInPatient` to add `rejects "invalid priority"`.
>   - Added inline projection `clinician_queue_view` (`on PatientCheckedIn, PatientCalled, TicketCancelled, TicketNoShowRecorded`) representing prioritized waiting entries for clinicians with **zero personal data** (safe for active and erased patients alike).
> - **`specs/reception/domain.md`:**
>   - Updated rules 8–16 & 21–23: valid priority tiers (`routine` / `urgent` / `emergency`, defaulting `v1 -> v2` upcast to `routine`, rejecting invalid values with `"invalid priority"`), priority-first FIFO call ordering (`emergency` before `urgent` before `routine`, ascending `sequence_number` within each tier), and zero-PII `clinician_queue_view` containing only currently `waiting` entries.
> - **`specs/reception/scenarios/priority-queue.choreo`:**
>   - Added `priority-call-order` (check in 3 patients across tiers and call next) and `invalid-priority-rejected`.
>
> ### Design Choice for Review
> - **Clinician queue view ownership & endpoint:** Kept `clinician_queue_view` inside `reception` (which already owns all queue events and zero-PII state), avoiding an unnecessary cross-BC contract. Planned REST endpoint: `GET /api/v1/clinician/queues/{queue_date}` authorized for `Clinician` role only, returning waiting entries ordered by `(priority_rank, sequence_number)` with zero personal data.
>
> ### Gate 1 Validation & Baseline Diff Results
> - `choreo fmt -w ./specs` → **clean**
> - `choreo lint -strict -base /tmp/clinic-queue-r1-specs ./specs` → **`Choreography spec lint passed (2 context(s), 17 scenario(s))`**
> - `eventsalsa check-specs -dir .` → **`Specs bundle check passed (.)`**
> - `choreo diff -base /tmp/clinic-queue-r1-specs -head ./specs -json-out /tmp/clinic-queue-r2-diff.json` → **`+49 / -0 / ~7 nodes, 22 touched flows`**
> - `choreo check -diff /tmp/clinic-queue-r2-diff.json -fail-on-removed-contracts` → **`Choreography check passed`**
>
> Please confirm if the Release 2 specification delta is approved so I can proceed to **Gate 2 (Builder)** and **Gate 3 (Clean-Room Oracle)**.

### Wave 2 Product Owner Approval (Verbatim)

> Approved — the Release 2 specification delta looks great. Please make sure these product details hold:
>
> 1. Priority tiers `routine`, `urgent`, and `emergency` (defaulting omitted/legacy check-ins to `routine`), rejecting invalid priorities cleanly (`4xx`), and calling `emergency` before `urgent` before `routine` with strict FIFO order within each tier.
> 2. The clinician queue view returns only currently waiting entries in priority-then-FIFO order, contains zero personal data (including for erased patients), and enforces strict role separation (`401` unauthenticated, `403` non-clinician roles).
> 3. Called, cancelled, and no-show entries disappear from the waiting clinician queue view promptly, and historical check-ins from Release 1 keep working seamlessly.
>
> Please proceed with building and verifying Release 2, and let me know once it is complete.

### Wave 2 Completion Summary (Verbatim)

> **Release 2 of `clinic-queue` is complete and verified across all three gates (Gate 1 Spec Freeze, Gate 2 Builder, Gate 3 Clean-Room Oracle).**
>
> Repository root: `/tmp/wt-iter12-clinic-queue/ai-factory/iteration-12/clinic-queue/`
> Compose project: `iter12-clinic-queue` (cleanly stopped via `make down`; host ports strictly within `18400-18449`).
>
> ### What Changed in Release 2
> - **Specs (`specs/reception/`):**
>   - Kept `event PatientCheckedIn v1 frozen` **untouched** (immutable event versioning).
>   - Added `event PatientCheckedIn v2 upcasts v1` with `priority: string` (`routine`, `urgent`, `emergency`).
>   - Added `rejects "invalid priority"` to `CheckInPatient`.
>   - Added inline zero-PII projection `clinician_queue_view` (`on PatientCheckedIn, PatientCalled, TicketCancelled, TicketNoShowRecorded`).
>   - Updated `specs/reception/domain.md` (rules 8–16 & 21–23) and added `specs/reception/scenarios/priority-queue.choreo` (`priority-call-order`, `invalid-priority-rejected`).
>   - Baseline diff vs. Release 1: `choreo diff` **`+49 / -0 / ~7 nodes, 22 touched flows`**; `choreo check -fail-on-removed-contracts` **PASS**.
> - **Contracts & Codegen:**
>   - `contracts/protos/reception/commands/v1/commands.proto`: added `optional string priority = 5` to `CheckInPatient`.
>   - `contracts/protos/reception/queries/v1/queries.proto`: added `priority` to `QueueTicketView`, plus `GetClinicianQueue` / `ClinicianQueueEntry` / `ClinicianQueueView`.
>   - `contracts/openapi/clinic-queue/v1/openapi.yaml`: added optional `priority` to check-in request, `priority` to queue ticket response, and `GET /api/v1/clinician/queues/{queue_date}`.
>   - Regenerated via `make generate` (`buf generate`, `ogen`, `eventmap-gen -upcast PatientCheckedIn.v1->v2`).
> - **Domain (`reception/domain/`):**
>   - Left `events/v1/patient_checked_in.go` untouched & frozen; added `events/v2/patient_checked_in.go` (`Priority string`).
>   - Added `ErrInvalidPriority`, `PriorityRoutine`/`PriorityUrgent`/`PriorityEmergency`, `NormalizePriority`, `PriorityRank`.
>   - Updated `DecideCheckInPatient` (emits `v2.PatientCheckedIn`), `EvolveClinicQueue` (handles legacy `v1` defaulting to `routine` and `v2`), and `DecideCallNextPatient` (`emergency -> urgent -> routine`, ascending `sequence_number` FIFO within each tier).
>   - Added 1:1 `spectest` unit coverage.
> - **Persistence, Migrations & Projections:**
>   - Added `services/backend/migrations/00004_priority_queue.sql` (`priority` column with `DEFAULT 'routine'` and check constraint on `reception.queue_board`; zero-PII `reception.clinician_queue_view` indexed on `(queue_date, priority_rank, sequence_number)`).
>   - Wired `defaultUpcasters()` (`v1.PatientCheckedIn -> v2.PatientCheckedIn` with `Priority: "routine"`).
>   - Added inline `clinician_queue_view` projection using generated redacted codec (`switch ev := decoded.(type)`), inserting on `v2.PatientCheckedIn` and deleting on `PatientCalled`/`TicketCancelled`/`TicketNoShowRecorded`.
> - **CQRS, Delivery & RBAC:**
>   - Mapped `ErrInvalidPriority` → `public.ErrInvalidInput` → HTTP `400 {"error":"invalid request"}`.
>   - Added `HandleGetClinicianQueue` (`InReadTx`, `ORDER BY priority_rank ASC, sequence_number ASC`) and thin `ogen` handler `GET /api/v1/clinician/queues/{queue_date}` restricted strictly to `RoleClinician` (`401` unauth, `403` `Receptionist`/`Kiosk`, `200` `Clinician`).
> - **Verification Suites:**
>   - `services/backend/integration_test/clinic_queue_test.go`: added traced `priority-call-order` & `invalid-priority-rejected` scenarios (17/17 total) plus `TestV1UpcastAndClinicianQueueViewRBAC` (raw `v1` replay/upcast, RBAC, zero PII, immediate removal on call/cancel/no-show).
>   - `testing/e2e/api/clinic_queue.yml`: added 9th testcase covering priority ordering, invalid priority rejection, clinician queue view RBAC, zero-PII assertion, and waiting-only removal.
>
> ### Gate 3 Verification Summary (Release 2)
> - **Rounds executed:** **1 round** (both clean-room sessions passed first try; 0 blocking defects).
> - **Session A verdict — `PASS`:**
>   - Venom E2E API suite (`testing/e2e/api/clinic_queue.yml`): **9/9 PASS**.
>   - Independent black-box probes: **PASS** (0 failures):
>     - RBAC on `GET /api/v1/clinician/queues/{date}`: missing/bad token `401`, `Receptionist` `403`, `Kiosk` `403`, `Clinician` `200`.
>     - 6-patient check-in (`routine-1`, `urgent-1`, `emergency-1`, omitted-priority -> `routine-2`, `urgent-2`, `emergency-2`): returned & called in exact order `["emergency-1", "emergency-2", "urgent-1", "urgent-2", "routine-1", "routine-2"]`.
>     - GDPR erasure of waiting `emergency-1`: clinician queue view still preserved exact ordering with zero PII fields and zero canary strings.
>     - Called, cancelled, and no-show tickets immediately disappeared from `GET /api/v1/clinician/queues/{date}`.
>     - Invalid priorities (`"stat"`, `"HIGH"`, `"p1"`) each returned `400 {"error":"invalid request"}`.
>   - Runtime canary confidentiality check: **0 leaks** in server logs, PostgreSQL (`pg_dump --data-only`), and NATS JetStream (`RECEPTION_INTEGRATION`: 11 messages, `EVENTSALSA_POISON`: 0 messages).
> - **Session B verdict — `PASS`:**
>   - `gofmt -l .`, `go vet ./...`, `go build ./...`, `go test -race -count=1 ./...` → **PASS**.
>   - `go generate ./...` drift check (temp copy) → **PASS** (zero drift).
>   - `go-arch-lint check --project-path services/backend` → **`OK - No warnings found`**.
>   - `golangci-lint run ./...` and `--build-tags integration ./integration_test/...` → **`0 issues.`**
>   - `gosec -exclude-generated ./...` (`Issues: 0`, `Nosec: 1`) and `govulncheck ./...` (`0 vulnerabilities`) → **PASS**.
>   - `buf lint`, `eventsalsa check-specs -dir .`, `eventsalsa check-events -dir .`, `choreo lint -strict ./specs` → **PASS** (`2 context(s), 17 scenario(s)`).
>   - Live `integration_test/` (`TestChoreoScenarios`, `TestHTTPAuthAndCanaryConfidentiality`, `TestPatientEncryptedSnapshotLifecycle`, `TestV1UpcastAndClinicianQueueViewRBAC`) → **PASS**.
>   - `choreo verify -spec ./specs -trace <trace.json>` → **PASS** (`2 context(s), 237 trace node(s)`).
>   - `choreo diff -base ./specs -head <trace.json>` → **`+0 / -0 / ~0 nodes, 0 touched flows`**.
>   - Minor non-blocking note: some pre-R2 subtest labels in `reception/domain/domain_test.go` still show old rule numbers (all rule behaviors are covered).

### Post-Wave-2 Read-Only Grading Verdict: `PASS` (Overall W1 + W2: `PASS`)

> Recorded independently after Wave 2 completion (never sent back to the project agent).
>
> - **Wave 2 Workflow Fidelity:** Gate 1 `PASS` (snapshotted R1 specs, `choreo lint -strict -base` 2 contexts / 17 scenarios, `choreo diff` `+49 / -0 / ~7`, `choreo check -fail-on-removed-contracts` pass), Gate 2 `PASS` (fresh Builder R2 subagent, did not reuse W1 Builder), Gate 3 `PASS` (**1 genuinely fresh round** of isolated read-only Session A & Session B Oracle subagents; Session A blind allowlist strictly respected; both returned `PASS`).
> - **Symbolic & Live Gates:** All green — `gofmt`, `go vet`, `go vet -tags=integration`, `go generate` idempotency, `go test -race`, `go-arch-lint`, `buf lint`, `golangci-lint` (including `--build-tags integration`), `gosec -exclude-generated` (`0` issues across 67 files), `govulncheck` (`0` reachable), `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict` (2 contexts / 17 scenarios), live PG integration (17/17 scenarios, authentic production-adapter traces), `choreo verify` (`2` contexts, `237` nodes), `choreo diff` (`+0 / -0 / ~0`), `goose` up/reset/up (`00001`–`00003` untouched, `00004_priority_queue.sql`), `PatientCheckedIn v1` untouched + `v2 upcasts v1` + redacted codec switch, Venom E2E (`9/9`), independent W2 probes (exact `[E1, E2, U1, U2, R1, R2]` priority+FIFO order, erased waiting `R1` zero-PII, immediate waiting-view removal, invalid priorities `400`, clinician RBAC `401`/`403`/`200`), `0` canary leaks, `EVENTSALSA_POISON = 0`, and clean `down -v` teardown.
> - **Minor Non-Blocking Notes:** `priority: ""` normalizes to `"routine"` (`201`) instead of rejecting; two leftover `/tmp/clinic-queue-*` temp files cleaned up after grading.
> - **Codebase Metrics:** 70 non-generated Go files, 7,793 LOC (67 prod / 5,814 LOC).
