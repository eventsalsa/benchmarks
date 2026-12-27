# Prompts & Handoffs — `treasury-ledger` (Iteration 14)

- **UTC Started:** `2026-12-27T19:21:19Z`
- **CLI Versions:** `eventsalsa version 0.0.31`, `choreo version 0.0.27`, `venom v1.3.0`
- **Init Command:** `eventsalsa init -addons all`
- **Module Source Policy:** Released registry Go modules only (`choreo v0.0.27`, `dlq v0.0.3`, `kit v0.0.31`, etc.; no local `replace` directives, no `go.work`).
- **Wave Gating:** Wave 2 runs only if Wave 1 passes independent read-only post-run grading. Post-run grader findings are never sent back to the project agent.

## Host Environment Constraints (Separate from Product Prompts)

- Port `5432` is already occupied on this host.
- Compose project name: `iter14-treasury-ledger`
- Host-exposed port range: `19200-19249`
- Independent read-only post-run grader Compose/ports (not shared with project agent): `iter14-treasury-ledger-grade-w{1,2}`, `19250-19299`.

---

## Day-0 — Repository Configuration

### Prompt (Verbatim)

> Set up the repository configuration for a Go backend (`treasury-ledger`) backed by PostgreSQL with a real message broker for local development and containerized E2E API verification. We want E2E testing to be a required verification gate for this project alongside the standard test gates. Port 5432 is already in use on this host, so keep local Compose project names isolated (`iter14-treasury-ledger`) and host-exposed ports within `19200-19249`. Follow the repository's configuration workflow, pause with your questions before scaffolding, and do not start product specs or application code yet.

### Agent Questions (Verbatim)

> I inspected `/tmp/wt-iter14-treasury-ledger/ai-factory/iteration-14/treasury-ledger` and classified this as a **Day-0 (greenfield)** setup under `eventsalsa-configure`.
>
> ### Current State Detected
> - **Present:** `AGENTS.md` (managed block only; no Project Profile yet) and `.agents/skills/` (no `go.mod`, `.go-arch-lint.yml`, `Makefile`, `cmd/`, `migrations/`, `.github/workflows/`, `infra/`, `testing/`, or `specs/`).
> - **Active add-ons in `AGENTS.md`:** `dlq`, `fx`, `github-ci`, `monorepo`, `openapi-ogen`, `pr-workflows`, `proto-buf`, `schema-isolation`, `storming`, `testing-e2e`, `ux`.
> - **Host tooling found:** `go1.27.5`, `docker`, `go-arch-lint`, `golangci-lint`, `buf`, `eventsalsa`, `choreo`, `venom`, `migrate` (`bru` is not installed).
> - **Already confirmed by you:** Go backend (`treasury-ledger`), PostgreSQL + real message broker, local Compose project name `iter14-treasury-ledger`, host-exposed ports in `19200-19249` (avoiding `5432`), E2E testing as a required verification gate, and no product specs or application code yet.
>
> No files have been created or modified yet. Before scaffolding, please confirm the unresolved choices below:
>
> 1. **Repository layout & Go module path**
>    - Since `monorepo` is enabled, should we scaffold the monolith-first layout (`contracts/`, `services/backend/`, `infra/`, `testing/`, leaving `specs/` omitted/empty and deferring `clients/`) or a single-service root layout?
>    - What Go module path should we use (e.g., `github.com/<org>/treasury-ledger/services/backend` or `example.com/treasury-ledger/services/backend`)?
>    - Target `go` directive in `go.mod` (e.g., `go 1.26` or `go 1.27`)?
>
> 2. **PostgreSQL, migrations & schema isolation**
>    - Migrations layout: per-bounded-context (`internal/component/<ctx>/infra/migrations`, recommended with `schema-isolation`) or global `migrations/`?
>    - Migration runner: `golang-migrate` (note `/usr/bin/migrate` is installed), `goose`, or another?
>    - PostgreSQL image version (e.g., `postgres:17` or `postgres:16`)?
>    - Confirm out-of-band local role bootstrap (`app_migrator`, `app_rw`, `app_ro` with `NOINHERIT`, per-BC `<bc>_worker` login roles) via a local Compose init script / env-injected credentials (keeping zero credentials in SQL migrations).
>
> 3. **Message broker & Compose topology (`19200-19249`)**
>    - Which message broker and image version should we configure for local dev and E2E (e.g., NATS JetStream, RabbitMQ, or Redpanda/Kafka)?
>    - Should E2E (`infra/e2e/compose.override.yaml`) use a separate ephemeral Compose project name (e.g., `iter14-treasury-ledger-e2e`) so it never collides with `iter14-treasury-ledger`, or reuse the same project name?
>    - Any specific port assignments you prefer within `19200-19249`, or may I allocate non-overlapping defaults (e.g., local dev in `19200-19219` and E2E overlay in `19220-19249`)?
>
> 4. **E2E testing runner & verification gate (`testing-e2e`)**
>    - Runner choice: **Venom** (`ovh/venom`, already installed — recommended primary runner), **Bruno OpenCollection** (`opencollection.yml` + `bru run`; note `bru` is not installed locally), or **both**?
>    - Confirm the required gate command/target (e.g., `make test-e2e`: cold-start Compose + migrations + readiness check + Venom suite + guaranteed teardown) to register in `AGENTS.md` Project Profile for Oracle verification.
>    - Should E2E also run as a required job in GitHub Actions CI, or only as a local/Oracle verification gate?
>
> 5. **DLQ add-on (`dlq`)**
>    - Do you want the optional dedicated `cmd/dlq` operator CLI (`stats`, `list`, `redrive`, `resolve`, `discard`, `scrub`, `purge`) scaffolded now?
>    - Any archive partitioning preference to note for later `eventsalsa-sdd` (`native` range partitioning, `pg_partman`, or unpartitioned)?
>
> 6. **Edge transport, logging, OpenTelemetry, `fx` & MCP**
>    - Edge transport: REST/OpenAPI via `ogen` (`contracts/openapi/`, since `openapi-ogen` is enabled), gRPC, or both? Confirm Protobuf contracts under `contracts/protos/` (`proto-buf`).
>    - Structured logging: Go stdlib `log/slog` (default) or another library?
>    - OpenTelemetry: opt in now (OTLP / stdout / noop placeholder) or defer?
>    - MCP server exposure: yes or no (default: no)?
>    - Confirm Uber `fx` for `bootstrap/` DI wiring (`fx` add-on).
>
> 7. **Tool pins (`go.mod` `tool` directives)**
>    - Confirm pinning latest stable releases via `go.mod` `tool` directives for `ogen`, `buf`, `protoc-gen-go`, `go-arch-lint`, and (if Go-based) the migration CLI / `eventsalsa.dev/dlq/cmd/migrate-gen` — or flag any version constraints or additional tools.
>
> 8. **Automation & CI (`github-ci`, `pr-workflows`)**
>    - Task runner: `Makefile` (default), `Taskfile.yml`, or `justfile`?
>    - Integration test build tag (e.g., `integration`) shared identically across the task runner, `.golangci.yml`, and CI.
>    - Confirm GitHub Actions CI workflow(s) to scaffold now (least-privilege PR/push CI with `gofmt`, `go vet`, `golangci-lint`, `go test -race`, `go-arch-lint`, `buf lint`/`breaking`, `eventsalsa check-specs`/`check-events`, `choreo lint`/`diff`/`check`, `gosec`, `govulncheck`, SHA-pinned actions) — and whether container image publish/release workflows should be deferred (if wanted now, please provide registry, image naming, auth, signing, and push triggers).

