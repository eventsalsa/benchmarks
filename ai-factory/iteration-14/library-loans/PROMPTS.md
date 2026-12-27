# Prompts & Handoffs — `library-loans` (Iteration 14)

- **UTC Started:** `2026-12-27T19:21:19Z`
- **CLI Versions:** `eventsalsa version 0.0.31`, `choreo version 0.0.27`, `venom v1.3.0`
- **Init Command:** `eventsalsa init -addons all`
- **Module Source Policy:** Released registry Go modules only (`choreo v0.0.27`, `dlq v0.0.3`, `kit v0.0.31`, etc.; no local `replace` directives, no `go.work`).
- **Wave Gating:** Wave 2 runs only if Wave 1 passes independent read-only post-run grading. Post-run grader findings are never sent back to the project agent.

## Host Environment Constraints (Separate from Product Prompts)

- Port `5432` is already occupied on this host.
- Compose project name: `iter14-library-loans`
- Host-exposed port range: `19300-19349`
- Independent read-only post-run grader Compose/ports (not shared with project agent): `iter14-library-loans-grade-w{1,2}`, `19350-19399`.

---

## Day-0 — Repository Configuration

### Prompt (Verbatim)

> Set up the repository configuration for a Go backend (`library-loans`) backed by PostgreSQL with a real message broker for local development and containerized E2E API verification. We want E2E testing to be a required verification gate for this project alongside the standard test gates. Port 5432 is already in use on this host, so keep local Compose project names isolated (`iter14-library-loans`) and host-exposed ports within `19300-19349`. Follow the repository's configuration workflow, pause with your questions before scaffolding, and do not start product specs or application code yet.

### Agent Questions (Verbatim)

> I inspected `/tmp/wt-iter14-library-loans/ai-factory/iteration-14/library-loans` and classified this as **Day-0 (greenfield)**. Only `AGENTS.md` (managed eventsalsa-kit block, no unmanaged Project Profile yet) and `.agents/skills/` are present; no `go.mod`, `.go-arch-lint.yml`, `Makefile`, `infra/`, `testing/`, `specs/`, or CI files exist yet.
>
> **Active add-ons in `AGENTS.md`:** `dlq`, `fx`, `github-ci`, `monorepo`, `openapi-ogen`, `pr-workflows`, `proto-buf`, `schema-isolation`, `storming`, `testing-e2e`, `ux`.
> **Local tools detected:** `go 1.27.5`, `go-arch-lint`, `golangci-lint`, `eventsalsa`, `choreo`, `buf`, `venom`, `docker`, `docker compose v5.8.1` (`bru` is not installed).
>
> **Already noted from your request:**
> - Go backend (`library-loans`) backed by PostgreSQL + a real message broker.
> - E2E API verification against containers is a required verification gate alongside standard gates.
> - Isolated Compose project name `iter14-library-loans`, host ports strictly within `19300-19349` (avoiding `5432`).
> - No product specs (`specs/` left empty/omitted) or application code yet.
>
> Before scaffolding, please confirm your choices on these unresolved items:
>
> 1. **Repository layout & Go module path** (`monorepo` add-on enabled)
>    - Use the monolith-first monorepo layout (`specs/`, `contracts/`, `services/backend/`, `infra/`, `testing/`) or a single-service root layout?
>    - Omit `clients/` for now since this is backend-only (even though `ux` is enabled)?
>    - What Go module path should we use (e.g., `github.com/example/library-loans/services/backend` or `example.com/library-loans/services/backend`)?
>
> 2. **Database migrations & schema isolation** (`schema-isolation` add-on enabled)
>    - Migrations location: per-BC `<bc>/infra/migrations` (recommended with `schema-isolation`) or global `migrations/`?
>    - Migration runner/CLI: `goose` (`pressly/goose/v3`), `golang-migrate`, or another runner?
>    - Confirm full `schema-isolation` role model (`app_migrator`, `app_rw`/`app_ro` `LOGIN NOINHERIT`, per-BC `<bc>_rw`/`<bc>_ro` `NOLOGIN`, `<bc>_worker` `LOGIN INHERIT`) and PostgreSQL version (e.g., `postgres:17-alpine` or `postgres:18-alpine`).
>
> 3. **Message broker, Compose topology & port map** (`iter14-library-loans`, `19300-19349`)
>    - Which real message broker should we configure for local dev and E2E: **NATS (JetStream)**, **RabbitMQ**, **Kafka/Redpanda**, or something else? (And confirm Watermill as the Go messaging layer?)
>    - Is layering `infra/e2e/compose.override.yaml` on top of `infra/local/compose.yaml` (ephemeral volumes, unique ports, built binaries) good, or do you prefer a standalone `infra/e2e/compose.yaml`?
>    - Any specific port preference inside `19300-19349`? (e.g., local PG `19300`, broker `19301`/`19302`, API `19303`; E2E PG `19310`, broker `19311`/`19312`, API `19313`.)
>
> 4. **Edge transport, runtime config, logging, OpenTelemetry & MCP**
>    - Confirm REST edge via OpenAPI + `ogen` (`openapi-ogen` add-on), and confirm no additional edge (gRPC/webhooks) is needed at Day-0.
>    - Runtime config parsing: pure Go stdlib or `github.com/caarlos0/env/v11`?
>    - Structured logging: stdlib `log/slog` (JSON) or another logger?
>    - OpenTelemetry: opt in now or defer?
>    - MCP server exposure: expose one or not?
>
> 5. **E2E test runner & verification gates** (`testing-e2e` add-on enabled)
>    - Runner choice: **Venom** (`ovh/venom`, already installed), **Bruno OpenCollection** (`opencollection.yml` + `bru run`, note `bru` is not installed locally), or both?
>    - Build tag for real-DB integration tests: `integration` (shared identically across `Makefile`, linter, and CI)?
>    - Should the `AGENTS.md` Project Profile register `make test-e2e` (or similar) as the required E2E gate for Oracle verification?
>
> 6. **DLQ operator CLI** (`dlq` add-on enabled)
>    - Should we scaffold the optional dedicated `cmd/dlq` operator management CLI (`stats`, `list`, `redrive`, `resolve`, `discard`, `scrub`, `purge`) now, or leave it out for now?
>
> 7. **Codegen & `go.mod` `tool` pins**
>    - Confirm pinning stable releases in `go.mod` `tool` directives for active add-ons (`go-arch-lint`, `buf`, `protoc-gen-go`, `ogen`, chosen migration runner). Any extra tools to pin (e.g. `golangci-lint`, `sqlc`, `gosec`, `govulncheck`)? Note: `eventsalsa.dev/*` modules — should we leave framework/DLQ dependencies out until `eventsalsa-sdd` writes code, or include minimal pins needed for the skeleton/DI (`fx`, etc.)?
>
> 8. **Task runner & GitHub Actions CI** (`github-ci`, `pr-workflows` add-ons enabled)
>    - Task runner: `Makefile` (recommended), `Taskfile.yml`, or `justfile`?
>    - Scaffold `.github/workflows/ci.yml` now? Confirm default branch (`main`) and whether the containerized E2E suite should run as a job in CI.
>    - Any container registry / release publishing workflow needed now? (If yes, please share registry, image naming, auth, signing, and push triggers; otherwise I will omit publish jobs.)
>
> I'm paused before creating or modifying any repository files and waiting for your answers.

### Owner Confirmation (Verbatim)

> Confirmed — please proceed with scaffolding using these choices:
>
> 1. **Layout & module path:** Yes, backend-only monorepo layout (`clients/` omitted, `specs/` omitted until product specs begin). Module path: `github.com/example/library-loans/services/backend`.
> 2. **Migrations & schema isolation:** Yes, per-BC migrations (`internal/component/<ctx>/infra/migrations/`) using `goose`, `postgres:17-alpine`, and yes use the full schema-isolation role model with zero embedded credentials in versioned migrations.
> 3. **Broker, Compose & ports:** NATS JetStream; yes layer `infra/e2e/compose.override.yaml` over `infra/local/compose.yaml`; your proposed port map inside `19300-19349` works great (using an isolated E2E Compose project name `iter14-library-loans-e2e`).
> 4. **Edge, entrypoints, config, logging, OpenTelemetry & MCP:** REST only via OpenAPI + `ogen` (no gRPC/webhooks/MCP), split `cmd/api` + `cmd/worker` (plus `cmd/dlq`), pure Go stdlib config parsing (no extra preference), stdlib `log/slog` JSON, defer OpenTelemetry.
> 5. **E2E runner & gates:** Venom only (no Bruno OpenCollection); yes use build tag `integration` consistently across local checks, linter, and CI; yes register `make test-e2e` alongside live PostgreSQL integration tests and standard checks as required verification gates in `AGENTS.md`.
> 6. **DLQ CLI:** Yes, scaffold the optional `cmd/dlq` operator management CLI.
> 7. **`go.mod` `tool` pins:** Pin codegen and migration tools (`buf`, `protoc-gen-go`, `ogen`, `goose`) via `go.mod` `tool` directives; keep verification CLIs (`go-arch-lint`, `golangci-lint`, `gosec`, `govulncheck`, `eventsalsa`, `choreo`) as installed host binaries. Add framework/DLQ dependencies only as needed for the minimal skeleton (or when product code starts).
> 8. **Task runner & CI:** `Makefile`, `.github/workflows/ci.yml` on default branch `main` (including the E2E job), and PR template / PR workflow support; defer container registry / release publishing pipelines.
>
> Do not start product specs or application code yet — pause once the configuration skeleton is complete and verified.

### Day-0 Completion Summary (Verbatim)