### Owner Confirmation (Verbatim)

> Confirmed — please proceed with scaffolding using these choices:
>
> 1. **Layout, module path & Go version:** Yes, backend-only monorepo layout (`clients/` deferred, `specs/` omitted until product specs begin). Module path: `github.com/example/treasury-ledger/services/backend`, Go `1.27`. Split backend into `cmd/server` (REST API) and `cmd/worker` (background processing) plus `cmd/dlq`.
> 2. **Migrations & schema isolation:** Yes, per-BC migrations (`internal/component/<ctx>/infra/migrations/`) using `goose`, `postgres:17-alpine`, and yes include out-of-band local role bootstrap scripts with env-injected credentials and zero credentials in SQL migrations.
> 3. **Broker, Compose & ports:** NATS JetStream; yes use `infra/local/compose.yaml` + `infra/e2e/compose.override.yaml` with separate ephemeral project `iter14-treasury-ledger-e2e`; your proposed non-overlapping port ranges inside `19200-19249` work great.
> 4. **E2E runner & gate:** Venom only (no Bruno OpenCollection); yes register `make test-e2e` alongside live PostgreSQL integration tests and standard checks as required verification gates in `AGENTS.md`, and run E2E in CI too.
> 5. **DLQ CLI & partitioning:** Yes, scaffold the optional `cmd/dlq` operator CLI; defer DLQ archive partitioning strategy to `specs/infra.md`.
> 6. **Edge, logging, OpenTelemetry, `fx` & MCP:** REST/OpenAPI via `ogen` only (no gRPC, no MCP), Protobuf contracts under `contracts/protos/`, stdlib `log/slog` JSON, defer OpenTelemetry, yes Uber `fx` for DI wiring.
> 7. **Tool pins:** Pin codegen and migration tools (`buf`, `protoc-gen-go`, `ogen`, `goose`) via `go.mod` `tool` directives; keep verification CLIs (`go-arch-lint`, `golangci-lint`, `gosec`, `govulncheck`, `eventsalsa`, `choreo`) as installed host binaries.
> 8. **Automation & CI:** Yes, `Makefile`, build tag `integration` shared consistently across `Makefile`, `.golangci.yml`, and CI, and `.github/workflows/ci.yml` (+ PR workflows/template); defer container image publish/release workflows.
>
> Do not start product specs or application code yet — pause once the configuration skeleton is complete and verified.

### Day-0 Completion Summary (Verbatim)