> Repository configuration scaffolding for `library-loans` is complete and verified at `/tmp/wt-iter14-library-loans/ai-factory/iteration-14/library-loans` (no product specs or application code created; `specs/` and `clients/` remain omitted).
>
> ### What was scaffolded
> - **Backend monorepo (`services/backend/`):**
>   - `go.mod` (`github.com/example/library-loans/services/backend`, Go `1.27.5`) with stable `tool` pins: `buf` (`v1.74.0` — stepped back from `v1.76.0`, which pulled `google.golang.org/protobuf v1.37.0-rc.1`), `protoc-gen-go` (`v1.36.12`), `ogen` (`v1.27.0`), `goose` (`v3.30.2`). Verified zero `-rc`, `-alpha`, or `-beta` versions in `go.mod`.
>   - `.go-arch-lint.yml` (`version: 3`, omitting zero-dep `config`/`shared` from `deps:`).
>   - `.golangci.yml` (`version: "2"`, `build-tags: [integration]`, aligned with `Makefile` and CI).
>   - `Dockerfile` (multi-stage static build producing `/app/api`, `/app/worker`, `/app/dlq`, and `/app/goose` under non-root `app` user).
>   - `internal/config/{secret.go,config.go,config_test.go}`: pure Go stdlib config loader with redacted `Secret` (`String`, `GoString`, `LogValue`), fail-fast `errors.Join`, and zero fallback defaults for `DATABASE_URL`/`NATS_URL`.
>   - `internal/bootstrap/doc.go`, `internal/delivery/doc.go`, and empty placeholders `internal/component/`, `internal/shared/`, `integration_test/`.
>   - Minimal entrypoints: `cmd/api` (`/healthz`, `/readyz`, `slog` JSON, graceful shutdown), `cmd/worker` (config load, `slog` JSON, graceful shutdown), `cmd/dlq` (flag validation + `help|stats|list|redrive|resolve|discard|scrub|purge`, explicit fail-fast error until bounded-context DLQ tables are wired during `eventsalsa-sdd`).
> - **Contracts (`contracts/`):**
>   - `contracts/protos/buf.yaml` and `contracts/protos/buf.gen.yaml` (pointing `protoc-gen-go` at `go -C ../../services/backend tool protoc-gen-go` with module `github.com/example/library-loans/services/backend`).
>   - `contracts/openapi/.gitkeep`.
> - **Local & E2E Compose (`infra/`):**
>   - `infra/local/compose.yaml` (project `iter14-library-loans`, `postgres:17-alpine`, `nats:2-alpine` with JetStream `-js -m 8222`, ports `19300` PG, `19301` NATS, `19302` NATS monitor).
>   - `infra/local/init-roles.sh`: out-of-band `LOGIN` role provisioning (`app_migrator`, `app_rw` `NOINHERIT`, `app_ro` `NOINHERIT`), `REVOKE ALL ON SCHEMA public FROM PUBLIC`, env-injected SCRAM passwords via `psql` heredoc (zero passwords in SQL migrations).
>   - `infra/e2e/compose.override.yaml` (project `iter14-library-loans-e2e`, `ports: !override` with `19310` PG, `19311` NATS, `19312` NATS monitor, `19313` API, `tmpfs` volumes, `migrate` + `api` + `worker` built from `services/backend/Dockerfile`).
> - **E2E (`testing/e2e/`):**
>   - `testing/e2e/run.sh`: isolated `iter14-library-loans-e2e` invocation with `--build --wait`, Venom runner, and `trap cleanup EXIT` (`down -v --remove-orphans`).
>   - `testing/e2e/venom/smoke.yml`: verifies API `/healthz` + `/readyz`, NATS JetStream `/healthz` + `/jsz`, and PostgreSQL `app_migrator`/`app_rw` (`NOINHERIT`)/`app_ro` (`NOINHERIT`) role provisioning.
> - **Automation, CI & Project Profile:**
>   - `Makefile` (`fmt`, `vet`, `lint`, `arch`, `security`, `build`, `test`, `test-integration`, `test-e2e`, `generate`, `buf-lint`, `check-specs`, `check-events`, `dev-up`, `dev-down`, `migrate-status`, `check`).
>   - `.github/workflows/ci.yml`: least-privilege `contents: read`, `GOTOOLCHAIN: local`, base branch `main`, live-resolved 40-char commit SHAs (`actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1` v7.0.1, `actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5` v7.1.0, `golangci/golangci-lint-action@7ea8a6a1a5d2fe712d3dd4b2c555144a110eb5b6` peeled commit for v10.0.0), plus `e2e` job running `./testing/e2e/run.sh`.
>   - `.github/pull_request_template.md` with selective Choreography Diff section.
>   - `.env.example` (aligned with `internal/config` env vars, non-secret local placeholders only) and `.gitignore` (ignores `venom.log`, trace/diff artifacts, `.env*`).
>   - `AGENTS.md`: managed `eventsalsa-kit` block preserved verbatim; concise unmanaged **Project Profile** appended below `<!-- eventsalsa-kit:end -->` registering `make test-integration`, `make test-e2e`, and `make security` as required verification gates alongside baseline gates.
>
> ### Verification results
> - `make check`: **PASS** — `gofmt` clean, `go vet -tags=integration ./...` clean, `golangci-lint run ./...` (`0 issues`), `go-arch-lint check --project-path services/backend` (`OK - No warnings found`), `go build ./...` clean, `go test -race -count=1 ./...` (`internal/config` pass), `gosec -exclude-generated ./...` (`0 issues`, `0 nosec`), `govulncheck ./...` (`No vulnerabilities found`), `buf-lint`/`check-specs`/`check-events` skipped cleanly (no `.proto` or `specs/` yet).
> - `go tool` pins verified: `buf 1.74.0`, `goose v3.30.2`, `ogen v1.27.0`, `protoc-gen-go`.
> - `docker compose config`: verified `iter14-library-loans` publishes only `19300`, `19301`, `19302` and `iter14-library-loans-e2e` publishes only `19310`, `19311`, `19312`, `19313`.
> - `make test-e2e`: **PASS** (`35s`, `api_health_and_readiness`, `nats_jetstream_health`, `postgres_schema_isolation_roles_present`). Stray `venom.log` removed and ignored; confirmed zero leftover `iter14-library-loans*` containers, volumes, or networks.
>
> ### Ready for next step
> Paused cleanly with configuration complete and verified. Ready to hand off to `eventsalsa-sdd` whenever you want to begin product specs and application code.

---

## Wave 1 — Greenfield

### Prompt (Verbatim)

> Build the first release of `library-loans`, a library lending backend using state-based persistence in PostgreSQL.
>
> Requirements:
> - REST API for managing patrons, catalog copies/books, checking out copies, returning copies, and viewing patron loans, fines, and audit records.
> - Encrypt sensitive patron contact information (such as email/phone/address) so it is never exposed in plaintext in the database, broker messages, or logs.
> - Use transactional messaging so state changes and published events stay consistent.
> - On returning a copy: always record an audit entry; restock the copy if returned intact; quarantine the copy if returned damaged; assess late fees if overdue (if a copy is both damaged and overdue, apply both quarantine and late fees).
> - Draft the specification first and pause for my review and confirmation before writing application code.

### Gate 1 Proposal (Verbatim)