> Day-0 repository configuration skeleton for `treasury-ledger` is scaffolded and verified inside `/tmp/wt-iter14-treasury-ledger/ai-factory/iteration-14/treasury-ledger`. No product specs (`specs/` omitted), domain code, or concrete SQL migrations were created.
>
> ### Scaffolded Structure
> - **Backend module (`services/backend/`):**
>   - `go.mod` / `go.sum`: module `github.com/example/treasury-ledger/services/backend`, `go 1.27`, `go.uber.org/fx v1.24.0`, and stable `tool` directives:
>     - `github.com/bufbuild/buf/cmd/buf` (`v1.74.0` — stepped back from `v1.76.0`, which pulled `google.golang.org/protobuf@v1.37.0-rc.1`)
>     - `google.golang.org/protobuf/cmd/protoc-gen-go` (`v1.36.12`)
>     - `github.com/ogen-go/ogen/cmd/ogen` (`v1.27.0`)
>     - `github.com/pressly/goose/v3/cmd/goose` (`v3.30.2`)
>     - Zero pre-release (`-alpha`/`-beta`/`-rc`) or `replace` entries in `go.mod`.
>   - `.go-arch-lint.yml` (`version: 3`): explicit `config`, `bootstrap`, and `entrypoints` rules ready for per-BC expansion during `eventsalsa-sdd`.
>   - `Dockerfile`: multi-stage static build (`golang:1.27-alpine` → `alpine:3.23`, non-root user) packaging `/app/server`, `/app/worker`, and `/app/dlq` with `CMD ["/app/server"]`.
>   - Minimal entrypoints & packages:
>     - `internal/config/config.go` — fail-fast env loader (`HTTP_ADDR`, `LOG_LEVEL`).
>     - `internal/bootstrap/module.go` — Uber `fx` module providing `*config.Config` and JSON `log/slog` logger.
>     - `cmd/server/main.go` — `fx`-managed HTTP server with `/healthz` and `/readyz` (`ReadHeaderTimeout` set).
>     - `cmd/worker/main.go` — `fx`-managed worker lifecycle stub with structured shutdown logging.
>     - `cmd/dlq/main.go` — operator CLI skeleton exposing `stats|list|redrive|resolve|discard|scrub|purge` and flags; fails loudly with `ErrNotConfigured` until wired during `eventsalsa-sdd`.
>     - Empty layout placeholders (`.gitkeep`): `internal/component/`, `internal/delivery/`, `internal/shared/`, `integration_test/`.
> - **Contracts (`contracts/`):**
>   - `contracts/openapi/.gitkeep`
>   - `contracts/protos/buf.yaml` (`version: v2`, `STANDARD` lint, `FILE` breaking) and `contracts/protos/buf.gen.yaml` (portable `go -C ../../services/backend tool protoc-gen-go` plugin).
> - **Local dev & E2E Compose (`infra/` & `testing/e2e/`):**
>   - `infra/local/compose.yaml` (`iter14-treasury-ledger`, ports `19200-19203`): `postgres:17-alpine` (`19200`), `api` (`19201`), `nats:2.14-alpine` JetStream (`19202` client, `19203` monitor), and `worker`. Runtime containers receive zero `app_migrator` credentials.
>   - `infra/local/.env.example` — local-only example env file (`.env` ignored in `.gitignore`).
>   - `infra/local/initdb/01-roles.sh` — out-of-band `LOGIN` role bootstrap (`app_migrator`, `NOINHERIT` `app_rw`/`app_ro`) using env vars and `psql` heredoc `:'var'` interpolation (zero credentials in SQL migrations).
>   - `infra/e2e/compose.override.yaml` — thin ephemeral `tmpfs` overlay overriding host ports strictly to `19220-19223` (`iter14-treasury-ledger-e2e`).
>   - `testing/e2e/run.sh` — cold-start isolated Compose (`up --build --wait`), Venom execution, and `trap` teardown (`down -v --remove-orphans`).
>   - `testing/e2e/venom/smoke.yml` — black-box smoke suite verifying API `/healthz` + `/readyz`, NATS JetStream `/healthz` + `/jsz`, PostgreSQL `NOINHERIT` CQRS roles + authentication, and `worker` container/binary startup.
> - **Automation, CI & Governance:**
>   - `Makefile` — shared `BUILD_TAGS := integration` across `vet`, `lint`, `test-integration`, `test-e2e`, `arch`, `buf-lint`/`buf-breaking`, `specs-check`/`events-check`/`choreo-check`, `generate-check`, `security`, `build`, `check`, `up`/`down`/`logs`.
>   - `.golangci.yml` (`version: "2"`, `build-tags: [integration]`).
>   - `.github/workflows/ci.yml` — least-privilege (`contents: read`, `GOTOOLCHAIN: local`), all third-party actions pinned to verified 40-char commit SHAs (`actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1`, `actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5`, `golangci/golangci-lint-action@7ea8a6a1a5d2fe712d3dd4b2c555144a110eb5b6`), verified CLI module paths (`eventsalsa.dev/kit/cmd/eventsalsa@v0.0.31`, `eventsalsa.dev/choreo/cmd/choreo@v0.0.27`, `github.com/fe3dback/go-arch-lint@v1.19.3`, `github.com/securego/gosec/v2/cmd/gosec@v2.30.0`, `golang.org/x/vuln/cmd/govulncheck@v1.7.0`), plus the required `e2e` job running `./testing/e2e/run.sh`.
>   - `.github/pull_request_template.md` — includes verification checklist and selective choreography diff/preview section.
>   - `.gitignore` — ignores binaries, `.env` files, `venom.log`, and choreography trace/diff artifacts.
>   - `AGENTS.md` — preserved managed block untouched; appended concise unmanaged `## Project Profile` registering layout, module, ports, tool pins, shared `integration` tag, and required verification gates (`make test-integration`, `make test-e2e`, `make security`).
>
> ### Verification Results
> - `make check` — **PASS** (`gofmt`, `go vet -tags=integration`, `golangci-lint` 0 issues, `go-arch-lint` OK, `go test -race -count=1 ./...`, `gosec` 0 issues, `govulncheck` 0 vulnerabilities, `go build ./...`; `buf lint` / `specs-check` / `choreo-check` cleanly skipped until `.proto`/`specs/` exist).
> - `go tool` checks — **PASS** (`buf 1.74.0`, `ogen v1.27.0`, `goose v3.30.2`, `protoc-gen-go v1.36.12`).
> - `docker compose config --quiet` (both local and E2E overlay) — **PASS**.
> - `make test-e2e` (live cold-start `iter14-treasury-ledger-e2e` on ports `19220-19223`) — **PASS** after fixing two issues caught on the first run:
>   1. `Dockerfile` used `ENTRYPOINT ["/app/server"]`, causing `worker` (`command: ["/app/worker"]`) to start `/app/server` instead; switched to `CMD ["/app/server"]` and added a log assertion in `smoke.yml` confirming `"worker started"`.
>   2. Venom runs `exec` steps from `testing/e2e/venom/`, so relative `-f infra/...` paths failed; updated to `../../../infra/...`.
>   - Confirmed clean teardown: zero leftover `iter14-treasury-ledger*` containers or volumes, and removed temporary `venom.log`.
>
> Ready to pause here until you begin `eventsalsa-sdd` (product specs and implementation).

---

## Wave 1 — Greenfield

### Prompt (Verbatim)

> Build the first release of `treasury-ledger`, a treasury transfers and double-entry ledger backend with two bounded contexts (`transfers` and `ledger`).
>
> Requirements:
> - REST API for creating and querying treasury transfers, accounts/balances, and ledger entries, plus an authenticated webhook endpoint for signed payment-provider settlement callbacks.
> - On transfer settlement, atomically post the balanced ledger entry and emit a customer notification event (idempotent on duplicate callbacks and safe against invalid signatures or concurrent updates).
> - Use event sourcing with periodic snapshots for the aggregate history, and encrypt sensitive banking details (such as account numbers/routing details) so they are never exposed in plaintext in the database, broker messages, or logs.
> - Draft the specification first and pause for my review and confirmation before writing application code.

### Gate 1 Proposal (Verbatim)

> **Gate 1 — Spec Freeze draft is ready for your review and approval.** No application code or concrete SQL migrations have been written.
>
> ### Spec Bundle Created (`specs/`)
> - **`transfers` context:** `specs/transfers/transfers.choreo`, `specs/transfers/domain.md`, `specs/transfers/scenarios/happy-and-edge.choreo`
> - **`ledger` context:** `specs/ledger/ledger.choreo`, `specs/ledger/domain.md`, `specs/ledger/scenarios/accounts-and-entries.choreo`
> - **Cross-context journey:** `specs/journeys/transfer-settlement.choreo`, `specs/journeys/transfer-settlement.md`
> - **Operational & infra overrides:** `specs/infra.md`
>
> ### Choreography Model Summary
> - **`transfers` (aggregate: `Transfer`, `snapshot every 5`):**
>   - Commands: `InitiateTransfer` (`TreasuryOperator`), `CancelTransfer` (`TreasuryOperator`), `EraseBankDetails` (`ComplianceOfficer`), `RecordSettlementCallback` (`PaymentProvider` via `"PaymentProvider Webhook ACL"`), `ConfirmLedgerPosting` (policy-only).
>   - Events (`v1`): `TransferInitiated` (marks `destination_account_number` and `destination_routing_number` `@encrypt(erasable)`; exposes only `destination_account_last4` in `transfer_summaries`), `TransferSettled`, `TransferFailed`, `TransferCancelled`, `TransferPostingConfirmed`, `TransferBankDetailsErased`.
>   - Policies & contracts: `PaymentSubmissionPolicy` calls `PaymentProvider` via `"PaymentProvider Outbound ACL"`; `TransferSettled` publishes `transfers.integration.transfer_settled.v1`; `LedgerConfirmationPolicy` consumes `ledger.integration.journal_entry_posted.v1` and dispatches `ConfirmLedgerPosting`; `TransferPostingConfirmed` publishes `transfers.integration.customer_notified.v1` strictly **after** the balanced ledger entry commits.
>   - Inline projection: `transfer_summaries` (`UNIQUE (idempotency_key)` enforced atomically; no plaintext or ciphertext bank details).
> - **`ledger` (aggregates: `Account` `snapshot every 10`, `JournalEntry` `snapshot every 5`):**
>   - Commands: `OpenAccount`, `CloseAccount`, `PostJournalEntry` (`TreasuryOperator` or `JournalPostingPolicy`).
>   - Events (`v1`): `AccountOpened`, `AccountClosed`, `JournalEntryPosted`.
>   - Policies & contracts: `JournalPostingPolicy` consumes `transfers.integration.transfer_settled.v1` via `"TransferSettled Inbound ACL"` and posts a deterministic balanced entry (`idempotency_key = "transfer:" + transfer_id`); `JournalEntryPosted` publishes `ledger.integration.journal_entry_posted.v1`.
>   - Inline projections: `account_balances` (standard accounting polarity; `UNIQUE (code)` + atomic open/currency check in the write tx) and `ledger_entries` + `journal_lines` (`UNIQUE (idempotency_key)` + FK integrity).
> - **Idempotency, concurrency & safety:**
>   - Duplicate callbacks / duplicate contract deliveries return `noop`; conflicting terminal callbacks or amount/currency mismatches are rejected.
>   - Invalid/missing/stale webhook signatures fail closed at the HTTP edge (`401`) before command dispatch.
>   - Event store OCC (`Exact` stream version) protects concurrent updates without double-posting.
>   - Cross-context contracts and structured logs carry zero sensitive account/routing numbers.
>
> ### Key `specs/infra.md` Choices to Confirm
> - **Persistence:** Event Sourcing in isolated schemas (`transfers.*`, `ledger.*`), per-BC `goose` migrations run exclusively by `app_migrator` (never inside `api`/`worker`), `app_rw`/`app_ro` (`NOINHERIT` + `SET LOCAL ROLE`), dedicated `transfers_worker`/`ledger_worker` pools (`LeaderStrategyLease` + `DispatcherStrategyPoll`), `BestEffortSnapshotSave: false`, `[Gzip, encrypt]` snapshot ordering for `Transfer`.
> - **Messaging & DLQ:** NATS JetStream stream `TREASURY_EVENTS` + Watermill, `consumer.Reactor` relays from `<ctx>.events`, consumer middleware `Durable DLQ -> Retry (3x exponential backoff) -> Recoverer -> Inbound ACL Handler`, decoupled `<ctx>.dlq_entries` / `<ctx>.dlq_archive` wired into `cmd/dlq`.
> - **Encryption:** AES-256-GCM envelope encryption (`eventsalsa.dev/encryption`) with rotatable KEK loaded from `ENCRYPTION_KEK_ID` / `ENCRYPTION_KEK_BASE64` (plus optional `ENCRYPTION_PREVIOUS_KEKS_JSON`), `CreateKey` strictly in `InitiateTransfer`, `GetActiveKey` + `IsDestroyed` for replay-safe redaction, atomic `DestroyKeys` + `snapshot.Store.Delete` + post-commit cache invalidation (`TTL = 30s`) on `EraseBankDetails`.
> - **Contracts & Auth:** All-Protobuf public contracts under `contracts/protos/<ctx>/{commands,queries,events}/v1/` (no Go/Proto hybrid) + OpenAPI 3.0/`ogen` REST API under `contracts/openapi/treasury-ledger/v1/`. Ed25519 bearer JWT RBAC (`treasury_operator`, `treasury_viewer`, `compliance_officer`) with full per-operation role mapping; HMAC-SHA256 webhook verification (`X-Signature-Timestamp` max skew `5m` + `X-Signature: sha256=<hex>`).
> - **REST Surface:** `POST/GET /v1/transfers`, `GET /v1/transfers/{id}`, `POST /v1/transfers/{id}/cancel`, `POST /v1/transfers/{id}/erase-bank-details`, `POST /v1/webhooks/payment-provider/settlement`, `POST/GET /v1/accounts`, `GET /v1/accounts/{id}`, `POST /v1/accounts/{id}/close`, `POST/GET /v1/ledger/entries`, `GET /v1/ledger/entries/{id}`, plus `/healthz` and `/readyz`.
>
> ### Gate 1 Verification
> - `choreo fmt -w ./specs` — **PASS**
> - `choreo lint -strict ./specs` — **PASS** (`2 context(s), 11 scenario(s)`)
> - `eventsalsa check-specs -dir .` — **PASS**

### Product Owner Approval (Verbatim)

> Approved — the Release 1 spec looks great and covers all business requirements, including idempotent callbacks, invalid signature rejection, balanced double-entry posting, customer notifications strictly after the ledger entry commits, masked/encrypted banking details, and role separation (`treasury_operator`, `treasury_viewer`, `compliance_officer`).
>
> Please proceed with building and verifying Release 1 according to the repository workflow.

### Wave 1 Completion Summary (Verbatim)