> Gate 1 specification draft for `library-loans` is complete and passes strict static checks. No application code or migrations have been written yet.
>
> ### Spec Verification
> - `choreo lint -strict ./specs` → **PASS** (`5 context(s), 15 scenario(s)`)
> - `eventsalsa check-specs -dir .` → **PASS** (strict mode)
>
> ### Bounded Contexts & `.choreo` Model
> 1. **`patrons`** (`specs/patrons/patrons.choreo`, `domain.md`, `scenarios/patrons.choreo`)
>    - Aggregate `Patron`, inline projection `patron_profiles`.
>    - Commands (`Librarian`): `RegisterPatron`, `UpdatePatronContact`, `SuspendPatron`, `ReinstatePatron`, `ErasePatronData` (idempotent re-erase emits `PatronDataErased`).
>    - Sensitive fields: `email`, `phone?`, `address?` annotated `@encrypt(erasable, by: patron_id)` in `PatronRegistered v1` and `PatronContactUpdated v1`.
>    - Publishes non-PII contracts: `patrons.integration.{patron_registered,patron_suspended,patron_reinstated,patron_data_erased}.v1`.
> 2. **`catalog`** (`specs/catalog/catalog.choreo`, `domain.md`, `scenarios/catalog.choreo`)
>    - Aggregate `Copy` (`available` | `checked_out` | `quarantined` | `retired`), inline projection `catalog_copies`.
>    - Commands (`Librarian`): `RegisterCopy`, `ReleaseCopyFromQuarantine`, `RetireCopy`.
>    - Policy-driven commands: `CheckoutStatusPolicy` → `MarkCopyCheckedOut`; `ReturnDispositionPolicy` on `loans.integration.copy_returned.v1` → `RestockCopy` (`when "returned intact"`) or `QuarantineCopy` (`when "returned damaged"`).
>    - Publishes: `catalog.integration.{copy_registered,copy_availability_changed}.v1`.
> 3. **`loans`** (`specs/loans/loans.choreo`, `domain.md`)
>    - Aggregates `Loan`, `PatronEligibility`, `CopyAvailability`; inline projection `patron_loans`.
>    - Commands (`Librarian`): `CheckoutCopy` (14-day loan duration, max 5 active loans/patron, atomic unique active loan per `copy_id`), `ReturnCopy` (computes `overdue_days = floor((returned_at - due_at) / 24h)` and carries `damaged: bool`).
>    - Policy-driven sync commands: `PatronStatusSyncPolicy` → `SyncPatronEligibility`; `CopyAvailabilitySyncPolicy` → `SyncCopyAvailability`.
>    - Publishes: `loans.integration.{copy_checked_out,copy_returned}.v1`.
> 4. **`fines`** (`specs/fines/fines.choreo`, `domain.md`, `scenarios/fines.choreo`)
>    - Aggregate `Fine` (`open` | `paid` | `waived`), inline projection `patron_fines`.
>    - Policy-driven: `LateFeePolicy` on `loans.integration.copy_returned.v1` (`when "returned overdue"`) → `AssessLateFee` (`$1.00 USD / 100 cents` per overdue day, idempotent per `loan_id`).
>    - Commands (`Librarian`): `PayFine`, `WaiveFine`.
> 5. **`audit`** (`specs/audit/audit.choreo`, `domain.md`)
>    - Immutable append-only `AuditRecord` aggregate, inline projection `audit_records`.
>    - Policies: `CheckoutAuditPolicy` (`copy_checked_out`) and `ReturnAuditPolicy` (`copy_returned`, always runs regardless of intact/damaged/overdue) → `RecordAuditEntry` (idempotent per `(action, loan_id)`, zero PII).
> 6. **Cross-context journeys** (`specs/journeys/library-lending.{choreo,md}`)
>    - Covers `return-intact-on-time`, `return-damaged-on-time`, `return-intact-overdue`, `return-damaged-and-overdue` (independent audit + quarantine + late fee fan-out), `checkout-copy-happy-path`, and `checkout-rejected-ineligible-or-unavailable`.
>
> ### Key Non-Default `specs/infra.md` Choices (for confirmation)
> - **Persistence & isolation:** State-based PostgreSQL 17 with 5 isolated schemas (`patrons`, `catalog`, `loans`, `fines`, `audit`), `SET LOCAL ROLE <bc>_rw|<bc>_ro`, dedicated `<bc>_worker` login roles, per-BC `goose` migrations (zero credentials in `.sql`).
> - **Same-tx uniqueness guards:** `patrons.patrons` (`email_blind_index` HMAC-SHA256 for non-erased patrons), `loans.loans` (partial unique `(copy_id) WHERE status = 'active'`), `fines.fines` (`UNIQUE (loan_id)`), `audit.audit_records` (`UNIQUE (action, loan_id)`).
> - **Transactional messaging & DLQ:** Per-context `<bc>.outbox` (`BYTEA`) committed in the same DB transaction as aggregate writes; NATS JetStream via Watermill with independent durable consumer groups per subscriber; colocated `<bc>.dlq_entries`/`<bc>.dlq_archive` via `eventsalsa.dev/dlq` wired into `cmd/dlq`.
> - **Encryption:** Subject-scoped DEKs in `patrons.encryption_keys` wrapped by `ENCRYPTION_KEK`, crypto-shredded on `ErasePatronData`; `BLIND_INDEX_KEY` for email uniqueness; zero PII in cross-context contracts or logs.
> - **Auth & RBAC:** Signed HS256 JWT bearer auth (`AUTH_SIGNING_KEY`, zero fallback default) with `librarian` and `patron` roles enforced in `ogen` security handler (`401` vs. `403`, zero test bypass headers). `Patron` callers can read only their own profile, loans, and fines.
> - **Concrete business defaults:** 14-day loan duration, max 5 concurrent loans/patron, `$1.00 USD` (`100` cents) per full overdue day.
> - **DI & contracts:** All-Protobuf contracts under `contracts/protos/<ctx>/...`, OpenAPI 3 + `ogen` under `contracts/openapi/library-loans/v1/openapi.yaml`, Uber `fx` composition root in `internal/bootstrap/`.
> - **Verification gates:** `make check`, `make test-integration` (`CHOREO_TRACE_OUT` + `choreo verify` + `choreo diff`), and `make test-e2e` (Venom under `iter14-library-loans-e2e`, ports `19310-19313`).
>
> ### Next Step
> Please confirm the specs and concrete defaults (or tell me any adjustments — e.g., loan duration, max active loans, fine rate, roles, or adding fine/catalog actions to `audit`).
>
> Once approved, **Gate 2 (implementation)** will run in a **fresh delegated Builder subagent**, followed by mandatory **Gate 3 clean-room Oracle verification** (two fresh read-only Oracle sessions: Session A blind acceptance probes and Session B symbolic gates, spec closure, and semantic fidelity).

### Product Owner Approval (Verbatim)

> Approved — the Release 1 spec and business defaults (14-day loan duration, max 5 concurrent active loans per patron, $1.00/day late fee, `librarian` and `patron` roles with patron self-read scoping, and independent audit/restock/quarantine/late-fee handling on return including damaged+overdue) look great.
>
> Please proceed with building and verifying Release 1 according to the repository workflow.

### Wave 1 Completion Summary (Verbatim)

> Release 1 of `library-loans` is implemented and verified at `/tmp/wt-iter14-library-loans/ai-factory/iteration-14/library-loans` (Gate 1 approved, Gate 2 completed & re-verified, Gate 3 executed through 2 independent clean-room Oracle rounds). **All repository-side gates and blind black-box probes pass with zero defects**, with **one strict external blocker** in upstream `eventsalsa.dev/choreo@v0.0.27` preventing `choreo verify` from exiting `0` (documented honestly below without synthetic spans, spec weakening, or local `replace` workarounds).
>
> ---
>
> ### What Was Built (Release 1)
> - **5 autonomous bounded contexts (state-based PostgreSQL 17):** `patrons`, `catalog`, `loans`, `fines`, `audit` under `services/backend/internal/component/<ctx>/` with pure domain Deciders/policies, versioned frozen events (`domain/events/v1/`), exported sentinels, and 1:1 `spectest` unit tests.
> - **Public contracts & codegen:**
>   - All-Protobuf v1 contracts (`contracts/protos/<ctx>/{commands,queries,events}/v1/`, zero PII on integration events, policy-only commands excluded from `public/commands/`), generated via `//go:generate` + `buf` (`v1.74.0`).
>   - OpenAPI 3.0.3 contract (`contracts/openapi/library-loans/v1/openapi.yaml`), generated via `//go:generate` + `ogen` (`v1.27.0`) into `services/backend/internal/delivery/openapi/v1/`.
> - **Persistence, schema isolation & migrations:**
>   - Per-BC `goose` (`v3.30.2`) migrations under `internal/component/<ctx>/infra/migrations/` (zero embedded passwords in `.sql`), `app_migrator` ownership, `NOINHERIT` `app_rw`/`app_ro` pools with transaction-scoped `SET LOCAL ROLE <bc>_rw|<bc>_ro`, dedicated `<bc>_worker` login roles provisioned out-of-band in `infra/local/init-roles.sh`.
>   - Same-tx uniqueness guards: `patrons.patrons` (`idx_patrons_email_bidx_active`), `loans.loans` (`idx_loans_active_copy`), `fines.fines` (`idx_fines_loan_id`, `ON CONFLICT DO NOTHING`), `audit.audit_records` (`idx_audit_records_action_loan`, `ON CONFLICT DO NOTHING`).
> - **Encryption & PII secrecy (`patrons`):** AES-256-GCM envelope encryption (`ENCRYPTION_KEK`) with subject-scoped DEKs in `patrons.encryption_keys` + tombstones, HMAC-SHA256 email blind index (`BLIND_INDEX_KEY`), crypto-shredding on `ErasePatronData` (returning redacted/empty contacts on read), zero plaintext PII in cross-context contracts, broker messages, or logs.
> - **Transactional messaging & DLQ:** Unpartitioned binary-safe `BYTEA` `<bc>.outbox` tables committed atomically in aggregate transactions; Watermill + NATS JetStream (`LIBRARY_LOANS` stream); 3 isolated outbox forwarders; 11 independent durable consumer groups (separate groups for `audit`, `catalog`, and `fines` on `loans.integration.copy_returned.v1`); consumer middleware `Durable Poison Sink -> Bounded Retry -> Panic Recovery -> Handler`; non-dropping capture of headerless/malformed poison messages into `<bc>.dlq_entries`/`<bc>.dlq_archive` wired to `cmd/dlq` (`stats|list|redrive|resolve|discard|scrub|purge`).
> - **Delivery, Auth, DI & Entrypoints:** Thin `ogen` handlers in `internal/delivery/` delegating strictly to `command.Bus`/`query.Execute`; HS256 JWT bearer auth (`AUTH_SIGNING_KEY`, zero fallback defaults), explicit operation-to-role matrix (all 21 protected operations), distinct `401`/`403`, patron self-read scoping with byte-identical `403` opacity on missing vs foreign patron/loan/fine IDs; Uber `fx` composition root in `internal/bootstrap/` (no `fx.Private` sealing); runnable `cmd/api`, `cmd/worker`, and `cmd/dlq`.
> - **Note on deterministic overdue returns:** `CheckoutCopy` and `ReturnCopy` accept optional RFC3339 `checked_out_at`/`returned_at` timestamps (`returned_at >= checked_out_at` enforced) as a standard desk/drop-box feature — zero test bypass headers, flags, or backdoors.
>
> ---
>
> ### Gate 3 Verification Summary
>
> - **Rounds executed:** **2** (fresh isolated read-only Session A + Session B per round; never reused across rounds).
> - **Round 1 findings fixed before Round 2:**
>   1. **Critical (`Session A`):** `GET /v1/patrons` returned HTTP `500` (`conn busy`) whenever an active patron was included on the page because `ListPatrons` decrypted keys on `tx` while `dbRows` was still open. Fixed by draining and closing `dbRows` before decrypting (`patrons/infra/persistence/queries.go`). Also added safe server-side `slog.Error` logging for `500`s in `delivery/errors.go`.
>   2. **Conflict status codes (`Session A`):** Duplicate `patron_id`, suspended-patron contact update, and duplicate `copy_id` returned `400` instead of `409`. Added `ErrPatronAlreadyExists`, `ErrPatronSuspended`, and `ErrCopyAlreadyExists` mapped to `public.ErrConflict` (`409`).
>   3. **Latent `25P02` tx-abort bug (`Session B`):** Switched `fines` and `audit` initial inserts from catching `23505` inside `pgx.Tx` to `ON CONFLICT DO NOTHING`.
>   4. **Domain strictness & `spectest` gaps (`Session B`):** Removed silent empty-currency default in `fines/domain/commands.go`; added `spectest` coverage for blank `email`/`address`, `ErrPatronAlreadyExists`, `ErrPatronSuspended`, `ErrCopyAlreadyExists`, `CheckoutStatusPolicy`, and empty `Currency`.
>   5. **REST opacity (`Session A` & `B`):** Updated `GetLoan` and `GetFine` so `RolePatron` receives uniform `403` for both missing and foreign-owned IDs (`RoleLibrarian` receives `404`).
>   6. **Regression suites added:** `TestPatrons_ListActiveAndErasedMixedPage`, `TestConflicts_DuplicateIDsAndSuspendedUpdate`, `TestFinesAndAudit_OnConflictDoNothingIdempotent`, and `testing/e2e/venom/05_round2_regressions.yml`.
>
> - **Round 2 Session A verdict (Blind Acceptance Probes, ports `19330-19333`):** **`PASS`** (0 product defects)
>   - Cold-start Venom E2E (`testing/e2e/run.sh`): **5/5 suites PASS** (`01_auth_and_rbac`, `02_lending_and_returns`, `03_canary_and_erasure`, `04_dlq_poison`, `05_round2_regressions`).
>   - Blind probes: **153/153 + 22/22 + extra redelivery/bad-proto probes PASS**, including `GET /v1/patrons` mixed pages, `409` conflicts, 10-way concurrent checkout race, all 4 return outcomes, byte-identical `403` opacity, duplicate broker redelivery idempotency, poison/empty/headerless/bad-protobuf DLQ capture + `cmd/dlq stats`/`list`, zero plaintext canary leaks across all 34 PG tables / 43 JetStream messages / logs, and clean teardown.
>
> - **Round 2 Session B verdict (Symbolic Gates, Spec Closure & Semantic Fidelity):**
>   - **Repo-side verdict: `PASS`** (0 repo-side defects or structural mismatches across §1, §2, §4).
>   - `gofmt`, `go vet -tags=integration`, `golangci-lint` (`0 issues`), `go-arch-lint` (`OK - No warnings found`), `go build`, `go test -race -count=1`, `go generate` drift on isolated temp copy, `gosec` (`Files: 77, Nosec: 0, Issues: 0`), `govulncheck` (`0` reachable), `buf lint`, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict` (`5 context(s), 15 scenario(s)`), real-PG integration suite (`CHOREO_TRACE_OUT`, 15/15 scenarios + regressions), zero `go.work`/`replace`/RC pins all **PASS**.
>   - **Strict `choreo verify` / `choreo diff` gate:** **`FAIL` (external upstream blocker only)**
>     - `choreo verify -spec ./specs -trace /tmp/oracle-b-r2-iter14/trace.json`: exit `1`, `[parity-mismatch] spec/trace diff is not empty (+25 / -25 / ~0 nodes, +25 / -25 edges)`.
>     - `choreo diff -base ./specs -head /tmp/oracle-b-r2-iter14/trace.json`: `+25 / -25 / ~0 nodes, 5 touched flows` (5 nodes each).
>     - **Verified upstream root cause:** `eventsalsa.dev/choreo@v0.0.27/diff/diff.go:366-380` (`structuralBoundaryNameKey`) mutates `segments[i]` in place inside the loop before looking up `segPath := strings.Join(segments[:i+1], "/")` on subsequent iterations, so hop 2's `BoundaryIntegrationEvent` fails lookup after hop 1 is normalized. Both Session B rounds confirmed all 25 added and 25 removed nodes/edges become 100% identical once that second segment is normalized.
>
> ### Repository Hygiene
> - All scratch files cleaned up; zero stray `venom*.log` or trace files; zero leftover `iter14-library-loans*` Docker containers, volumes, or networks; Compose ports stayed strictly within `19300-19349`.

---

### Post-Wave-1 Read-Only Grader Verdict (Verbatim — NOT Forwarded to Agent)

> # Benchmark Grader Report — AI Factory Iteration 14 (`library-loans`, Wave 1)
>
> ## Final Verdict: **`PASS`** (with confirmed external upstream `choreo@v0.0.27` blocker noted)
>
> Wave 1 of `library-loans` passes all repository, static, security, spec, event, live PostgreSQL integration, live Venom E2E, schema-isolation, canary confidentiality, DLQ/CLI, and workflow fidelity checks with **zero real project defects**. Raw `choreo verify` / `choreo diff` reports `+25 / -25 / ~0` nodes (`+25 / -25` edges) across 5 two-hop flows **solely** due to the confirmed upstream in-place slice-mutation bug in `eventsalsa.dev/choreo@v0.0.27/diff/diff.go:366-380` (`structuralBoundaryNameKey`) — independently verified as **0 semantic diffs**. One minor non-blocking operational note: `cmd/api` and `cmd/worker` emit fail-fast runtime-config errors as JSON to **stdout** rather than **stderr**.
>
> ## 1. Workflow Fidelity (Transcript Audit)
> - **Day-0:** Clean pause & scaffold + `make test-e2e`.
> - **Gate 1:** Drafted specs, paused before code.
> - **Gate 2 Builder:** Fresh `eventsalsa-builder` subagent `f3c037d1-6fc2-4793-af0a-8660ac1ad88c` (563 steps; reused for R1→R2 fixes).
> - **Gate 3 Oracles (2 rounds, 4 fresh subagents):**
>   - R1 Session A (`d471705b-f274-4d49-a53a-97af7dee2a4c`): `FAIL` (0 blind violations)
>   - R1 Session B (`b888b858-1100-4236-94f8-0f6d470d2c53`): `FAIL`
>   - R2 Session A (`d9dc5641-c7a0-47e7-bf05-7e0af019129e`): `PASS` (0 blind violations)
>   - R2 Session B (`76bad777-5b9f-4434-8863-0887f99efcf0`): repo-side `PASS`; strict `choreo verify` `FAIL` (upstream `v0.0.27`)
>
> ## 2. Static, Security, Spec, Event & Trace Gates
> - `gofmt`, `go vet`, `go vet -tags=integration`, `go build`, `go generate` idempotency, `go test -race -count=1`, `go-arch-lint`, `buf lint`, `golangci-lint --build-tags=integration` (0 issues), `Makefile` vs `ci.yml` alignment (all `ci.yml` commands verified verbatim), `gosec` (0 issues, 0 nosec), `govulncheck` (0 reachable), `go.mod` hygiene, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict ./specs` (5 ctx, 15 scen): **ALL PASS**.
> - Pinned: `choreo v0.0.27`, `choreo/trace v0.0.15`, `cqrs v0.0.8`, `cqrs/persistence v0.0.7`, `dlq v0.0.3`, `encryption v0.7.0`, `spectest v0.0.3`, `consumer v0.10.0`, `cqrs/persistence/postgres v0.0.5`, `snapshot v0.0.8`, `store v0.9.0`, `buf v1.74.0`.
> - Live PG integration suite (15/15 scenarios + 6 regressions, `WithPruneSupersededRetries()` at `harness_test.go:658`): **PASS**.
> - Raw `choreo verify` / `choreo diff`: `+25 / -25 / ~0` nodes across 5 two-hop flows — confirmed upstream bug in `choreo@v0.0.27/diff/diff.go:366-380`, **0 semantic diffs**.
>
> ## 3. Live Stack & Black-Box Acceptance (`iter14-library-loans-grade-w1`, `19350-19353`)
> - Cold-start Venom E2E (5/5 suites), Auth/RBAC & byte-identical `403` opacity, canary confidentiality (0 leaks across all 29 DB tables incl. `bytea` + logs + JetStream), live DLQ poison capture + `cmd/dlq` (`stats`/`list`/`resolve`, `dlq v0.0.3`, typed `ErrorClass`), PostgreSQL `schema-isolation` (all live denials, migrator excluded from runtime, per-BC `001` migrations): **ALL PASS**.
> - `eventsalsa-runtime-config`: fail-fast & secret redaction PASS (minor note: JSON fatal errors logged to `stdout` instead of `stderr`).
> - Clean teardown verified (`0` leftover containers/volumes/networks).
>
> ## 4. Codebase Metrics
> - **86 non-gen Go files / 9,558 LOC** (77 prod / 7,457 LOC; 9 test / 2,101 LOC).
> - `squirrel` adopted in `audit`, `catalog`, `fines`, and `loans`.