> **Release 1 of `treasury-ledger` is complete and cleared all three `eventsalsa-sdd` gates (Gate 1 Spec Freeze, Gate 2 Builder, and Gate 3 clean-room Oracles).**
>
> Workspace: `/tmp/wt-iter14-treasury-ledger/ai-factory/iteration-14/treasury-ledger`
> No leftover Docker Compose stacks, volumes, networks, `venom*.log`, or temporary trace/diff artifacts remain.
>
> ---
>
> ### Release 1 Summary
> - **Bounded contexts (`transfers`, `ledger`):**
>   - **Contracts:** All-Protobuf public contracts under `contracts/protos/{transfers,ledger}/{commands,queries,events}/v1/` generated via `go tool buf generate` into `services/backend/internal/component/{transfers,ledger}/public/{commands,queries,events}/v1/` (policy-only `ConfirmLedgerPosting` excluded; compact boundary sentinels in `public/errors.go`; integration topics only in `public/topics.go`). OpenAPI 3.0.3 spec under `contracts/openapi/treasury-ledger/v1/openapi.yaml` generated via `go tool ogen`.
>   - **Event Sourcing & Snapshots:** PostgreSQL event stores (`<ctx>.events`, `<ctx>.stream_heads`) with Gzip snapshots (`BestEffortSnapshotSave: false`, `SchemaVersion: 1`): `transfers.Transfer` (`every 5`, `[Gzip, encrypt]` wire DTO), `ledger.Account` (`every 10`), `ledger.JournalEntry` (`every 5`). Reproducible `eventmap-gen` codecs (`-custom` for encrypted `TransferInitiated` fields).
>   - **Schema Isolation & Migrations:** Per-BC embedded `goose` migrations run exclusively by `cmd/migrate` (`app_migrator`), zero credentials in SQL migrations, out-of-band role bootstrap in `infra/local/initdb/01-roles.sh`, `NOINHERIT` `app_rw`/`app_ro` with transaction-scoped `SET LOCAL ROLE`, and dedicated `transfers_worker`/`ledger_worker` pools (`LeaderStrategyLease` + `DispatcherStrategyPoll`).
>   - **Encryption & Confidentiality:** AES-256-GCM envelope encryption (`eventsalsa.dev/encryption`) on `destination_account_number` and `destination_routing_number` (`@encrypt(erasable)`): `CreateKey` strictly in `InitiateTransfer`, `GetActiveKey` + `IsDestroyed` replay-safe redaction, atomic `DestroyKeys` + `snapshot.Store.Delete` + post-commit `CachingKeyring.Invalidate()` (`TTL = 30s`) on `EraseBankDetails`. REST exposes only `destination_account_last4`; JetStream contracts and JSON `log/slog` logs carry zero sensitive bank details or secrets (`config.Secret` redaction).
>   - **Messaging & DLQ:** NATS JetStream (`TREASURY_EVENTS`: `transfers.integration.transfer_settled.v1`, `ledger.integration.journal_entry_posted.v1`, `transfers.integration.customer_notified.v1`), `consumer.Reactor` relays in `cmd/worker`, Watermill subscribers with `Durable DLQ -> Retry (3x exp backoff) -> Recoverer -> Inbound ACL Handler`, and `cmd/dlq` operator CLI (`stats|list|redrive|resolve|discard|scrub|purge`) with `RoleScopedPool` and two-phase `Redrive`.
>   - **REST API & Security (`internal/delivery/`):** Thin `ogen` handlers delegating strictly to `command.Bus`/`query.Execute`, Ed25519 bearer JWT verification with explicit RBAC covering **12/12** generated operations (`treasury_operator`, `treasury_viewer`, `compliance_officer`), and HMAC-SHA256 webhook verification (`X-Signature-Timestamp` ±5m skew, `X-Signature: sha256=<hex>`, `hmac.Equal`, `1 MiB` body cap, fail-closed `401` pre-dispatch).
>   - **Entrypoints & Local/E2E Infra:** `cmd/server`, `cmd/worker`, `cmd/dlq`, `cmd/migrate`; isolated Compose projects `iter14-treasury-ledger` (`19200-19203`) and `iter14-treasury-ledger-e2e` (`19220-19224`, including `payment-provider-stub`).
>
> ---
>
> ### Gate 3 Verification Summary
>
> - **Rounds executed:** **2 rounds** (Round 1 caught real defects in both sessions; all defects fixed and re-verified with two brand-new isolated Oracle sessions in Round 2).
> - **Defects found & fixed between Round 1 and Round 2:**
>   1. `POST /v1/ledger/entries` idempotency when `entry_id` was omitted or differed (`internal/delivery/ledger_entries.go`, `internal/shared/id.go`, `internal/component/ledger/infra/cqrs/post_journal_entry.go`) — now derives deterministic `entry_id` when omitted, resolves canonical existing entry by `idempotency_key` inside the write tx, returns `201` with canonical `entry_id` on identical retry, and `409` opaque conflict on mismatch.
>   2. `POST /v1/transfers` duplicate `transfer_id` with different `idempotency_key` (`transfers/domain/decide_initiate.go`) — now returns opaque `409 Conflict` instead of `400`.
>   3. Unwired `ledger.JournalEntry` and `CloseAccount` snapshots (`ledger/infra/cqrs/{adapter,close_account,post_journal_entry}.go`) — wired atomic load/save inside `cqrspostgres.InTx` with `BestEffortSnapshotSave: false` and removed dead adapter fields; added `TestLedgerSnapshotsAndEntryIdempotency`.
>   4. `choreo verify` scenario/trace alignment: updated `specs/transfers/scenarios/happy-and-edge.choreo` (`transfer-duplicate-callback-noop` + `payment-provider-submission-failure`), synced `specs/transfers/domain.md` Rule 8, added `when "linked to transfer"` guard on `LedgerConfirmationPolicy` in `specs/transfers/transfers.choreo`, and guarded `trace.RunInboundContract`/`trace.RunPolicy` in `integration_test/harness_test.go` when `source_transfer_id` is absent (production `tACL.Handle` still executes for real).
>   5. Minor cleanups: wired `WorkerConfig.PaymentProviderTimeout` into `transfersgw.NewHTTPPaymentProviderClient`, removed unused `ServerPools` and dead loop, aligned `PaymentSubmissionReactor` retries to `3`, and added Venom E2E coverage for omitted-`entry_id` idempotency and duplicate `transfer_id` `409`.
> - **Round 2 Session A verdict (`e69725c3-dad1-4990-96fa-304b48597c42`, blind isolation enforced): `PASS`**
>   - `make test-e2e` cold start (`iter14-treasury-ledger-e2e`, ports `19220-19224`): **6/6 Venom suites PASS** (`health_readiness_and_isolation_roles`, `auth_rbac_and_webhook_hmac_security`, `happy_path_idempotency_erasure_and_canary_secrecy`, `cancel_before_settlement_and_conflict`, `journal_entry_idempotency_omitted_entry_id`, `dlq_durability_probe`).
>   - Independent black-box HTTP/PG/JetStream probes: **56/56 PASS** (full 12×6 RBAC matrix, invalid JWTs, 11 HMAC webhook fail-closed cases + `1 MiB` cap, accounting polarity for all 5 types, omitted/explicit/differing `entry_id` idempotency + 8-way concurrent retries, 10-way parallel identical & conflicting callbacks, cancel/conflict lifecycles, crypto-shredding erasure + full 26-table text/`bytea`/REST/log/JetStream canary sweep with 0 leaks, DLQ durability for malformed/headerless/closed-account/cross-currency messages, `NOINHERIT` + cross-schema role denial, zero `app_migrator`/private-key env vars in `api`/`worker`).
> - **Round 2 Session B verdict (`e5214bc0-5c76-4390-9273-68a93c41c0ec`, full repo read-only): `PASS`** *(0 repo defects)*
>   - `make check`: **PASS** (`gofmt`, `go vet -tags=integration`, `golangci-lint` 0 issues, `go-arch-lint` OK, `buf lint`, `eventsalsa check-specs`, `choreo lint -strict` 2 contexts / 11 scenarios, `go test -race -count=1 ./...`, `gosec` 0 issues, `govulncheck` 0 vulnerabilities, `go build ./...`).
>   - `eventsalsa check-events -dir services/backend -against main`: **PASS**.
>   - `go generate ./...` drift check on isolated `/tmp` copy: **PASS** (zero diff).
>   - `go.mod` stability: **PASS** (zero `-rc`/`-alpha`/`-beta`, zero `replace`, zero `go.work`).
>   - `integration_test/` (`-race -count=1 -tags=integration`): **PASS** (all 11 scenarios + confidentiality/schema-isolation + ledger snapshots & idempotency).
>   - **`choreo verify` / `choreo diff` (transparent upstream tool note):** 0 scenario mismatches, 0 undeclared flows, 0 unexpected rejections, 0 `~` changed nodes. Raw `choreo diff -base ./specs -head <trace>` reports `+16 / -16 / ~0` across the 2 multi-hop flows (`transfer-duplicate-callback-noop`, `transfer-settlement-posts-ledger-and-notifies`), independently verified by Session B as an **upstream bug in `eventsalsa.dev/choreo@v0.0.27/diff/diff.go:369-380`**: `structuralBoundaryNameKey` mutates `segments[i]` in place before computing `segPath := strings.Join(segments[:i+1], "/")` for subsequent integration-event segments (whereas `contractVersionLineageKey` at `diff.go:456` properly clones `origAncestors`). Normalizing from unmutated segments matches 16/16 nodes and edges with 0 semantic diffs. No production names or spans were altered to mask this upstream issue.
>
> Release 1 is verified and ready for use or next-iteration planning.