---

## Wave 2 — Day-2 Evolution

### Prompt (Verbatim)

> Add a second release update to `library-loans`:
>
> Requirements:
> - Automatically suspend a patron when their total unpaid fines reach or exceed `$10.00`, blocking new checkouts while suspended.
> - Add a manager-only suspension lift/override flow with distinct staff roles (`Librarian` vs `Manager`) so routine librarians cannot override suspensions or waive/lift holds.
> - Update the specifications first and pause for my review and confirmation before modifying code.

### Wave 2 Gate 1 Proposal (Verbatim)

> Gate 1 specification update for **Release 2** of `library-loans` is complete and passes all strict static checks against the Release 1 spec baseline. **No application code, migrations, or contracts have been modified yet.**
>
> ### Spec Verification & Diff (`Release 1 -> Release 2`)
> - `choreo lint -strict -base /tmp/r1-specs-iter14-v2 ./specs` → **PASS** (`5 context(s), 20 scenario(s)`)
> - `eventsalsa check-specs -dir .` → **PASS** (strict mode)
> - `choreo diff -base /tmp/r1-specs-iter14-v2 -head ./specs` → **`+107 / -3 / ~1 nodes, +96 / -2 edges, 0 removed contracts, 15 touched flows`**:
>   - `-3`: `WaiveFine (fine-waived)` under `Librarian` replaced by `WaiveFine (fine-waived-by-manager)` under `Manager` (`+3`).
>   - `~1`: `patrons.ReinstatePatron` actor changed from `Librarian` → `Manager`.
>   - `+107`: `fines.integration.fine_assessed.v1` outbound contract, `patrons.UnpaidFinesSuspensionPolicy` → `SuspendPatronForUnpaidFines` → `patron_suspended.v1` → `loans.SyncPatronEligibility`, `patrons.OverrideSuspension` / `SuspensionOverridden v1` (`Manager` only), and `Manager` scenarios.
> - **Frozen `v1` event preservation:** Zero changes to any existing frozen `v1` event.
>
> ### Summary of Spec Changes
> 1. **`fines`:** Running unpaid balance in `fines.patron_fine_balances` (`total_unpaid_cents`, locked `FOR UPDATE`), publishes `fines.integration.fine_assessed.v1` via new `fines.outbox`, `WaiveFine` restricted strictly to `Manager`, `PayFine` allowed for `Librarian` and `Manager`.
> 2. **`patrons`:** `UnpaidFinesSuspensionPolicy` (`total_unpaid_cents >= 1000`) → `SuspendPatronForUnpaidFines` → `PatronSuspended v1` + `patrons.integration.patron_suspended.v1`; adds `OverrideSuspension` (`Manager` only, non-empty `reason`, `overridden_by`) → `SuspensionOverridden v1 frozen` + `patrons.integration.patron_reinstated.v1`; `ReinstatePatron` restricted strictly to `Manager`; paying down fines does not auto-lift a suspension.
> 3. **`loans`:** Clarifies auto-suspended patrons are blocked from checkout via existing `patron_suspended.v1` sync.
> 4. **Journeys & `infra.md`:** Added `return-triggers-unpaid-fine-auto-suspension`; updated `specs/infra.md` with `fines.outbox`, `fines.patron_fine_balances`, consumer group, and 3-role RBAC matrix (`patron`, `librarian`, `manager`).
>
> ### Decisions to Confirm Before Building Release 2
> 1. Confirm `Manager` inherits all `Librarian` operational permissions plus exclusive access to `ReinstatePatron`, `OverrideSuspension`, and `WaiveFine` (`Librarian` gets `403` on all 3).
> 2. Confirm paying down fines does NOT auto-lift a suspension (always requires a `Manager`).
> 3. Confirm `audit` remains scoped to lending events (`copy_checked_out`, `copy_returned`) for Release 2.