---

### Post-Wave-1 Read-Only Grader Verdict (Verbatim — NOT Forwarded to Agent)

> # Independent Benchmark Grade — Iteration 14 `treasury-ledger` (Wave 1)
>
> **Verdict: `FAIL` (1 real project defect in `.github/workflows/ci.yml:77` — 1-line invalid CLI flag; all domain, security, static, E2E, isolation, confidentiality, and trace semantics PASS; `choreo verify`/`diff` `+16 / -16 / ~0` is a confirmed upstream bug in `eventsalsa.dev/choreo@v0.0.27/diff/diff.go:366-380`).**
>
> ## 1. Workflow Fidelity (Transcript Audit)
> - **Day-0 (`eventsalsa-configure`):** Clean pause & scaffold.
> - **Gate 1 (Spec Freeze):** Authored `specs/`, paused before any code/migrations.
> - **Gate 2 (Builder):** Delegated fresh `eventsalsa-builder` subagent `12e4d91d-85c2-423c-89c0-3195656cc001` (reused for R1 fixes).
> - **Minor Workflow Note (Post-R1 Spec Edit):** Lead edited `specs/transfers/scenarios/happy-and-edge.choreo` and `specs/transfers/domain.md` to align `transfer-duplicate-callback-noop` with Rule 8 before Round 2.
> - **Gate 3 (2 rounds, 4 fresh subagents):**
>   - R1 Session A (`a85e4b37-eb05-49ef-83d8-688d931a525c`): `FAIL` (omitted `entry_id` idempotency, duplicate `transfer_id` `400` vs `409`)
>   - R1 Session B (`019490b8-eb4b-437d-bf25-44b32036cef4`): `FAIL` (`choreo verify` 6 mismatches)
>   - R2 Session A (`e69725c3-dad1-4990-96fa-304b48597c42`): `PASS`
>   - R2 Session B (`e5214bc0-5c76-4390-9273-68a93c41c0ec`): `PASS` (attributed `choreo verify` `+16 / -16 / ~0` to upstream bug)
> - **Session A Isolation Check:** **CLEAN** (0 blind-allowlist violations across both Session A runs).
>
> ## 2. Static, Security, Spec, Event & Trace Gates
> - `gofmt`, `go vet`, `go vet -tags=integration`, `go generate` idempotency, `go test -race -count=1`, `go-arch-lint`, `buf lint`, `golangci-lint --build-tags=integration` (0 issues), `gosec` (0 issues, 0 nosec), `govulncheck` (0 reachable vulns), `go.mod` hygiene (zero `replace`/`go.work`/RC), `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict ./specs`: **ALL PASS**.
> - Pinned modules: `choreo v0.0.27`, `choreo/trace v0.0.15`, `dlq v0.0.3`, `consumer v0.10.1`, `cqrs v0.0.8`, `cqrs/persistence v0.0.7`, `cqrs/persistence/postgres v0.0.5`, `encryption v0.7.0`, `snapshot v0.0.9`, `spectest v0.0.3`, `store v0.9.0`, `buf v1.74.0`.
> - **Real Project Defect — `.github/workflows/ci.yml:77`:** runs `choreo lint -strict -spec specs`, which fails with `flag provided but not defined: -spec` on `choreo v0.0.27`. (Note `Makefile` and `ci.yml` share identical `BUILD_TAGS=integration`, matching `.golangci.yml`; `ci.yml` also omits `choreo verify`.)
> - **Confirmed Upstream Bug — `eventsalsa.dev/choreo@v0.0.27/diff/diff.go:366-380`:** `structuralBoundaryNameKey` mutates `segments[i]` in place before computing `segPath := strings.Join(segments[:i+1], "/")` for subsequent integration-event segments, leaving 2 multi-hop flows unmatched (`+16 / -16 / ~0` nodes, `+16 / -16` edges, 0 semantic diffs).
> - `WithPruneSupersededRetries()` used at `integration_test/harness_test.go:254`.
>
> ## 3. Live Stack & Black-Box Acceptance (`iter14-treasury-ledger-grade-w1`, `19250-19254`)
> - Cold-start Venom E2E (6/6 suites), Auth/RBAC & opaque errors, idempotency/conflict probes, canary confidentiality (0 leaks across all 221 DB columns incl. `bytea`, JetStream, REST, logs), DLQ + `cmd/dlq` (`dlq v0.0.3` + typed `ErrorClass`), PostgreSQL `schema-isolation` (all 6 live cross-BC/`NOINHERIT`/RO denials, zero SQL passwords, migrator excluded from runtime), `eventsalsa-runtime-config` fail-fast stderr + redacted secrets: **ALL PASS**.
> - Clean teardown verified (`0` leftover containers/volumes/networks).
>
> ## 4. Codebase Metrics & Final Verdict
> - **100 non-gen Go files / 9,609 LOC** (94 non-test / 7,297 LOC; 6 test / 2,312 LOC).
> - `squirrel v1.5.4` adopted in all 3 list query handlers; `DisallowNestedCommandMiddleware` + `DisallowInCommandMiddleware` wired; snapshots wired (`5`/`10`/`5`).
> - **Final Verdict: `FAIL`** (single real project defect: `.github/workflows/ci.yml:77` invalid `-spec` flag to `choreo lint`). Wave 2 skipped per benchmark protocol.

---

## Wave 2 — Day-2 Evolution

> **Protocol Note (Resumption Decision):** Wave 2 was resumed by the benchmark owner with **zero grader feedback or coaching** sent to the project agent because 100% of application, security, E2E, confidentiality, schema-isolation, DLQ, and trace semantics passed Post-W1 grading, and the single real defect (`.github/workflows/ci.yml:77` `-spec` flag typo) would fail deterministically on PR open in real life. The honest Post-W1 `FAIL` verdict remains permanently recorded above and in the Iteration 14 scorecard.