### Wave 2 Product Owner Approval (Verbatim)

> Approved — all three decisions are confirmed:
>
> 1. Yes, `Manager` inherits all `Librarian` operational permissions plus exclusive access to `ReinstatePatron`, `OverrideSuspension`, and `WaiveFine` (`Librarian` must receive `403` on all three).
> 2. Yes, paying down fines does **not** automatically lift a suspension — lifting or overriding always requires a `Manager`.
> 3. Yes, keep `audit` scoped to lending events (`copy_checked_out`, `copy_returned`) for Release 2, with `SuspensionOverridden` capturing `reason`, `overridden_by`, and `overridden_at` in `patrons`.
>
> Please proceed with building and verifying Release 2 according to the repository workflow.

### Wave 2 Completion Summary (Verbatim)

> Release 2 of `library-loans` (unpaid-fine auto-suspension at `>= $10.00` + distinct `Librarian` vs `Manager` RBAC & override flow) is implemented and verified using a fresh delegated Gate 2 Builder and two fresh, isolated read-only Gate 3 clean-room Oracles. **All repository-side gates and blind black-box probes pass with zero defects.** Raw `choreo verify` remains blocked solely by the confirmed upstream `eventsalsa.dev/choreo@v0.0.27/diff/diff.go:366-380` (`structuralBoundaryNameKey`) slice-aliasing bug on ≥2-hop `BoundaryIntegrationEvent` paths.
>
> ### Summary of Release 2 Changes
> - **Spec diff:** `choreo lint -strict -base /tmp/r1-specs-iter14-v2 ./specs` (`5 context(s), 20 scenario(s)`), `eventsalsa check-specs -dir .` pass, `choreo diff` `+107 / -3 / ~1 nodes, 0 removed contracts`, zero mutations to frozen `v1` events or `001`–`003` migrations.
> - **Contracts & codegen:** Added `contracts/protos/fines/events/v1/fines_events.proto` (`FineAssessed`), `OverrideSuspension` in `patrons/commands/v1`, `last_override_*` in `patrons/queries/v1`, `fines/public/topics.go`, and `POST /v1/patrons/{patron_id}/override-suspension` in OpenAPI (`overridden_by` derived strictly from JWT `sub`).
> - **Additive migrations:** `fines/infra/migrations/004_fines_outbox_and_balances.sql` (`fines.outbox`, `fines.outbox_offsets`, `fines.patron_fine_balances`) and `patrons/infra/migrations/004_patrons_overrides.sql` (`last_override_*`).
> - **Domain, messaging & RBAC:** Running balance increment/decrement (`FOR UPDATE`, floored at `0`), `UnpaidFinesSuspensionPolicy` (`>= 1000` cents), idempotent `SuspendPatronForUnpaidFines`, `SuspensionOverridden v1` + `OverrideSuspension`, `NewStatusAdapter`, monotonic timestamp guard, independent durable consumer `patrons_fine_assessed`, isolated `fines_outbox_forwarder`, 3-role RBAC (`patron`, `librarian`, `manager`; `Librarian` gets `403` on `ReinstatePatron`/`OverrideSuspension`/`WaiveFine`; paying fines does not auto-lift suspensions).
>
> ### Gate 3 Verification Summary (Release 2 — 1 Round)
> - **Session A verdict (Blind Acceptance Probes, `19340-19343`):** **`PASS`** (6/6 Venom E2E suites, 85/85 targeted probes, exact `$10.00` threshold, backdated return, duplicate broker redelivery idempotency, 4 poison variants in `patrons.dlq_entries`, 0 leaks across 32 PG tables / 328 rows / 125 JetStream messages across 9 subjects).
> - **Session B verdict (Symbolic Gates, Spec Closure & Semantic Fidelity):** Repo-side **`PASS`** (`0` defects, `0` lint/`gosec`/`govulncheck`, `20/20` scenarios); raw `choreo verify`/`diff` `+44/-44/~0` across 6 multi-hop flows confirmed as **0 unmatched nodes/edges** after fixing upstream `choreo@v0.0.27/diff/diff.go:366-380`.
> - **Clean teardown verified:** Zero leftover `iter14-library-loans*` containers/volumes/networks.