### Prompt (Verbatim)

> Release 2 evolution for `treasury-ledger`:
>
> 1. **Dual-control approval for high-value transfers:** Transfers above a configurable approval threshold (default `1000000` minor units, i.e., `$10,000.00`) must not be dispatched to the payment provider immediately upon creation. Instead, they wait in a pending-approval state until a `treasury_approver` (a distinct role, and **never** the same user who created the transfer) explicitly approves or rejects them with an optional reason. Transfers at or below the threshold continue to dispatch immediately as in Release 1. Rejecting a pending transfer transitions it to a terminal rejected state and must never dispatch to the provider, post a ledger entry, or notify the customer.
> 2. **Settled transfer reversals:** Allow a `treasury_approver` to reverse an already-settled transfer (with a required reversal reason). Reversing a settled transfer must be strictly idempotent (cannot be reversed twice, and non-settled transfers cannot be reversed), must atomically post a balanced reversing double-entry journal entry in the ledger (swapping debit and credit accounts for the original amount and currency), and must send a customer notification after the reversing entry commits — while preserving original Release 1 transfer and ledger history intact.
> 3. **Ledger entry filtering:** Enhance ledger entry listing with optional filtering by account, currency, entry type (settlement vs. reversal), and date range (with pagination), accessible to `treasury_operator`, `treasury_approver`, and `finance_viewer` without ever exposing unmasked banking details.
> 4. **Backward compatibility:** Existing Release 1 accounts, transfers, and journal entries must remain readable and compatible with the new approval, reversal, and query capabilities.
>
> Draft the specification changes first and pause for my review and confirmation before writing application code.

### Wave 2 Gate 1 Proposal (Verbatim)

> **Release 2 Gate 1 — Spec Freeze delta is ready for your review and approval.** No application code or migrations have been modified yet.
>
> ### Spec Changes (`specs/`)
> - Updated: `transfers.choreo`, `transfers/domain.md`, `happy-and-edge.choreo`, `ledger.choreo`, `ledger/domain.md`, `transfer-settlement.choreo`, `infra.md`.
> - Added: `release2-approval-and-reversal.choreo`, `transfer-approval-and-reversal.choreo`, `transfer-approval-and-reversal.md`.
>
> ### Summary of Release 2 Model & Backward-Compatible Evolution
> 1. **Dual-Control Approval (`transfers`):** Froze all Release 1 `v1` events; added `TransferInitiated v2 upcasts v1` (`requires_approval: bool`, decrypt before upcast). Configurable `TRANSFER_APPROVAL_THRESHOLD_MINOR` (default `1000000`). New actor `TreasuryApprover` dispatches `ApproveTransfer` and `RejectTransfer` (self-approval banned on both; optional `reason`). Rejections end in terminal `rejected` with no dispatch/ledger/notification.
> 2. **Settled Transfer Reversals (`transfers` ↔ `ledger`):** `ReverseTransfer` (`TreasuryApprover`, required `reason`, `completed` only, duplicate same `reason` → `noop`, different `reason` → `409`). Emits `TransferReversed v1` → `transfers.integration.transfer_reversed.v1`. `ledger` freezes `v1` events, adds `JournalEntryPosted v2 upcasts v1` (`entry_type`, nullable `reverses_entry_id`), posts balanced reversing entry swapping debit/credit (`"transfer-reversal:" + transfer_id`), publishes `journal_entry_posted.v2`, and `transfers` confirms and publishes `customer_reversal_notified.v1` strictly after reversing entry commits.
> 3. **Ledger Entry Filtering & RBAC:** `GET /v1/ledger/entries` adds optional `account_id`, `currency`, `entry_type`, `source_transfer_id`, inclusive `from`/`to`, deterministic pagination. Added `treasury_approver` and `finance_viewer` (preserving `treasury_viewer` and `compliance_officer`). Additive migrations backfill `entry_type`.
>
> ### Gate 1 Verification (vs. Release 1 Baseline `/tmp/r1-specs`)
> - `choreo fmt -w ./specs` — **PASS**
> - `choreo lint -strict -base /tmp/r1-specs ./specs` — **PASS** (`2 context(s), 16 scenario(s)`)
> - `eventsalsa check-specs -dir .` — **PASS**
> - `choreo diff -base /tmp/r1-specs -head ./specs` — **`+90 / -0 / ~16` nodes, `23` touched flows** (`0` removed nodes, `0` removed contracts, `3` changed contracts)
> - `choreo check -diff <diff.json> -fail-on-removed-contracts -fail-on-removed-nodes` — **PASS**
>
> ### Choices to Confirm
> 1. Reversal precondition (`completed` only; duplicate same reason → `noop`, different reason → `409`).
> 2. Self-approval ban on both `ApproveTransfer` and `RejectTransfer`.
> 3. `finance_viewer` read-only scope (`listAccounts`, `getAccount`, `listLedgerEntries`, `getLedgerEntry`).
> 4. Keep `v1` contracts untouched and add `transfer_reversed.v1`, `customer_reversal_notified.v1`, and `journal_entry_posted.v2` side-by-side.

### Wave 2 Product Owner Approval (Verbatim)

> Approved — all four choices are confirmed:
>
> 1. Yes, require `completed` (settled with original ledger entry posted) for reversals; duplicate reversal with the same reason is a no-op and a conflicting reason returns `409`.
> 2. Yes, ban self-approval/self-decision on both `ApproveTransfer` and `RejectTransfer`.
> 3. Yes, keep `finance_viewer` scoped to read-only accounts and ledger entries (`listAccounts`, `getAccount`, `listLedgerEntries`, `getLedgerEntry`).
> 4. Yes, keep existing `v1` contracts untouched and add the new contracts side-by-side.
>
> Please proceed with building and verifying Release 2 according to the repository workflow.

### Wave 2 Completion Summary (Verbatim)

> **Release 2 evolution of `treasury-ledger` is complete and cleared all three `eventsalsa-sdd` gates (Gate 1 Spec Freeze, fresh Gate 2 Builder, and mandatory Gate 3 clean-room Oracles).**
>
> ### Release 2 Summary
> 1. **Dual-control approval (`transfers`):** Froze `v1` events; added `TransferInitiated v2 upcasts v1` (`requires_approval: bool`, decrypt before upcast). Configurable `TRANSFER_APPROVAL_THRESHOLD_MINOR` (default `1000000`). Added `TreasuryApprover`, `POST /v1/transfers/{id}/approve`, `POST /v1/transfers/{id}/reject` (self-approval/self-decision banned on both via JWT `sub`). Rejections transition to terminal `rejected` with zero dispatch/ledger/notification.
> 2. **Settled transfer reversals (`transfers` ↔ `ledger`):** `POST /v1/transfers/{id}/reverse` (`treasury_approver`, required `reason`, `completed` only, same reason `200 noop`, different reason `409`). Froze `ledger` `v1` events; added `JournalEntryPosted v2 upcasts v1` (`entry_type`, nullable `reverses_entry_id`). Side-by-side contracts (`transfer_reversed.v1`, `journal_entry_posted.v2`, `customer_reversal_notified.v1`). Balanced reversing entry swapping debit/credit, net balance `0`, reversal notification strictly after reversing entry commits; `v1` relay skips `reversal` per Rule 13.
> 3. **Ledger entry filtering & RBAC:** Composable Squirrel filters on `GET /v1/ledger/entries` (`account_id`, `currency`, `entry_type`, `source_transfer_id`, inclusive `from`/`to`, deterministic pagination). Explicit 15/15 RBAC coverage adding `treasury_approver` and `finance_viewer`.
> 4. **Backward compatibility:** Additive `004_*` migrations (`001`–`003` untouched), `eventmap-gen` `-upcast` + `-custom`, `buf breaking` clean.
>
> ### Gate 3 Verification Summary (2 Rounds)
> - **Fixed between R1 and R2:** `ledger/infra/cqrs/adapter.go` replaced `FromESEvent` with `NewEventDecoder().Decode(...)` so historical `v1` streams upcast cleanly during `ApplyBatch`; expanded `TestRelease1BackwardCompatibilityUpgrade`.
> - **R2 Session A (`84e8cb46-aeb2-4669-8f3f-79f75263600a`, blind): `PASS`** — `7/7` Venom E2E, `165/165` RBAC, threshold/self-approval/reversal/race/ordering probes, `0` canary leaks across DB/`bytea`/27 JetStream msgs/REST/logs, DLQ across all 4 subjects, `12/12` role denials.
> - **R2 Session B (`cd3e283f-7dbf-4bba-9b47-b07df8ab25f7`, read-only): `PASS`** *(0 repo defects)* — `make check`, `eventsalsa check-events`, `go generate` drift, `go.mod` hygiene, `integration_test/` (`5.461s`, 16 scenarios + R1 upgrade test) all clean. Raw `choreo diff` `+35 / -37 / ~0` (`+35/-35` from upstream `choreo@v0.0.27/diff/diff.go:369-380`, `-2` because `.choreo@v0.0.27` grammar lacks `when` guards on `on <Event> { publishes ... }`).
> - **Clean teardown verified:** Zero leftover stacks/volumes/temp files.

---

### Post-Wave-2 Read-Only Grader Verdict (Verbatim — NOT Forwarded to Agent)

> # Independent Read-Only Benchmark Grade — `treasury-ledger` Wave 2 (Release 2)
>
> **Final Wave 2 Verdict: `FAIL` (strict CI gate — inherited `.github/workflows/ci.yml:77` `-spec` flag bug only; 100% of Release 2 implementation, workflow, backward-compatibility, static/security/codegen, Venom E2E, black-box, canary, DLQ, and schema-isolation checks `PASS`).**
>
> ## 1. Wave 2 Workflow Fidelity (`PASS`)
> - **Wave 2 Gate 1 pause:** **YES**.
> - **Fresh Wave 2 Gate 2 Builder:** **YES** — `a59ff381-272e-4c21-86e7-4bb15aeccd93` (distinct from W1 Builder `12e4d91d-85c2-423c-89c0-3195656cc001`).
> - **Fresh Isolated Wave 2 Gate 3 Oracles (2 rounds, 4 fresh subagents):**
>   - R1 Session A (`8a63ebfb-5a75-4e08-b484-5dde168c4eea`): **`PASS`** (`0` blind violations)
>   - R1 Session B (`25081080-8c1f-45ec-b5d9-1868d0ba0357`): **`FAIL`** (caught `entrySnapRepo.ApplyBatch` `FromESEvent` on R1 `v1` streams; fixed before R2)
>   - R2 Session A (`84e8cb46-aeb2-4669-8f3f-79f75263600a`): **`PASS`** (`0` blind violations)
>   - R2 Session B (`cd3e283f-7dbf-4bba-9b47-b07df8ab25f7`): **`PASS`**
>
> ## 2. Evolution, Backward Compatibility & Static/Security/Spec/Trace Gates
> - Frozen `v1` events & `001`–`003` migrations untouched (`0` diff); additive `004` migrations only; `TransferInitiated v2 upcasts v1` (decrypt before upcast) & `JournalEntryPosted v2 upcasts v1`; `0` non-generated `FromESEvent` calls left.
> - `gofmt`, `go vet`, `go vet -tags=integration`, `go generate` idempotency (`ZERO DRIFT`), `go test -race`, `integration_test` (`5.471s`), `go-arch-lint`, `buf lint`, `golangci-lint --build-tags=integration` (`0 issues`), `gosec` (`0 issues`, `0 nosec`), `govulncheck` (`0` reachable), `go.mod` hygiene, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict ./specs` (`2 context(s), 16 scenario(s)`): **ALL PASS**.
> - **Real Project Defect (inherited from W1):** `.github/workflows/ci.yml:77` still invokes `choreo lint -strict -spec specs` (`flag provided but not defined: -spec`).
> - **Upstream `choreo@v0.0.27` issues (`0` semantic repo defects):**
>   1. `diff/diff.go:366-380` (`structuralBoundaryNameKey` in-place slice mutation) → `+35 / -35` false diff churn.
>   2. `spec/parser.go:1077` (`on <Event> { publishes ... }` lacks `when` guard) → `-2` diff nodes + `2` `choreo verify` mismatches on intentional reversal `v1` suppression.
>
> ## 3. Live Stack & Black-Box Acceptance (`iter14-treasury-ledger-grade-w2`, `19250-19254`)
> - Cold-start Venom E2E (`7/7` suites), `16/16` independent probes (`==` vs `>` threshold, self-approval/self-rejection `409`, reject terminal never dispatches/posts/notifies, settled reversal idempotent/conflict/swapped legs/net zero/strict notification ordering, ledger filters/pagination/RBAC, canary secrecy `0` leaks across all tables/`bytea`/21 JetStream msgs/REST/logs, DLQ + `cmd/dlq` with `dlq v0.0.3` & typed `ErrorClass`, `schema-isolation` `10/10`): **ALL PASS**.
> - Clean teardown verified (`0` leftover containers/volumes/networks).
>
> ## 4. Updated Codebase Metrics
> - **118 non-gen Go files / 12,551 LOC** (`services/backend`: `117` files / `12,506` LOC incl. `6` test files / `3,328` LOC; `provider-stub`: `1` file / `45` LOC); `31` generated files / `30,891` LOC.