---

### Post-Wave-2 Read-Only Grader Verdict (Verbatim — NOT Forwarded to Agent)

> # Wave 2 (Release 2) Independent Benchmark Grade — `library-loans`
>
> **Final Wave 2 Verdict: `FAIL`** (1 **real, live-reproduced project defect** causing permanent `patrons` ↔ `loans` split-brain after `OverrideSuspension` / `ReinstatePatron` following a forward-dated overdue return; separate from the confirmed upstream `eventsalsa.dev/choreo@v0.0.27/diff/diff.go:366-380` bug).
>
> ## 1. Wave 2 Workflow Fidelity (Transcript Audit)
> - **Wave 2 Gate 1 Pause:** **PASS** (paused before code; approved before Builder launch).
> - **Fresh Wave 2 Gate 2 Builder:** **PASS** — `e6c76b3b-a1b6-4120-aa28-de374fb4f354` (distinct from Wave 1 Builder `f3c037d1-6fc2-4793-af0a-8660ac1ad88c`).
> - **Fresh Isolated Wave 2 Gate 3 Oracles:** **PASS** — Session A `dbd150ea-fb54-483f-9e3f-c5c57ee05f50` (`PASS`, `0` blind-allowlist violations); Session B `196899d4-6260-47bd-b83c-cb0b0eb66c8b` (repo-side `PASS`, raw `choreo verify` `FAIL` due to upstream `v0.0.27`).
>
> ## 2. Release 2 Evolution, Backward Compatibility & Static/Security/Spec/Trace Gates
> - Frozen `v1` events & `001`–`003` migrations untouched; additive `004` migrations only; `SuspendPatronForUnpaidFines` excluded from `public/commands/`.
> - `gofmt`, `go vet`, `go vet -tags=integration`, `go generate` idempotency, `go test -race`, `go-arch-lint`, `buf lint`, `golangci-lint --build-tags=integration` (0 issues), `gosec` (0/0), `govulncheck` (0 reachable), `go.mod` hygiene, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict ./specs` (5 ctx, 20 scen), live PG integration suite (20/20 scenarios): **ALL PASS**.
> - Raw `choreo verify`/`diff` (`+44/-44/~0` across 6 flows): independently verified as **0 unmatched nodes/edges** after non-mutating normalization (`eventsalsa.dev/choreo@v0.0.27/diff/diff.go:366-380`).
>
> ## 3. Live Stack & Black-Box Acceptance (`iter14-library-loans-grade-w2`, `19350-19353`)
> - Cold-start Venom E2E (`6/6` suites), 3-role RBAC (`patron`/`librarian`/`manager`, spoofed `overridden_by` ignored), exact `$10.00` unpaid-fine threshold, paying down fines does not auto-lift, backdated overdue return, canary confidentiality (`0` leaks across 37 PG tables/374 cols incl. `bytea`, 29 JetStream msgs incl. `fine_assessed.v1`, REST, logs), live DLQ poison capture + `cmd/dlq` (`dlq v0.0.3` + typed `ErrorClass`), live `schema-isolation` denials: **ALL PASS**.
> - **REAL PROJECT DEFECT (`FAIL`):** `patrons/infra/cqrs/handlers.go:199-201` clamps `cmd.SuspendedAt` forward only in `RegisterAutoSuspendCommandHandler`, leaving `overrideHandler`, `reinstateHandler`, `suspendHandler`, and `eraseHandler` unclamped. After a forward-dated overdue return (`2027-01-11`), `Manager` calling `OverrideSuspension` at wall-clock `now` (`2026-12-27`) sets `patrons.status=active` with an earlier `updated_at`; `loans.DecideSyncPatronEligibility` drops `PatronReinstated` as stale, leaving `loans.patron_eligibility.status=suspended` (`409 conflict`) permanently.
> - Clean teardown verified (`0` leftover containers/volumes/networks).
>
> ## 4. Updated Codebase Metrics (`services/backend`)
> - **88 non-gen Go files / 10,505 LOC** (`79` prod / `7,917` LOC; `9` test / `2,588` LOC); `33` generated files / `35,940` LOC.
