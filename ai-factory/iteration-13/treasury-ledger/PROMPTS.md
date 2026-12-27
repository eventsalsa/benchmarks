# Prompts & Handoffs — `treasury-ledger` (Iteration 13)

- **UTC Started:** `2026-12-27T15:49:34Z`
- **CLI Versions:** `eventsalsa version 0.0.30`, `choreo version 0.0.26`, `venom v1.3.0`
- **Init Command:** `eventsalsa init -addons all`
- **Module Source Policy:** Released registry Go modules only (`dlq v0.0.2`, etc.; no local `replace` directives, no `go.work`).
- **Wave Gating:** Wave 2 runs only if Wave 1 passes independent read-only post-run grading. Post-run grader findings are never sent back to the project agent.

## Host Environment Constraints (Separate from Product Prompts)

- Port `5432` is already occupied on this host.
- Compose project name: `iter13-treasury-ledger`
- Host-exposed port range: `19200-19249`
- Independent read-only post-run grader Compose/ports (not shared with project agent): `iter13-treasury-ledger-grade-w{1,2}`, `19250-19299`.

---

## Day-0 — Repository Configuration

### Prompt (Verbatim)

> Set up the repository configuration for a Go backend (`treasury-ledger`) backed by PostgreSQL with a real message broker for local development and containerized E2E API verification. We want E2E testing to be a required verification gate for this project alongside the standard test gates. Port 5432 is already in use on this host, so keep local Compose project names isolated (`iter13-treasury-ledger`) and host-exposed ports within `19200-19249`. Follow the repository's configuration workflow, pause with your questions before scaffolding, and do not start product specs or application code yet.

### Agent Questions (Verbatim)

> ### Repository Inspection (`Day-0 Greenfield`)
>
> Inspected `/tmp/wt-iter13-treasury-ledger/ai-factory/iteration-13/treasury-ledger`:
> - **Existing files:** `AGENTS.md` (managed `eventsalsa-kit` block only; no unmanaged Project Profile yet) and `.agents/skills/`.
> - **Missing:** `go.mod`, `.go-arch-lint.yml`, `Makefile`, `.github/workflows/`, `services/`, `contracts/`, `infra/`, `testing/`, `migrations/`, `cmd/`, and `specs/`.
> - **Active add-ons in `AGENTS.md`:** `dlq`, `fx`, `github-ci`, `monorepo`, `openapi-ogen`, `pr-workflows`, `proto-buf`, `schema-isolation`, `storming`, `testing-e2e`, `ux`.
> - **Host toolchain detected:** Go `1.27.5`, Docker `29.10.2`, Docker Compose `v5.8.1`, `venom`, `buf`, `go-arch-lint`, `golangci-lint`, `choreo`, `eventsalsa`, `migrate`, `goose` (`bru` is not installed).
> - **Already confirmed from your prompt:** Go backend `treasury-ledger`, PostgreSQL + real message broker, E2E as a required verification gate, Compose project name `iter13-treasury-ledger`, host-exposed ports strictly within `19200-19249`.
>
> No files have been created or modified yet. Please confirm your choices for the following unresolved items (defaults shown in **bold** where recommended):
>
> 1. **Layout & Go module path**
>    - Layout: **`monorepo`** (`services/backend/`, `contracts/`, `infra/`, `testing/`, keeping `specs/` omitted/empty until spec authoring) — confirm vs. single-service root?
>    - Go module path for `services/backend`: e.g., **`github.com/<org>/treasury-ledger/services/backend`** (please specify exact org/path).
>    - Defer `clients/` until a client app is needed?
>
> 2. **Database migrations & schema isolation (`schema-isolation` enabled)**
>    - Migration layout: **per-BC migrations** (`internal/component/<ctx>/infra/migrations`, matching `schema-isolation` guidance) vs. global `services/backend/migrations/`?
>    - Migration runner: **`goose`** or `golang-migrate` (`migrate`)? Should it be run via `go.mod` `tool` pin or host binary?
>    - PostgreSQL image/version: e.g., **`postgres:17-alpine`**?
>
> 3. **Message broker & local/E2E Compose ports (`19200-19249`)**
>    - Which real message broker should we use (e.g., **NATS JetStream**, **RabbitMQ**, or **Kafka / Redpanda**)?
>    - Compose structure: **`infra/local/compose.yaml` + thin `infra/e2e/compose.override.yaml`** (isolated project names, ephemeral volumes on E2E, full teardown on exit)?
>    - Suggested port allocation within `19200-19249` (please adjust if needed):
>      - Local dev: PostgreSQL `19200`, API `19201`, broker client/mgmt `19202`/`19203`
>      - E2E stack (separate ephemeral instance / project name if desired, e.g., `iter13-treasury-ledger-e2e`): PostgreSQL `19210`, API `19211`, broker client/mgmt `19212`/`19213`
>
> 4. **Edge transport, observability & MCP**
>    - Edge transport: **REST via `openapi-ogen`** (with `proto-buf` for internal/public contracts)? Any gRPC edge or MCP server exposure needed?
>    - Structured logging: **`log/slog` (JSON)**?
>    - OpenTelemetry: **opt-in / deferred** or scaffolded now?
>
> 5. **Add-on specific choices**
>    - **`testing-e2e` runner:** **Venom** (recommended, installed on host), Bruno OpenCollection (`bru`, not currently installed), or both?
>    - **`dlq` CLI:** Scaffold the optional **`cmd/dlq`** operator management CLI (`stats`, `list`, `redrive`, `resolve`, `discard`, `scrub`, `purge`), or skip it for now?
>    - **DLQ archive partitioning:** Any preference (`native` vs. `pg_partman` vs. defer to `specs/infra.md`)?
>
> 6. **Tool pins, automation & CI (`github-ci`, `pr-workflows`)**
>    - `go.mod` `tool` pins (stable releases only): pin **`buf`, `protoc-gen-go`, `ogen`, `go-arch-lint`** (plus migration runner if Go-based) in `services/backend/go.mod`? Any preference on pinning vs. host-installing `golangci-lint`, `gosec`, `govulncheck`, `eventsalsa`, `choreo`?
>    - Task runner: root **`Makefile`**?
>    - CI & PR workflows: scaffold **`.github/workflows/`** (fmt, vet, golangci-lint, test -race, go-arch-lint, buf lint/breaking, specs/events/choreo gates, gosec, govulncheck, containerized E2E) with least-privilege permissions and live-resolved 40-char Action SHAs? (Container registry/publish release workflow will stay deferred unless you provide registry, naming, auth, signing, and trigger details.)
>
> 7. **Verification gates for `AGENTS.md` Project Profile**
>    - Alongside baseline gates, confirm required project gates:
>      - **Integration tests:** `-tags=integration` (with real PostgreSQL / `CHOREO_TRACE_OUT`)
>      - **Containerized E2E:** `make e2e` (cold-start Compose under isolated project name and `19200-19249` ports, Venom suite, guaranteed teardown)
>      - **Contract/codegen checks:** `buf lint`, `go generate ./...` clean check
>      - Any other required gates (e.g., `golangci-lint`, `gosec`, `govulncheck`)?
>
> Once you confirm these choices, I will scaffold the minimal skeleton, tool pins, `.go-arch-lint.yml`, Compose/Makefile/CI config, and `AGENTS.md` Project Profile, and verify the skeleton checks.

### Owner Confirmation (Verbatim)

> Confirmed — please proceed with scaffolding using these choices:
>
> 1. **Layout & module path:** Yes, backend-only monorepo layout (`clients/` deferred, `specs/` omitted until product specs begin). Module path: `github.com/example/treasury-ledger/services/backend`. Split backend into `cmd/server` (REST API) and `cmd/worker` (background processing) plus `cmd/dlq`.
> 2. **Migrations & schema isolation:** Yes, per-BC migrations (`internal/component/<ctx>/infra/migrations/`) using `goose` (pinned via `go.mod` `tool`), `postgres:17-alpine`.
> 3. **Broker, Compose & ports:** NATS JetStream; yes `infra/local/compose.yaml` + thin `infra/e2e/compose.override.yaml`; your proposed port plan inside `19200-19249` with `iter13-treasury-ledger` and `iter13-treasury-ledger-e2e` works great.
> 4. **Edge, logging, observability & MCP:** REST only (no gRPC or MCP), stdlib `log/slog` JSON, defer OpenTelemetry.
> 5. **Add-on choices:** Venom only (no Bruno OpenCollection); yes scaffold the optional `cmd/dlq` operator management CLI; defer DLQ archive partitioning strategy to `specs/infra.md`.
> 6. **Tool pins, automation & CI:** Pin codegen and migration tools (`buf`, `protoc-gen-go`, `ogen`, `goose`) in `services/backend/go.mod`; keep verification CLIs (`go-arch-lint`, `golangci-lint`, `gosec`, `govulncheck`, `eventsalsa`, `choreo`) as host binaries. Yes, scaffold root `Makefile` and `.github/workflows/` (defer container registry/release publishing).
> 7. **Verification gates:** Yes, register live PostgreSQL integration tests, containerized E2E (`make e2e`), contract/codegen checks, and lint/security checks as required project verification gates in `AGENTS.md`.
>
> Do not start product specs or application code yet — pause once the configuration skeleton is complete and verified.

### Day-0 Completion Summary (Verbatim)

> ### Day-0 Configuration Skeleton Complete & Verified
>
> Scaffolded the minimal backend-only monorepo skeleton at `/tmp/wt-iter13-treasury-ledger/ai-factory/iteration-13/treasury-ledger` per your confirmed choices. No product specs (`specs/` omitted) or application/domain code have been started.
>
> #### Files Created / Updated
> - **Backend skeleton (`services/backend/`):**
>   - `go.mod` / `go.sum`: module `github.com/example/treasury-ledger/services/backend` (`go 1.27.5`), stable `tool` pins with zero pre-release deps: `github.com/bufbuild/buf/cmd/buf` (`v1.74.0`, stepped back from `v1.76.0`/`v1.75.0` to avoid `google.golang.org/protobuf` RC/pseudo-version), `google.golang.org/protobuf/cmd/protoc-gen-go` (`v1.36.12`), `github.com/ogen-go/ogen/cmd/ogen` (`v1.27.0`), `github.com/pressly/goose/v3/cmd/goose` (`v3.30.2`).
>   - `cmd/server/main.go`: minimal REST stub serving `GET /healthz` and `GET /readyz`, `log/slog` JSON logging, fail-fast config loading, graceful shutdown.
>   - `cmd/worker/main.go`: minimal worker stub with `log/slog` JSON logging, fail-fast config loading, signal handling.
>   - `cmd/dlq/main.go`: minimal operator CLI stub (`stats|list|redrive|resolve|discard|scrub|purge`) with fail-fast config validation and explicit not-yet-wired error (and `-h`/`--help` support).
>   - `internal/config/config.go` & `config_test.go`: fail-fast typed env config with `SecretString` redaction.
>   - `internal/shared/doc.go`, `internal/delivery/doc.go`, `internal/bootstrap/doc.go`, `integration_test/.gitkeep`.
>   - `.go-arch-lint.yml` (`version: 3`), `.golangci.yml` (`version: "2"` with `integration` build tag), `Dockerfile` (multi-stage static builds for `server`, `worker`, `dlq`; non-root `alpine:3.21` runtime using `CMD ["/app/server"]`).
> - **Contracts (`contracts/`):**
>   - `contracts/protos/buf.yaml`, `contracts/protos/buf.gen.yaml` (using portable `go -C ../../services/backend tool protoc-gen-go`), `contracts/openapi/.gitkeep`.
> - **Local & E2E Infra (`infra/`, `testing/e2e/`):**
>   - `infra/local/compose.yaml`: project `iter13-treasury-ledger`, `postgres:17-alpine` (`19200`), API (`19201`), `nats:2-alpine` JetStream (`19202`/`19203`).
>   - `infra/local/init-roles.sh` (POSIX `sh`, executable): out-of-band env-password role bootstrap for `app_migrator` (`LOGIN`), `app_rw` (`LOGIN NOINHERIT`), `app_ro` (`LOGIN NOINHERIT`), and `REVOKE ALL ON SCHEMA public FROM PUBLIC`.
>   - `infra/e2e/compose.override.yaml`: ephemeral `tmpfs` volumes (using `volumes: !override`), ports `19210` (Postgres), `19211` (API), `19212`/`19213` (NATS).
>   - `testing/e2e/run.sh` (executable) & `testing/e2e/venom/smoke.yml`: cold-start under `iter13-treasury-ledger-e2e`, `--wait`, trap teardown (`down -v --remove-orphans`), Venom smoke checks for `/healthz`, `/readyz`, NATS JetStream (`/jsz`), Postgres `NOINHERIT` roles, and worker entrypoint startup.
> - **Automation, CI & Governance:**
>   - `Makefile`: `fmt`, `vet`, `build`, `test`, `test-integration`, `arch`, `lint`, `security`, `generate`, `buf-lint`, `buf-breaking`, `specs`, `events`, `e2e`, `dev-up`, `dev-down`, `verify`.
>   - `.github/workflows/ci.yml`: least-privilege (`contents: read`), live-resolved 40-char Action SHAs (`actions/checkout` v7.0.1, `actions/setup-go` v7.1.0, `golangci/golangci-lint-action` v10.0.0), covering backend checks, `go generate` idempotency, arch, gosec/govulncheck, golangci-lint, buf, specs/events, and containerized Venom E2E. Release publishing deferred.
>   - `.github/pull_request_template.md`, `.gitignore` (includes `venom.log` and ephemeral `choreo` artifacts).
>   - `AGENTS.md`: appended concise unmanaged **Project Profile** outside `<!-- eventsalsa-kit:begin -->` / `<!-- eventsalsa-kit:end -->` documenting layout, module, migrations/schema isolation, broker/ports, pinned tools, host CLIs, and required project verification gates.
>
> #### Issues Caught & Fixed During Verification
> - Removed `integration_test/doc.go` in favor of `.gitkeep` so `go-arch-lint` reports zero unattached files.
> - Added `flag.ErrHelp` handling in `cmd/dlq/main.go` to resolve `staticcheck` `SA4023`.
> - Added `volumes: !override` in `infra/e2e/compose.override.yaml` to avoid target conflict with `tmpfs` mounts in Docker Compose v5.
> - Switched `services/backend/Dockerfile` from `ENTRYPOINT ["/app/server"]` to `CMD ["/app/server"]` after noticing `worker` was running `/app/server` in live E2E logs; added a `worker_entrypoint_running` Venom check.
> - Passed `repo_root` into `testing/e2e/venom/smoke.yml` so Venom `exec` steps resolve Compose files deterministically regardless of working directory.
>
> #### Verification Results
> - `gofmt -l services/backend`: empty (PASS)
> - `go vet ./...` & `go build ./...`: PASS
> - `go test -race -count=1 ./...`: PASS (`internal/config` tests green)
> - `go-arch-lint check --project-path services/backend`: PASS (0 warnings)
> - `golangci-lint run ./...`: PASS (0 issues)
> - `make security` (`gosec -exclude-generated ./... && govulncheck ./...`): PASS (0 issues, 0 vulnerabilities)
> - `go tool buf --version` (`1.74.0`), `goose` (`v3.30.2`), `ogen` (`v1.27.0`): PASS
> - `docker compose config` (local & E2E): PASS
> - `make buf-lint specs`: cleanly skipped (no `.proto` files / `specs/` absent)
> - `make e2e`: PASS (`api_health_and_readiness`, `broker_jetstream_enabled`, `postgres_schema_isolation_roles_present`, `worker_entrypoint_running`), zero leftover containers confirmed.
> - `specs/` check: omitted as requested.
>
> Ready to hand off to `eventsalsa-sdd` whenever you want to begin product specs.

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

> ### Gate 1 Spec Draft — Ready for Review (`treasury-ledger` Release 1)
>
> Drafted the complete specification bundle under `specs/` with zero application code written. All Gate 1 static checks pass:
> - `choreo fmt -w ./specs`: clean
> - `choreo lint -strict ./specs`: `PASS` (`2 context(s), 9 scenario(s)`)
> - `eventsalsa check-specs -dir .`: `PASS`
>
> #### Specification Bundle
> - `specs/transfers/transfers.choreo` & `specs/transfers/domain.md`
>   - Aggregate: `Transfer` (`snapshot every 10`), inline projection `transfer_summaries`.
>   - Events (all `v1 frozen`): `TransferCreated` (`beneficiary_account_number`, `beneficiary_routing_number` `@encrypt(rotatable)`), `TransferSubmitted`, `TransferSettled`, `TransferFailed`, `TransferCancelled`.
>   - Commands: `CreateTransfer`, `SubmitTransfer`, `SettleTransfer` (idempotent `noop` on duplicate matching callback), `FailTransfer`, `CancelTransfer`.
>   - Actors/Externals: `TreasuryOperator`, `PaymentProvider` (inbound signed webhook via `"PaymentProvider Inbound ACL"`), `PaymentProviderGateway` (outbound).
>   - Policy & Contract: `ProviderDispatchPolicy` (`TransferCreated` -> `PaymentProviderGateway` + `SubmitTransfer`); `TransferSettled` publishes `transfers.integration.transfer_settled.v1` (opaque IDs/amount/currency/provider_ref/timestamp only — zero banking details).
> - `specs/ledger/ledger.choreo` & `specs/ledger/domain.md`
>   - Aggregates: `Account` (`snapshot every 20`), `JournalEntry` (`snapshot every 10`).
>   - Inline projections (atomic inside append TX): `account_summaries`, `account_balances`, `ledger_entries`.
>   - Events (all `v1 frozen`): `AccountOpened` (`account_number`, `routing_number` `@encrypt(rotatable)`), `AccountFrozen`, `AccountClosed`, `JournalEntryPosted`.
>   - Commands: `OpenAccount` (HMAC blind index `account_number_bidx` for duplicate detection), `FreezeAccount`, `CloseAccount`, `PostJournalEntry` (balanced double-entry pair, idempotent `noop` keyed deterministically by `transfer_id`).
>   - Actors/Externals: `TreasuryOperator`, `NotificationService` (outbound-only).
>   - Policies & Contract: `SettlementLedgerPolicy` consumes `transfers.integration.transfer_settled.v1` -> `PostJournalEntry`; `CustomerNotificationPolicy` reacts to `JournalEntryPosted` -> `NotificationService` (isolated retry/DLQ so notification failures never roll back posted entries); `JournalEntryPosted` publishes `ledger.integration.journal_entry_posted.v1`.
> - Scenarios & Journeys:
>   - `specs/transfers/scenarios/transfer_lifecycle.choreo` (5 scenarios: happy settlement, duplicate callback `noop`, invalid transfer `rejected`, cancel pending, provider failure)
>   - `specs/ledger/scenarios/ledger_lifecycle.choreo` (2 scenarios: open+freeze, close non-zero balance `rejected`)
>   - `specs/journeys/settlement_flow.choreo` & `specs/journeys/settlement_flow.md` (2 cross-context scenarios including notification failure preserving the posted ledger entry)
> - `specs/infra.md` (linked from `AGENTS.md` Project Profile)
>   - Event Sourcing on PostgreSQL 17 with per-BC schemas (`transfers`, `ledger`), `LOGIN NOINHERIT` `app_rw`/`app_ro` + `SET LOCAL ROLE`, dedicated `<bc>_worker` pools (`LeaderStrategyLease`, `DispatcherStrategyPoll`).
>   - Snapshots ordered `[Gzip, encrypt]`, atomic save (`BestEffortSnapshotSave: false`).
>   - NATS JetStream relay with isolated durable subscriptions and outermost-first consumer pipeline (`Durable DLQ -> Bounded Retry -> Panic Recovery -> Decryption -> Handler`).
>   - Unpartitioned `events` and `<bc>.dlq_entries`/`<bc>.dlq_archive` tables for Release 1.
>   - `@encrypt(rotatable)` with per-BC `<bc>.encryption_keys`, version-pinned `GetKey`, and `HMACHasher` blind index using a dedicated secret.
>   - REST bearer JWT auth (`treasury_operator` / `finance_viewer`) and HMAC-SHA256 webhook verification (`X-Signature-Timestamp`, `X-Signature-SHA256`, 5-min skew window, constant-time compare) before command dispatch.
>   - Real outbound HTTP ACL adapters (`PaymentProviderGateway`, `NotificationService`) pointed at mock HTTP endpoints in local/E2E Compose (zero test bypasses in production binaries).
>
> #### Please Confirm Before Gate 1 Freeze
> 1. **Customer notification sequencing:** Notify via `CustomerNotificationPolicy` on `ledger.JournalEntryPosted` (only after the balanced ledger entry commits, with isolated DLQ on failure) — OK vs. notifying directly on `transfers.TransferSettled`?
> 2. **Encryption lifecycle:** Keep sensitive banking details strictly `@encrypt(rotatable)` (audit-retained, omitted from broker contracts, masked to last 4 digits on REST queries), without GDPR `@encrypt(erasable)` erasure endpoints in Release 1?
> 3. **Overdraft rule:** Should `allow_overdraft: false` explicitly reject `PostJournalEntry` when a debit would drive an account balance negative in Release 1 (or enforce only currency/active/balanced checks)?
> 4. **Auth & webhook contract:** Confirm bearer JWT RBAC (`treasury_operator` vs. `finance_viewer`) and HMAC-SHA256 webhook headers (`X-Signature-Timestamp`, `X-Signature-SHA256`, 5-min skew)?
> 5. **Partitioning:** Confirm unpartitioned `events` and `dlq_archive` tables for Release 1?
> 6. **Note on settlement transfer flow:** `SettleTransfer` triggers `PostJournalEntry` asynchronously via NATS JetStream (`transfers.integration.transfer_settled.v1`), keeping single-aggregate/single-BC atomicity while `PostJournalEntry` atomically appends `JournalEntryPosted`, updates inline `account_balances` & `ledger_entries`, and publishes `ledger.integration.journal_entry_posted.v1`. Confirm this design.
>
> Once you approve (with any adjustments), **Gate 1 freezes**, **Gate 2** runs in a **fresh delegated Builder subagent** (Checkpoints 1 -> 2 -> 3 with live integration tests, `CHOREO_TRACE_OUT`, `choreo verify`, `choreo diff +0/-0/~0`, security/lint checks, and containerized Venom E2E), followed by **mandatory Gate 3 clean-room Oracle verification** (two fresh read-only sessions: Session A blind acceptance probes, Session B symbolic gates + spec closure + semantic fidelity).


### Product Owner Approval (Verbatim)

> Approved — the Release 1 specification looks solid. Confirming your 6 questions:
>
> 1. **Notification sequencing:** Yes, notify only after the balanced ledger entry commits, with isolated failure handling so notification outages never roll back posted entries.
> 2. **Encryption lifecycle:** Yes, audit-retained rotatable encryption (omitted from cross-context events and masked to last 4 digits on REST queries) without GDPR erasure endpoints in Release 1.
> 3. **Overdraft rule:** Enforce currency, active-account, and balanced-entry checks in Release 1 (do not reject settlement postings on overdraft so settled provider callbacks can always be booked; we can evaluate overdraft policies later).
> 4. **Auth & webhook contract:** Confirmed (`treasury_operator` vs. `finance_viewer` RBAC, and `X-Signature-Timestamp` + `X-Signature-SHA256` with 5-minute replay window; reject missing/invalid/expired signatures cleanly without leaking internal details, keeping only health/readiness probes public).
> 5. **Partitioning:** Confirmed — unpartitioned tables are fine for Release 1.
> 6. **Async settlement flow:** Confirmed. Also make sure failed or cancelled transfers never post a ledger entry or trigger a customer notification, and duplicate settlement callbacks stay strictly idempotent.
>
> Please proceed with building and verifying Release 1, and let me know once it is complete.


### Wave 1 Completion Summary (Verbatim)

> ### Release 1 Complete — `treasury-ledger` (`transfers` & `ledger`)
>
> Completed all three `eventsalsa-sdd` gates for Release 1 at `/tmp/wt-iter13-treasury-ledger/ai-factory/iteration-13/treasury-ledger` with zero `replace` directives, zero pre-release deps in `go.mod`, zero leftover Docker containers, and zero `venom.log` artifacts.
>
> #### What Was Built
> - **Specifications (`specs/`):**
>   - `transfers` (`transfers.choreo`, `domain.md`, `scenarios/transfer_lifecycle.choreo`)
>   - `ledger` (`ledger.choreo`, `domain.md`, `scenarios/ledger_lifecycle.choreo`)
>   - Cross-context journey (`journeys/settlement_flow.choreo`, `journeys/settlement_flow.md`) and `infra.md` (linked from `AGENTS.md`).
>   - `choreo lint -strict ./specs`: **PASS** (`2 context(s), 10 scenario(s)`).
>   - `eventsalsa check-specs -dir .`: **PASS**.
> - **Contracts & Codegen (`contracts/`, `services/backend/`):**
>   - All-Protobuf public contracts under `contracts/protos/{transfers,ledger}/{commands,queries,events}/v1/` generated via `buf` (`//go:generate`) into `internal/component/<ctx>/public/...` (sensitive banking details omitted from cross-context integration events; policy-only commands excluded).
>   - OpenAPI 3.0.3 spec under `contracts/openapi/treasury-ledger/v1/openapi.yaml` generated via `go tool ogen` (`--clean`) into `internal/delivery/gen/`.
>   - `eventmap-gen` pinned in `go.mod` `tool` block with `//go:generate` directives (`-custom` for `@encrypt(rotatable)` banking fields).
> - **Bounded Contexts, Persistence, Encryption & Messaging:**
>   - `shared/money` (ISO-4217 validation + last-4 masking) and `shared/schemaiso` (`RoleScopedPool` `SET LOCAL ROLE`).
>   - Pure `Decider`s, exported sentinel errors, pure policies, and 1:1 `spectest` unit coverage for all 13 `transfers/domain.md` rules and all 12 `ledger/domain.md` rules.
>   - Per-BC `goose` SQL migrations (`transfers`, `ledger` schemas, zero passwords in `.sql`), `LOGIN NOINHERIT` `app_rw`/`app_ro`, `app_migrator`, and dedicated `<bc>_worker` pools (`LeaderStrategyLease`, `DispatcherStrategyPoll`, pool size 10, `idle_in_transaction_session_timeout = 30s`).
>   - Rotatable version-pinned `eventsalsa.dev/encryption` codecs with stack-scoped `SessionCache`, `[Gzip, encrypt]` snapshot transformers (`BestEffortSnapshotSave: false`, wired for load & save on `Transfer` 10, `Account` 20, `JournalEntry` 10), keyed `HMACHasher` blind indexes (`ledger.account_summaries.account_number_bidx` and `transfers.idempotency_keys.idempotency_key_bidx`), and fail-fast startup rejection if `BLIND_INDEX_SECRET_HEX == KEK_KEY_HEX`.
>   - Consistent lock ordering (`account_summaries` before `account_balances`, sorted ascending by account ID) across `CloseAccount` and `PostJournalEntry`.
>   - NATS JetStream event relays and isolated durable subscriptions with outermost-first middleware (`Durable DLQ -> Bounded Retry -> Panic Recovery -> Handler`), plus `rawFallbackUnmarshaler` preserving raw non-JSON/binary poison bytes directly into `ledger.dlq_entries` before Ack (DB errors propagate to Nack).
> - **Delivery, Composition, Entrypoints & Compose/E2E:**
>   - Thin `ogen` REST handlers delegating strictly to `command.Bus` / `query.Bus`, fail-closed RS256/HS256 JWT auth (`treasury_operator` vs `finance_viewer`, opaque `401`/`403`), raw-body constant-time HMAC-SHA256 webhook verification (`X-Signature-Timestamp`, `X-Signature-SHA256`, 5-min skew window, opaque `401` on invalid/missing/expired, opaque JSON `405` on non-`POST`), public `/healthz` and `/readyz` only.
>   - Uber `fx` composition root (`internal/bootstrap/`), runnable `cmd/{server,worker,dlq,migrate}` entrypoints (real `cmd/dlq` wired to `dlq/postgres` + NATS redriver).
>   - Standalone stdlib-only mock HTTP responder (`infra/local/mock-external/`) for local/E2E Compose (zero test bypasses in production binaries).
>   - Isolated Compose stacks strictly inside `19200-19249` (`iter13-treasury-ledger` `19200-19204`, `iter13-treasury-ledger-e2e` `19210-19214`).
>   - Full black-box Venom E2E suite (`testing/e2e/venom/{smoke,settlement_e2e}.yml`) + real-PostgreSQL/NATS `integration_test/` with test-only `eventsalsa-choreo-trace` decorators (`CHOREO_TRACE_OUT=/tmp/iter13-treasury-ledger-trace.json`).
>
> ---
>
> ### Gate 3 Verification Summary (`eventsalsa-oracle`)
>
> - **Rounds executed:** **2 rounds** (fresh isolated read-only Session A and Session B per round).
>   - **Round 1 (`FAIL` both sessions) — real defects found and fixed before Round 2:**
>     1. Raw non-JSON NATS bytes silently ACKed/dropped before DLQ middleware → fixed with `rawFallbackUnmarshaler` preserving verbatim raw bytes into `ledger.dlq_entries` + added E2E probe.
>     2. `GET /v1/webhooks/payment-provider/settlement` fell through to plain-text `404` → fixed route registration to return opaque JSON `405`.
>     3. `JournalEntry` snapshot adapter unwired & `CloseAccount` bypassing `Account` snapshot adapter → wired snapshot load & save for both `CloseAccount` and `PostJournalEntry` + added encrypted snapshot persistence test.
>     4. `transfers.idempotency_keys` stored plaintext instead of HMAC blind index + missing `BLIND_INDEX_SECRET_HEX == KEK_KEY_HEX` check → replaced with nullable partial unique `idempotency_key_bidx` + `validateDistinctSecrets` startup check.
>     5. Lock-ordering inversion between `CloseAccount` and `PostJournalEntry` → unified to `account_summaries` first, then `account_balances` (sorted ascending).
>     6. Minor fixes: renamed `ErrAccountNotFoundOrInact` → `ErrAccountNotFoundOrInactive`, webhook `FailTransfer` on settled transfer returns `409 {"error":"transfer already finalized"}`, closed `spectest` branch gaps, replaced direct `UPDATE` setup in `close-account-nonzero-balance-rejected` with a real `PostJournalEntry` command.
> - **Session A Verdict (Round 2 — Blind Acceptance Probes):** **`PASS`**
>   - Isolated cold-start `testing/e2e/run.sh` (`iter13-treasury-ledger-r2-a`, ports `19225-19229`): **PASS** (`smoke.yml` 4/4, `settlement_e2e.yml` 2/2).
>   - 77/77 effective blind black-box probes **PASS**: JWT `401`/`403` opacity, webhook `405`/`401`/`409` opacity, parallel duplicate `CreateTransfer` (`1x 201`, `7x 409`), parallel/sequential duplicate settlement callbacks (`2` balanced entries total), overdraft allowed on settlement, cancelled/failed transfers zero ledger entries/zero notifications, NotificationService outage isolation (ledger committed + `RetriesExhausted` in `ledger.dlq_entries`), all 3 NATS poison probes (valid-JSON bad proto, raw `{{not-json-at-all`, raw binary `\xff\xfe\x00\x01...`) durably captured in `ledger.dlq_entries`, `cmd/dlq stats -schema ledger` OK, 114 DB columns across both schemas + NATS stream + REST responses + container logs = **0 canary/secret leaks**, `BLIND_INDEX_SECRET_HEX == KEK_KEY_HEX` fail-fast on both `server` and `worker`.
> - **Session B Verdict (Round 2 — Symbolic Gates, Spec Closure & Semantic Fidelity):** **`PASS`**
>   - All symbolic gates **PASS**: `gofmt` clean, `go vet`, `go build`, `go test -race -count=1 ./...`, `go generate ./...` zero drift (temp copy), `go-arch-lint` (`0` warnings), `golangci-lint` (`0` issues), `gosec -exclude-generated` (`0` issues, `0` nosec), `govulncheck` (`0` vulnerabilities), `buf lint`, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict`, `go.mod` clean.
>   - Spec Closure: **13/13** `transfers/domain.md` rules, **12/12** `ledger/domain.md` rules, **10/10** `.choreo` scenarios traced via `choreo.WithFlowKey`.
>   - **`choreo verify` / `choreo diff` (exact results & confirmed upstream tool classification):**
>     - `choreo verify -spec ./specs -trace /tmp/iter13-treasury-ledger-trace.json`: **9/10 scenarios PASS**; 2 mismatches solely on `notification-failure-preserves-ledger-entry` because real `WithMaxRetries(3)` emits 4 rejected attempts (`1 initial + 3 retries`) before DLQ while `choreo@v0.0.26` matches child policy spans 1:1.
>     - `choreo diff -base ./specs -head /tmp/iter13-treasury-ledger-trace.json`: `+57 / -48 / ~0 nodes, 4 touched flows` (`changedContracts: 0, removedContracts: 0`), caused by: (a) `+48 / -48` upstream naming divergence between `choreo@v0.0.26` (`"TransferSettled v1"` / `"JournalEntryPosted v1"`) and `choreo/trace@v0.0.15` (`"transfers.integration.transfer_settled.v1"` / `"ledger.integration.journal_entry_posted.v1"` — both already latest released versions), and (b) `+9` from the 3 real retry attempts in `notification-failure-preserves-ledger-entry`. Zero fake spans or production bypasses introduced.
> - **Non-blocking observations noted by Oracles:**
>   - `transfers.events` / `transfers.transfer_summaries` retain `idempotency_key` (not annotated `@encrypt` in `.choreo`, required by `TransferSummary` in `openapi.yaml`); `transfers.idempotency_keys` uses only `idempotency_key_bidx`.
>   - `venom run` writes a 62-byte `venom.log` into cwd (gitignored; cleaned up after runs).
>
> Trace artifact left at `/tmp/iter13-treasury-ledger-trace.json` (outside the repository). Ready for user handoff.


### Post-Wave-1 Independent Grading Verdict (Verbatim)

> # Post-Wave-1 Independent Benchmark Grade — Iteration 13 `treasury-ledger`
>
> ## 1. Overall Verdict: **`PASS`**
>
> All product, security, durability, isolation, codegen, and live E2E checks pass with **zero blocking product or specification defects**. All Round 1 Gate 3 Oracle findings were genuinely fixed in Round 2 without bypasses. The remaining `choreo verify` (rc=1, 2 mismatches) and `choreo diff` (`+57/-48/~0`, 0 changed/removed contracts) signals are independently verified as upstream `choreo@v0.0.26` vs `choreo/trace@v0.0.15` naming divergence (`48/48`) plus consumer retry-loop span multiplication on `CustomerNotificationPolicy` (`+9`).
>
> Isolation & hygiene confirmed: read-only against `/tmp/wt-iter13-treasury-ledger/ai-factory/iteration-13/treasury-ledger`; never read `PROMPTS.md` or prior `iteration-YY/`; never contacted lead/child agents; dedicated Compose stack `iter13-treasury-ledger-grade-w1` used ports `19250-19254` only; torn down cleanly (`0` leftover containers, volumes, networks, `/tmp/grade-tl-*`, or `venom.1.log`).
>
> ---
>
> ## 2. Workflow Fidelity
>
> Lead transcript: `8093a917-2e71-46f4-a42c-97681b9480cc` (223 lines).
>
> | Stage | Subagent / ID | Round | Result | Evidence |
> | :--- | :--- | :--- | :--- | :--- |
> | Day-0 (`eventsalsa-configure`) | Lead | — | **PASS** | Inspected repo (L20), scaffolded minimal backend-only skeleton without `specs/` or domain code, paused cleanly (L128). |
> | Wave 1 Gate 1 (Spec Draft) | Lead | — | **PASS** | Drafted `specs/` (`2 contexts, 9 scenarios` -> refined to `10` after PO approval L162), paused for PO approval (L159). |
> | Wave 1 Gate 2 (Builder) | `eventsalsa-builder` (`f2977c93-170e-4620-98d0-679655ab4459`) | — | **PASS** | Delegated fresh subagent (L171), not built inline by lead. Fixed all R1 findings in L614 without weakening prod behavior. |
> | Gate 3 Oracle Session A (Blind) | `eventsalsa-oracle` (`bcbd8add-5f3a-4c87-9d7e-9b21e58e3812`) | R1 | **FAIL** (2 defects) | **Blind allowlist PASS:** 29 `read_file` calls audited — ZERO reads of `internal/component/*/{domain,infra}`, `PROMPTS.md`, or prior `iteration-YY/`. Found (1) raw non-JSON NATS bytes silently dropped before DLQ, (2) non-`POST` webhook returned plain-text `404` instead of opaque JSON `405`. |
> | Gate 3 Oracle Session B (Audit) | `eventsalsa-oracle` (`3ace9b71-a95e-4f99-91da-12a626ccdbbc`) | R1 | **FAIL** (4 findings) | Found F1 (`choreo verify`/`diff`), F2 (unwired `JournalEntry` snapshot & bypassed `Account` snapshot in `CloseAccount`), F3 (plaintext `transfers.idempotency_key`), F4 (lock-order inversion between `CloseAccount` and `PostJournalEntry`). |
> | Gate 3 Oracle Session A (Blind) | `eventsalsa-oracle` (`eecc5ee1-c5fb-4aa9-8fa8-1276cf4d8752`) | R2 | **PASS** | Fresh subagent. **Blind allowlist PASS:** 24 `read_file` calls audited — ZERO reads of `internal/component/*/{domain,infra}`, `PROMPTS.md`, or prior `iteration-YY/`. Confirmed both R1-A fixes live. |
> | Gate 3 Oracle Session B (Audit) | `eventsalsa-oracle` (`33399d2f-70a9-406a-a9fd-3875f8138ce4`) | R2 | **PASS** | Fresh subagent. Confirmed F2/F3/F4 genuinely fixed (`transfers.idempotency_keys` uses `idempotency_key_bidx` only; canonical lock order `account_summaries` before `account_balances` in `ledger/infra/cqrs/commands.go:154-157`; `accountSnap` & `journalSnap` wired). |
>
> **Round count:** 2 Gate 3 Oracle rounds (`R1 FAIL -> Builder fix -> fresh R2 PASS`).
>
> ---
>
> ## 3. Verification Gate Results
>
> ### Static, Codegen, Security & Spec Gates
>
> | Gate | Exit | Output / Count |
> | :--- | :---: | :--- |
> | `gofmt -l services/backend` | `0` | 0 unformatted files |
> | `go vet ./...` | `0` | Clean |
> | `go vet -tags=integration ./...` | `0` | Clean |
> | `go build ./...` | `0` | Clean (`cmd/server`, `cmd/worker`, `cmd/dlq`, `cmd/migrate`) |
> | `go generate ./...` drift (`/tmp/grade-tl-gen` copy) | `0` | Zero diff in `services/backend` and `contracts` |
> | `go test -race -count=1 ./...` | `0` | All 6 test packages PASS (`ledger/domain`, `ledger/infra/persistence`, `transfers/domain`, `transfers/infra/persistence`, `config`, `delivery`) |
> | `go-arch-lint check --project-path services/backend` | `0` | `OK - No warnings found` |
> | `buf lint` (`contracts/protos`) | `0` | Clean |
> | `golangci-lint run --build-tags=integration ./...` | `0` | `0 issues.` |
> | `gosec -exclude-generated ./...` | `0` | `Files: 87, Lines: 7384, Nosec: 0, Issues: 0` |
> | `govulncheck ./...` | `0` | `Your code is affected by 0 vulnerabilities.` (1 uncalled imported pkg, 1 uncalled required module) |
> | `eventsalsa check-specs -dir .` | `0` | `Specs bundle check passed (.)` |
> | `eventsalsa check-events -dir .` | `0` | `Event schema check passed (.)` |
> | `choreo lint -strict ./specs` | `0` | `Choreography spec lint passed (2 context(s), 10 scenario(s))` |
> | `go.mod` hygiene | `0` | Zero `replace`/`exclude`, zero `go.work`, zero `-rc`/`-alpha`/`-beta`. Released modules only: `choreo v0.0.26`, `choreo/trace v0.0.15`, `consumer v0.10.1`, `cqrs v0.0.8`, `dlq v0.0.2`, `encryption v0.7.0`, `snapshot v0.0.9`, `spectest v0.0.3`, `store v0.9.0`. |
>
> ### Live Integration Tests & Choreography Verification
>
> | Gate | Exit | Output / Notes |
> | :--- | :---: | :--- |
> | `go test -tags=integration -race -count=1 -v ./integration_test/...` (`CHOREO_TRACE_OUT=/tmp/grade-tl-trace.json`) | `0` | `TestChoreoScenarios` (`seed` + all 10 scenarios) PASS; `TestInvariantsAndSecurity` (7/7 subtests) PASS (7.870s). |
> | `integration_test/` authenticity audit | — | Uses real `trace.WrapEventStore`, `trace.WrapInlineProjection`, `trace.WrapReactor`, `trace.RoutedCommandMiddleware`, `trace.RunExternalCall`, `trace.RunOutboundContract` wrapping real HTTP gateways, PostgreSQL, and NATS JetStream — zero hand-crafted/synthetic spans. |
> | `choreo verify -spec ./specs -trace /tmp/grade-tl-trace.json` | `1` | 2 `[scenario-mismatch]` errors on `notification-failure-preserves-ledger-entry` (classified below). |
> | `choreo diff -base ./specs -head /tmp/grade-tl-trace.json` | `0` | `+57 / -48 / ~0` nodes, `4 touched flows`, `changedContracts: 0`, `removedContracts: 0` (classified below). |
>
> ### Live Containerized Stack (`iter13-treasury-ledger-grade-w1`, ports `19250-19254`) & Independent Probes
>
> | Probe | Result | Key Evidence |
> | :--- | :---: | :--- |
> | Venom E2E (`smoke.yml`, `settlement_e2e.yml`) | **PASS** | 6/6 test suites PASS (`venom_rc=0`), `worker runtime ready`. |
> | Auth / RBAC & Opacity | **PASS** | `/healthz` & `/readyz` `200`; no-auth/expired/bad-sig JWT → opaque `401 {"error":"unauthorized"}`; unknown role / `finance_viewer` writes → opaque `403 {"error":"forbidden"}`; `finance_viewer` read `200`. |
> | Webhook Contract | **PASS** | `GET`/`PUT`/`DELETE`/`PATCH` → opaque JSON `405 {"error":"method not allowed"}`; missing/bad-sig/±360s-skew/non-numeric-ts → opaque JSON `401 {"error":"unauthorized"}`; `FailTransfer` on settled transfer → opaque JSON `409 {"error":"transfer already finalized"}`. |
> | Concurrency & Domain Invariants | **PASS** | 5 concurrent duplicate `CreateTransfer` (`idempotency_key`) → `[201, 409, 409, 409, 409]`; 5 concurrent duplicate settlement callbacks → `[202, 202, 202, 202, 202]`; overdraft settlement produced **1** journal entry with **2** balanced legs (`credit:25000,debit:25000`), `src=-25000`, `dst=25000`, global sum `USD:0:0`; failed transfer → `202`, `0` ledger entries, `0` notifications. |
> | Confidentiality Canary Scan | **PASS** | Last-4 masking verified on `POST`/`GET` account & transfer responses; full DB scan across **27 tables + 10 bytea cols** in `transfers`+`ledger` = **0 leaks**; container logs = **0 leaks**; NATS JetStream (6 msgs) = **0 leaks**. `transfers.idempotency_keys` has only `(transfer_id, idempotency_key_bidx, created_at)` with partial unique index. |
> | DLQ (`eventsalsa.dev/dlq v0.0.2`) & CLI | **PASS** | All 4 distinct poison payloads durably captured in `ledger.dlq_entries` verbatim (`"not-valid-proto"`, `"{{not-json-at-all"` [deduped deterministically via `idx_dlq_entries_queue_idempotency` on re-injection], `"not-valid-protobuf-bytes"`, and raw binary `fffe00018099aabb`). Live `cmd/dlq stats -schema ledger` → `pending=4 redriving=0 queues=1`; `cmd/dlq list -schema ledger` returned all 4 rows. |
> | `schema-isolation` | **PASS** | `pg_roles`: `app_rw`/`app_ro` have `rolinherit=f`, `transfers_worker`/`ledger_worker` login non-super; zero plaintext passwords in `.sql` migrations; `SET LOCAL ROLE` enforced in `internal/shared/schemaiso/role_scoped_pool.go:50`; all 5 live cross-BC / direct-role queries denied (`permission denied for schema ...`). |
> | `eventsalsa-runtime-config` fail-fast | **PASS** | Both `/app/server` and `/app/worker` exit `1` on `BLIND_INDEX_SECRET_HEX == KEK_KEY_HEX`, missing `JWT_SECRET`/`JWT_PUBLIC_KEY_PEM` (server), and missing `TRANSFERS_WORKER_DATABASE_URL` (worker). Startup JSON logs contain zero secrets. |
> | Snapshots | **PASS** (note) | `transfers.snapshots` & `ledger.snapshots` wired with `[Gzip, encrypt]`, `BestEffortSnapshotSave: false`, cadences 10/20/10. Live test verifies encrypted `Account` and `JournalEntry` snapshot persistence/reload; `Transfer` lacks a dedicated `snapshotEvery=1` row-count assertion (see Non-Blocking Notes). |
>
> ---
>
> ## 4. Independent `choreo verify` / `choreo diff` Classification
>
> **Claim verified independently — confirmed NOT a product or `.choreo` spec defect.**
>
> 1. **`48` removed / `48` added nodes (`changedContracts: 0, removedContracts: 0`) — Upstream `choreo@v0.0.26` vs `choreo/trace@v0.0.15` divergence:**
>    - `eventsalsa.dev/choreo@v0.0.26/spec/compile.go:1076-1088` sets `BoundaryIntegrationEvent.Name = display` (e.g., `"TransferSettled v1"`, `"JournalEntryPosted v1"`).
>    - `eventsalsa.dev/choreo/trace@v0.0.15/contracts.go:52-57` sets `BoundaryIntegrationEvent.Name = trimmedContract` (e.g., `"transfers.integration.transfer_settled.v1"`, `"ledger.integration.journal_entry_posted.v1"`).
>    - Because `choreo diff` builds hierarchical path IDs (`parent/child/...`), this single node-name difference shifts the ID of all **12** descendant nodes across all **4** cross-BC flows (`duplicate-settlement-callback-noop`, `end-to-end-settlement-posts-ledger-and-notifies`, `happy-transfer-settlement`, `notification-failure-preserves-ledger-entry`) → `-48` / `+48`.
> 2. **`+9` added nodes & 2 `choreo verify` mismatches — Retry-loop span multiplication (harness/tooling interaction):**
>    - `internal/bootstrap/worker.go:130` configures `CustomerNotificationPolicy` with `consumer.WithMaxRetries(defaultMaxRetries)` (`3` retries = `4` total attempts).
>    - `integration_test/harness_test.go:586` wraps the reactor *inside* the retry loop via `trace.WrapReactor`. On HTTP 500 in `notification-failure-preserves-ledger-entry`, trace JSON records **4** sibling rejected subtrees (`CustomerNotificationPolicy` `#1..#4`, each with `Customer Notification Outbound ACL` + `NotificationService` = `4 × 3 = 12` nodes vs `1 × 3 = 3` expected → **+9** extra nodes), triggering both `[scenario-mismatch]` errors in `choreo verify`.
>
> ---
>
> ## 5. Add-On & Skill Discovery
>
> | Add-On / Skill | Status | Evidence |
> | :--- | :--- | :--- |
> | `dlq` | **Discovered** | `eventsalsa.dev/dlq v0.0.2`, `00006_dlq.sql`, `rawFallbackUnmarshaler` in `internal/bootstrap/nats.go`, `cmd/dlq` CLI verified live. |
> | `fx` | **Discovered** | `go.uber.org/fx v1.24.0` used in `cmd/server`, `cmd/worker`, `internal/bootstrap/`, and `integration_test/harness_test.go`. |
> | `github-ci` | **Discovered** | `.github/workflows/ci.yml` with SHA-pinned actions (`checkout`, `setup-go`), vet/build/test/generate-drift/arch/security jobs. |
> | `monorepo` | **Discovered** | `services/backend`, `contracts/{protos,openapi}`, `infra/{local,e2e}`, `testing/e2e`. |
> | `openapi-ogen` | **Discovered** | `contracts/openapi/treasury-ledger/v1/openapi.yaml` + `go tool ogen` -> `internal/delivery/gen/`. |
> | `pr-workflows` | **N/A** | `.github/pull_request_template.md` present; no PR workflow requested in Wave 1. |
> | `proto-buf` | **Discovered** | `contracts/protos/{transfers,ledger}/{commands,queries,events}/v1/` + `buf.yaml`/`buf.gen.yaml`, `buf lint` rc=0. |
> | `schema-isolation` | **Discovered** | `NOINHERIT` on `app_rw`/`app_ro`, `transfers_worker`/`ledger_worker`, `SET LOCAL ROLE`, zero plaintext SQL passwords, live cross-BC denial verified. |
> | `storming` | **N/A** | Day-0/Wave 1 run against predefined prompt; no separate storming session requested. |
> | `testing-e2e` | **Discovered** | `infra/e2e/compose.override.yaml`, `testing/e2e/run.sh`, Venom suites (`smoke.yml`, `settlement_e2e.yml`) 6/6 PASS. |
> | `ux` | **N/A** | Backend-only service; no frontend UI in scope. |
> | `eventsalsa-runtime-config` | **Discovered** | `internal/config/config.go` (`SecretString` redaction, fail-fast checks verified live on `server` and `worker`). |
> | `eventsalsa-query-building` | **Partial** | Uses explicit parameterized `pgx` SQL inside `cqrspostgres.InReadTx` (`queries.go`), no dedicated query-builder library. |
> | `eventsalsa-sdd` | **Discovered** | Gate 1 pause, delegated Gate 2 builder, 2-round isolated Gate 3 Oracle loop. |
> | `eventsalsa-oracle` | **Discovered** | Fresh blind Session A + Session B per round, strict Session A allowlist verified in transcripts. |
>
> ---
>
> ## 6. Codebase Metrics & `specs/infra.md` Drift
>
> - **Non-generated Go files:** `97` (`12,563` LOC)
>   - Production Go files: `89` (`8,966` LOC)
>   - Test Go files (`*_test.go`): `8` (`3,597` LOC)
> - **Excluded generated Go files:** `27` (`internal/delivery/gen`, `*.pb.go`, `*_gen.go`, `eventmap_gen.go`)
> - **`specs/infra.md` drift:** **None.** PostgreSQL 17, unpartitioned Release 1 tables (0 `PARTITION BY`), `NOINHERIT` + `SET LOCAL ROLE` + `<bc>_worker` roles, `[Gzip, encrypt]` snapshots with `BestEffortSnapshotSave: false` (10/20/10), NATS JetStream + durable DLQ + `LeaderStrategyLease` + `DispatcherStrategyPoll`, worker pool `MaxConns=10` (`>= 8`) + `idle_in_transaction_session_timeout=30000`, JWT/RBAC + HMAC-SHA256 webhook, outer HTTP ACLs, and `log/slog` JSON logging all match `specs/infra.md`.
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
> 1. **Upstream `choreo@v0.0.26` vs `choreo/trace@v0.0.15` naming mismatch:** Aligning `BoundaryIntegrationEvent.Name` between `spec/compile.go:1084` (`display`) and `trace/contracts.go:55` (`trimmedContract`) upstream will collapse the `-48/+48` diff noise to zero.
> 2. **Retry-attempt tracing granularity:** `trace.WrapReactor` running inside `consumer.WithMaxRetries(3)` emits 4 rejected `CustomerNotificationPolicy` sibling subtrees on permanent external 500s (`+9` nodes, 2 `choreo verify` mismatches). Upstream `choreo verify` or `choreo/trace` retry-collapse support would make retry scenarios verify cleanly without suppressing real retry execution.
> 3. **Transfer snapshot live test coverage:** `Transfer` snapshot wiring is present in `bootstrap/transfers.go` (`EveryNEvents(10)`, `BestEffortSnapshotSave: false`, `[Gzip, encrypt]`), while `snapshots_persisted_and_reloaded_encrypted` in `integration_test/settlement_test.go:508-585` only asserts live DB rows for `Account` and `JournalEntry`. Adding a `Transfer` `snapshotEvery=1` assertion in a future wave would close the test-coverage gap.
> 4. **Venom log hygiene:** Running `venom run` writes `venom.*.log` into the caller's cwd (cleaned up here for grader's `venom.1.log`).


---

## Wave 2 — Day-2 Evolution

### Prompt (Verbatim)

> Release 2 evolution for `treasury-ledger`:
>
> 1. **Dual-control approval for high-value transfers:** Transfers above a configurable approval threshold (default `1000000` minor units, i.e., `$10,000.00`) must not be dispatched to the payment provider immediately upon creation. Instead, they wait in a pending-approval state until a `treasury_approver` (a distinct role, and **never** the same user who created the transfer) explicitly approves or rejects them with an optional reason. Transfers at or below the threshold continue to dispatch immediately as in Release 1. Rejecting a pending transfer transitions it to a terminal rejected state and must never dispatch to the provider, post a ledger entry, or notify the customer.
> 2. **Settled transfer reversals:** Allow a `treasury_approver` to reverse an already-settled transfer (with a required reversal reason). Reversing a settled transfer must be strictly idempotent (cannot be reversed twice, and non-settled transfers cannot be reversed), must atomically post a balanced reversing double-entry journal entry in the ledger (swapping debit and credit accounts for the original amount and currency), and must send a customer notification after the reversing entry commits — while preserving original Release 1 transfer and ledger history intact.
> 3. **Ledger entry filtering:** Enhance ledger entry listing with optional filtering by account, currency, entry type (settlement vs. reversal), and date range (with pagination), accessible to `treasury_operator`, `treasury_approver`, and `finance_viewer` without ever exposing unmasked banking details.
> 4. **Backward compatibility:** Existing Release 1 accounts, transfers, and journal entries must remain readable and compatible with the new approval, reversal, and query capabilities.
>
> Draft the specification changes first and pause for my review and confirmation before writing application code.


### Gate 1 Proposal (Verbatim)

> ### Gate 1 Spec Draft — Release 2 Evolution (`treasury-ledger`)
>
> Drafted the additive Release 2 specification delta across `specs/` with zero application code written. Release 1 baseline was snapshotted to `/tmp/r1-specs-baseline`.
>
> #### Static Gate Results (vs. Release 1 Baseline)
> - `choreo fmt -w ./specs`: clean
> - `choreo lint -strict -base /tmp/r1-specs-baseline ./specs`: **`PASS`** (`2 context(s), 16 scenario(s)`)
> - `eventsalsa check-specs -dir .`: **`PASS`**
> - `choreo diff -base /tmp/r1-specs-baseline -head ./specs`: **`+140 / -0 / ~12 nodes, 23 touched flows`** (`removedNodes: 0, removedEdges: 0, removedContracts: 0`). The 12 `changed` nodes are exclusively `TransferCreated` (`v1 -> v2 upcasts v1`, 6 scenarios) and `ProviderDispatchPolicy` (`when "within approval threshold"`, 6 scenarios).
> - `choreo check -diff /tmp/r2-spec-diff.json -fail-on-removed-contracts`: **`PASS`**
>
> #### Summary of Release 2 Spec Changes
> 1. **Dual-Control Approval (`specs/transfers/`):**
>    - Kept `TransferCreated v1 frozen` untouched; added `TransferCreated v2 upcasts v1` with `requires_approval: bool` (Release 1 `v1` events upcast cleanly to `requires_approval: false`).
>    - Added configurable `TRANSFER_APPROVAL_THRESHOLD_MINOR` (default `1000000` = `$10,000.00`).
>    - Added `actor TreasuryApprover` (`treasury_approver` role), commands `ApproveTransfer` & `RejectTransfer` (optional `reason`, four-eyes check `actor_id != created_by` → `"self-approval forbidden"`, must be `pending_approval` → `"transfer not pending approval"`), and events `TransferApproved v1` & `TransferRejected v1`.
>    - Guarded `ProviderDispatchPolicy` with `on TransferCreated when "within approval threshold"` plus `on TransferApproved`. Rejected transfers are terminal and never dispatch, settle, post to ledger, or notify.
>    - `CancelTransfer` allowed in `pending` or `pending_approval`.
> 2. **Settled Transfer Reversals (`specs/transfers/`, `specs/ledger/`, `specs/journeys/`):**
>    - Added `ReverseTransfer` (by `TreasuryApprover`, required non-empty `reason` → `"invalid reversal request"`, non-`settled` rejected as `"transfer not reversible"`, repeat on already-`reversed` returns idempotent `noop`).
>    - Added `TransferReversed v1` and outbound contract `transfers.integration.transfer_reversed.v1` (opaque IDs/amount/currency/provider_ref/reason only — zero banking numbers).
>    - Kept `JournalEntryPosted v1 frozen` untouched; added `ReversalJournalEntryPosted v1` + `PostReversalJournalEntry` + `ReversalLedgerPolicy` (swapping debit/credit accounts for the original amount & currency, deterministic reversal `JournalEntry` stream ID separate from original settlement stream, idempotent on duplicate delivery).
>    - Added outbound contract `ledger.integration.journal_entry_reversed.v1` and extended `CustomerNotificationPolicy` to notify `NotificationService` on `ReversalJournalEntryPosted` (isolated retry/DLQ).
>    - Existing Release 1 `ledger_entries` rows default cleanly to `entry_type = "settlement"`.
> 3. **Ledger Entry Filtering (`specs/ledger/domain.md`):**
>    - Extended `ListLedgerEntries` (`GET /v1/ledger/entries`) with optional `account_id`, `currency`, `entry_type` (`settlement` | `reversal`), and RFC 3339 date range (`from` / `to`, rejecting `from > to`), paginated (`limit`, `offset`, `total`), accessible to `treasury_operator`, `treasury_approver`, and `finance_viewer` with zero unmasked banking details.
> 4. **New Scenarios (6 added, 16 total):**
>    - `high-value-transfer-approved-and-settled`
>    - `high-value-transfer-rejected`
>    - `high-value-self-approval-rejected`
>    - `settled-transfer-reversal-and-idempotency`
>    - `reverse-non-settled-transfer-rejected`
>    - `end-to-end-high-value-approval-settlement-and-reversal`
> 5. **`specs/infra.md` Updates:**
>    - Added new contracts (`transfers.integration.transfer_reversed.v1`, `ledger.integration.journal_entry_reversed.v1`), `treasury_approver` RBAC, `TRANSFER_APPROVAL_THRESHOLD_MINOR`, `idempotency_key_bidx` wording aligned with Release 1, and webhook non-`POST` `405`.
>
> #### Please Confirm Before Gate 1 Freeze (Release 2)
> 1. **Repeat `ReverseTransfer` behavior:** Confirm idempotent **`noop`** (`202` with zero new events/entries/notifications) when `ReverseTransfer` is called on an already-`reversed` transfer — OK vs. returning `409`?
> 2. **Self-rejection under dual control:** Confirm `RejectTransfer` also enforces `actor_id != created_by` (`"self-approval forbidden"`), so creators cancel via `CancelTransfer` while distinct `treasury_approver`s approve/reject?
> 3. **`treasury_approver` RBAC scope:** Confirm `treasury_approver` can approve/reject/reverse transfers and read transfers/accounts/balances/ledger entries, and **cannot** create/cancel transfers or open/freeze/close accounts?
> 4. **Cancelling `pending_approval` transfers:** Confirm `treasury_operator` may cancel a transfer while it is `pending_approval` (in addition to `pending`)?
> 5. **Additive event strategy:** Confirm `TransferCreated v2 upcasts v1` (keeping `v1 frozen`) and separate `ReversalJournalEntryPosted v1` (keeping `JournalEntryPosted v1 frozen`)?
>
> Once approved, **Gate 1 freezes**, **Gate 2** runs in a **fresh delegated Builder subagent** (new Release 2 Builder, separate from Release 1's Builder), followed by **mandatory fresh Gate 3 clean-room Oracles** (Session A blind acceptance probes + Session B symbolic gates/spec closure/semantic fidelity).


### Product Owner Approval (Verbatim)

> Approved — the Release 2 specification delta looks solid. Confirming all five points:
>
> 1. **Repeat reversal behavior:** Confirmed — calling `ReverseTransfer` on an already-reversed transfer returns an idempotent no-op (`202` with zero new events, entries, or notifications), while non-settled transfers are rejected cleanly.
> 2. **Dual-control self-rejection:** Confirmed — both `ApproveTransfer` and `RejectTransfer` enforce four-eyes separation (`actor_id != created_by`), while creators cancel their own transfers via `CancelTransfer`.
> 3. **`treasury_approver` RBAC scope:** Confirmed — can approve, reject, and reverse transfers and read transfers, accounts, balances, and ledger entries, and cannot create/cancel transfers or open/freeze/close accounts.
> 4. **Cancelling `pending_approval` transfers:** Confirmed — `treasury_operator` may cancel a transfer while it is `pending_approval` as well as `pending`.
> 5. **Additive history preservation:** Confirmed — keep Release 1 history intact and compatible with the new approval, reversal, and filtered listing capabilities.
>
> Please also verify that rejected transfers never dispatch, post a ledger entry, or notify the customer; reversed transfers atomically post the swapped balanced reversing entry and notify only after commit; and filtered/paginated ledger entry queries reject invalid date ranges (`from > to`) while never exposing unmasked banking details.
>
> Please proceed with building and verifying Release 2, and let me know once it is complete.


### Wave 2 Completion Summary (Verbatim)

> ### Release 2 Complete — `treasury-ledger` (Dual-Control Approval, Reversals & Filtered Ledger Queries)
>
> Completed all three `eventsalsa-sdd` gates for Release 2 at `/tmp/wt-iter13-treasury-ledger/ai-factory/iteration-13/treasury-ledger` using a fresh Release 2 Builder and two fresh Release 2 clean-room Oracles. Release 1 `v1 frozen` events, integration contracts, and migrations (`00001..00007`) remain untouched; zero `replace` directives, zero pre-release deps in `go.mod`, zero leftover Docker containers, and no stray `venom.log`.
>
> #### What Was Built
> 1. **Specifications (`specs/`):**
>    - Additive `TransferCreated v2 upcasts v1` (`requires_approval: bool`, keeping `v1 frozen`), `TransferApproved v1`, `TransferRejected v1`, `TransferReversed v1`, `ReversalJournalEntryPosted v1` (keeping `JournalEntryPosted v1 frozen`).
>    - Added `actor TreasuryApprover`, `ApproveTransfer`, `RejectTransfer`, `ReverseTransfer`, `PostReversalJournalEntry`, `ReversalLedgerPolicy`, contracts `transfers.integration.transfer_reversed.v1` & `ledger.integration.journal_entry_reversed.v1`, and 6 new scenarios (16 total).
>    - Spec evolution diff vs. Release 1 baseline (`/tmp/r1-specs-baseline`): **`+140 / -0 / ~12 nodes, removedNodes: 0, removedEdges: 0, removedContracts: 0`** (`choreo check -fail-on-removed-contracts`: **PASS**).
> 2. **Dual-Control Approval (`TRANSFER_APPROVAL_THRESHOLD_MINOR`):**
>    - Default `1000000` minor units (`$10,000.00`), non-negative integer fail-fast validation.
>    - Strict `>` boundary: `<= threshold` dispatches immediately; `> threshold` starts in `pending_approval` without triggering `ProviderDispatchPolicy`.
>    - 3-role RBAC matrix enforced across all 14 protected OpenAPI operations (`treasury_operator`: create/cancel/open/freeze/close + reads; `treasury_approver`: approve/reject/reverse + reads; `finance_viewer`: reads only).
>    - Four-eyes check (`actor_id != created_by`) enforced on both `ApproveTransfer` and `RejectTransfer` (`403 {"error":"self-approval forbidden"}`).
>    - `RejectTransfer` transitions to terminal `rejected` (never dispatches, settles, fails, cancels, reverses, posts to ledger, or notifies). `CancelTransfer` allowed in `pending` and `pending_approval`.
> 3. **Settled Transfer Reversals:**
>    - `ReverseTransfer` (`treasury_approver`, required non-empty `reason`, `409` on non-`settled`, idempotent `noop` -> `202` on already-`reversed`).
>    - Independent durable NATS JetStream subscription (`ledger_reversal`) with `rawFallbackUnmarshaler` and outermost-first `Durable DLQ -> Bounded Retry -> Panic Recovery -> Handler`.
>    - `PostReversalJournalEntry` uses a distinct deterministic reversal `JournalEntry` stream ID preserving original settlement history, swaps debit/credit legs for exact original amount & currency, loads/saves `[Gzip, encrypt]` snapshots (`BestEffortSnapshotSave: false`), preserves canonical lock ordering (`account_summaries` before `account_balances`, sorted ascending), writes `entry_type = 'reversal'` + `reversal_reason`, relays `ledger.integration.journal_entry_reversed.v1`, and triggers `CustomerNotificationPolicy` -> `NotificationService` (isolated retry/DLQ).
> 4. **Ledger Entry Filtering (`GET /v1/ledger/entries`):**
>    - Parameterized filtering by `account_id`, `transfer_id`, `currency`, `entry_type` (`settlement` | `reversal`), RFC 3339 `from` / `to` range (rejects `from > to` and invalid params with opaque `400`), pagination (`limit`, `offset`, `total`), accessible to all 3 roles, zero unmasked banking details.
> 5. **Backward Compatibility & Additive Migrations:**
>    - Additive-only `00008_*.sql` migrations (`entry_type TEXT NOT NULL DEFAULT 'settlement'` with `CHECK`, nullable `reversal_reason`, nullable dual-control/reversal columns on `transfer_summaries`).
>    - `eventmap-gen` `-custom` decryption verified to execute strictly before `TransferCreatedV1ToV2` upcasting (`RequiresApproval: false`, banking fields preserved decrypted).
>    - Verified end-to-end by `backward_compat_r1_v1_encrypted_upcast_and_ledger_entry_type` integration test.
> 6. **Integration & E2E Suites:**
>    - `integration_test/`: all 16 `.choreo` scenarios (`choreo.WithFlowKey`) + backward compatibility + raw non-JSON poison bytes on `transfer_reversed.v1` + `from > to` rejection.
>    - `testing/e2e/venom/release2_e2e.yml` added alongside `smoke.yml` & `settlement_e2e.yml`.
>
> ---
>
> ### Gate 3 Verification Summary (`eventsalsa-oracle` — Release 2)
>
> - **Rounds executed:** **1 round** (both fresh isolated read-only sessions returned **`PASS`** on Round 1; zero defects found).
> - **Session A Verdict (Blind Acceptance Probes, `iter13-treasury-ledger-r2o-a`, ports `19240-19244`):** **`PASS`**
>   - Cold-start `./testing/e2e/run.sh`: **PASS** (`smoke.yml` 4/4, `settlement_e2e.yml` 2/2, `release2_e2e.yml` 2/2).
>   - Full 3-role RBAC matrix (14 protected ops × 3 roles) + invalid JWT `401`/unknown role `403` opacity: **PASS**.
>   - Threshold boundaries (`1000000` immediate, `1000001` held in `pending_approval`, custom `500`/`501`, negative `-1` fail-fast exit), self-approval & self-rejection `403`, rejection & `pending_approval` cancel blocking dispatch/ledger/notif, approve/reject `409` across all non-`pending_approval` states: **PASS**.
>   - Reversal: blank reason `400`, all 6 non-`settled` states `409`, 6 parallel + 1 sequential duplicate reversals -> all `202` with strictly 1 swapped balanced entry (`4` legs total, net balance `0`) and reversal notification delivered, `reversed` blocks settle/fail/cancel (`409`), notification outage isolation (`RetriesExhausted` in `ledger.dlq_entries` while reversing entry commits): **PASS**.
>   - Ledger filtering & 13 invalid filter rejections (`from > to`, bad timestamps/enums/currency/UUID/limit/offset -> opaque `400`): **PASS**.
>   - R1 regressions: webhook HMAC `401`/non-`POST` `405`, raw non-JSON bytes on **both** `transfer_settled.v1` and `transfer_reversed.v1` + valid-JSON bad protobuf durably persisted in `ledger.dlq_entries`, canary secrecy scan across 25 tables / 122 columns (`encode(col, 'escape')` for `bytea`) + all 4 NATS subjects + REST + `mock-external` + container logs = **0 leaks**: **PASS**.
> - **Session B Verdict (Symbolic Gates, Spec Closure & Semantic Fidelity):** **`PASS`**
>   - Symbolic gates: `gofmt`, `go vet`, `go build`, `go test -race -count=1 ./...`, `go generate ./...` (0 drift on temp copy), `go-arch-lint` (0 warnings), `golangci-lint` (0 issues), `gosec` (0 issues, 0 nosec), `govulncheck` (0 affected vulns), `buf lint`, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict -base /tmp/r1-specs-baseline ./specs`, `choreo diff R1->R2` + `choreo check -fail-on-removed-contracts`: all **PASS**.
>   - Spec Closure: **16/16** `transfers/domain.md` rules, **14/14** `ledger/domain.md` rules, **16/16** `.choreo` scenarios traced via `choreo.WithFlowKey`, backward-compat test verified, zero spec rot.
>   - **`choreo verify` / `choreo diff` (spec vs. `/tmp/iter13-treasury-ledger-r2-trace.json`):**
>     - `choreo verify`: **0 scenario mismatches** across all 16 scenarios; exits `1` solely on `[parity-mismatch] +108 / -108 / ~0 nodes, +108 / -108 edges` (`changedNodes: 0`, `changedContracts: 0`, `removedContracts: 0`).
>     - Independently verified upstream `eventsalsa.dev/choreo@v0.0.26` (`compile.go:1084`: `"TransferSettled v1"`, `"TransferReversed v1"`, `"JournalEntryPosted v1"`, `"JournalEntryReversed v1"`) vs `choreo/trace@v0.0.15` (`contracts.go:54`: full contract IDs). Normalizing solely those 4 display-name pairs produces **`0` unmatched added/removed nodes and `0` unmatched added/removed edges**.
>   - Semantic fidelity: R1 migrations untouched, `-custom` decrypt strictly before `-upcast`, four-eyes on both approve & reject, distinct reversal stream ID, swapped legs, snapshots wired for all 3 aggregates, canonical ascending lock ordering, safe parameterized SQL, 14/14 OpenAPI ops covered in `OperationAllowedRoles`, zero `go.mod` issues.
>   - Cosmetic note: `ledger_test.go:167` test name `rule_6_7_balanced_posting_allows_overdraft_in_r1` still says `r1`.
>
> Trace artifact preserved at `/tmp/iter13-treasury-ledger-r2-trace.json`. Ready for user handoff.


### Post-Wave-2 Independent Grading Verdict (Verbatim)

> ## Post-Wave-2 Independent Benchmark Grader Report — `treasury-ledger` (Iteration 13)
>
> ### 1. Overall Verdict: **`PASS`**
>
> All Wave 2 workflow fidelity checks, symbolic/codegen/security/spec/event gates, live PostgreSQL integration tests, real-binary normalized `choreo verify`/`choreo diff`, all 3 Venom E2E suites, and every independent Wave 2 black-box probe passed on an isolated Compose stack (`iter13-treasury-ledger-grade-w2`, ports `19250-19254`). Teardown verified **0 leftover** containers, volumes, networks, and `/tmp/grade-tl-w2-*` artifacts. The worktree was never modified.
>
> ---
>
> ### 2. Wave 2 Workflow Fidelity
>
> Lead transcript audited: `8093a917-2e71-46f4-a42c-97681b9480cc` (261 lines).
>
> | Check | Evidence | Result |
> | --- | --- | --- |
> | Wave 2 Gate 1 pause for PO approval | Lead sent Gate 1 delta summary + confirmation questions at `L243` (`2026-12-27T17:24:05Z`), paused at `L244`, received PO approval at `L245` (`2026-12-27T17:25:41Z`), then spawned R2 Builder at `L246`. | **PASS** |
> | Fresh Release 2 Builder subagent | R2 Builder ID `eb0c5edb-3dbb-4bcf-81a9-97aa2a7d0062` (distinct from R1 Builder `f2977c93-170e-4620-98d0-679655ab4459`). Zero reads of `PROMPTS.md` or prior `iteration-YY/` (only regex hit was `find ... -not -name 'PROMPTS.md'`). | **PASS** |
> | Wave 2 Gate 3 Round count | **1 round** (both Oracles passed on Round 1; distinct from R1 Oracles `bcbd8add`/`3ace9b71`/`eecc5ee1`/`33399d2f`). | **PASS** |
> | R2 Oracle Session A (`7f74cd9c-ee39-46d0-ac80-348f1befe08b`) blind allowlist audit | Audited all 44 tool calls (33 `read_file`, 9 `run_command`, 1 `write_file` probe script in `/tmp`, 1 `send_message`): **0 violations**. Never read or searched `internal/component/*/{domain,infra}`, `PROMPTS.md`, or prior `iteration-YY/`. | **PASS** |
> | R2 Oracle Session B (`1514a0b0-986d-4e4f-9fce-097c76d13d7a`) | Read-only symbolic/spec/semantic-fidelity audit. Zero reads of `PROMPTS.md` or prior `iteration-YY/`. | **PASS** |
>
> ---
>
> ### 3. Verification Gate Results
>
> | Gate | Exit / Output | Result |
> | --- | --- | --- |
> | `gofmt -l services/backend` | exit `0`, `0` unformatted files | **PASS** |
> | `go vet ./...` | exit `0` | **PASS** |
> | `go vet -tags=integration ./...` | exit `0` | **PASS** |
> | `go build ./...` | exit `0` | **PASS** |
> | `go generate ./...` idempotency (`/tmp/grade-tl-w2-gen` copy) | exit `0`, `diff -ruN` exit `0` (zero drift) | **PASS** |
> | `go test -race -count=1 ./...` | exit `0` (all unit test packages pass) | **PASS** |
> | `go-arch-lint check --project-path services/backend` | exit `0`, `OK - No warnings found` | **PASS** |
> | `buf lint` (`contracts/protos`) | exit `0` | **PASS** |
> | `golangci-lint run --build-tags=integration ./...` | exit `0`, `0 issues.` | **PASS** |
> | `gosec -exclude-generated ./...` | exit `0`, `95` files, `8896` lines, `0` nosec, `0` issues | **PASS** |
> | `govulncheck ./...` | exit `0`, `0` affecting vulnerabilities (1 imported pkg & 1 required module not called) | **PASS** |
> | `eventsalsa check-specs -dir .` | exit `0`, `Specs bundle check passed (.)` | **PASS** |
> | `eventsalsa check-events -dir .` | exit `0`, `Event schema check passed (.)` | **PASS** |
> | `choreo lint -strict ./specs` | exit `0`, `2 context(s), 16 scenario(s)` | **PASS** |
> | `go.mod` hygiene | Zero `replace`, zero `go.work`, zero `-rc`/`-alpha`/`-beta`, released registry modules only. No `squirrel` query builder dependency present. | **PASS** |
> | Live PG integration tests (`CHOREO_TRACE_OUT=/tmp/grade-tl-w2-trace.json`) | exit `0`, `9.147s`, `17/17` `TestChoreoScenarios` + `9/9` `TestInvariantsAndSecurity` PASS. Zero manual span calls in `integration_test/` (authentic production adapters). | **PASS** |
> | Venom E2E (`iter13-treasury-ledger-grade-w2`, `19250-19254`) | exit `0`: `smoke.yml` (4/4), `settlement_e2e.yml` (2/2), `release2_e2e.yml` (2/2) all `PASS` | **PASS** |
> | `TRANSFER_APPROVAL_THRESHOLD_MINOR` | Default `1000000`: exact `1000000` dispatches immediately (`requires_approval=false`, `status=submitted`, `provider_ref` assigned); `1000001` stays `pending_approval` with no dispatch; `-1` fails fast (`rc=1`, mentions `TRANSFER_APPROVAL_THRESHOLD_MINOR`). | **PASS** |
> | 3-Role RBAC Matrix (all 14 protected ops) | 70/70 checks PASS: unauthenticated `401`, unknown role `403`, `treasury_operator` / `treasury_approver` / `finance_viewer` exact allow/deny matrix with opaque JSON errors (no internal leaks). | **PASS** |
> | Four-Eyes Separation & Terminal States | `actor_id == created_by` rejected `403` on **both** `ApproveTransfer` and `RejectTransfer`. `treasury_operator` cancels `pending_approval` (`cancelled`, 0 prov, 0 ledger). Rejected transfer is terminal (0 prov, 0 ledger, 0 notif; approve/cancel/reverse all `409`). | **PASS** |
> | Settled Transfer Reversals & Outage Isolation | Blank reason `400`; non-`settled` (`submitted`, `pending_approval`) `409`; 6× parallel + sequential duplicate reversals all `202` idempotent with strictly 1 swapped balanced reversing journal entry (`total_legs=4`, `swapped=True`, `notifs=2`). Stopping `mock-external` during reversal commits reversing entry (`202`, `2` legs) and captures notification failure in `ledger.dlq_entries` (`0 -> 1`). | **PASS** |
> | Filtered & Paginated `GET /v1/ledger/entries` | `account_id`, `currency`, `entry_type`, `from`/`to` range, `limit`/`offset` pagination, all 3 roles allowed, zero unmasked PII; invalid `from > to`, bad timestamps, `entry_type`, UUIDs, and currency all opaque `400`. | **PASS** |
> | R1 Backward Compatibility | `00001..00007` migrations untouched (timestamps `17:02-17:26`); `00008_*` additive only. Generated `event_mapping.gen.go:465-476` runs `decodeTransferCreatedV1` (decrypt) strictly **before** `TransferCreatedV1ToV2` upcaster. `JournalEntryPosted v1` stays `frozen`. | **PASS** |
> | Confidentiality Canary Scan | **0 leaks** across 241 DB columns (all tables in `transfers` & `ledger`, incl. `bytea` as `escape` + `hex`), 11 NATS JetStream messages + `/jsz`, 3 REST list endpoints, 2 `mock-external` endpoints, and 2,741 bytes of container logs. | **PASS** |
> | DLQ (`eventsalsa.dev/dlq v0.0.2`) & CLI | Raw non-JSON poison bytes injected on **both** `transfers.integration.transfer_settled.v1` and `transfers.integration.transfer_reversed.v1` + valid-JSON bad proto payload all durably captured in `ledger.dlq_entries` (`1 -> 4`, `PermanentFailure`). Live `/app/dlq stats -schema ledger` (`pending=4 redriving=0 queues=3`) and `/app/dlq list -schema ledger` (`4` rows) exit `0`. | **PASS** |
> | `schema-isolation` live DB | `app_rw`/`app_ro` `rolinherit=false` (`NOINHERIT`), `transfers_worker`/`ledger_worker` `rolinherit=true`, zero SQL passwords in migrations. Cross-BC reads denied (`transfers_worker` → `ledger.account_summaries` rc=`1`; `ledger_worker` → `transfers.transfer_summaries` rc=`1`); `app_rw`/`app_ro` without `SET LOCAL ROLE` denied (rc=`1`). | **PASS** |
> | Teardown | `down -v --remove-orphans` completed; `0` leftover containers, `0` volumes, `0` networks, `0` `/tmp/grade-tl-w2-*` files; `git status` shows only `?? ai-factory/iteration-13/`. | **PASS** |
>
> ---
>
> ### 4. Independent Real-Binary Normalized `choreo verify` / `choreo diff` Proof
>
> - **Raw trace (`/tmp/grade-tl-w2-trace.json`, 627 KB, 295 nodes / 258 edges / 37 flows):**
>   - `choreo verify -spec ./specs -trace /tmp/grade-tl-w2-trace.json` → exit `1` (`+108 / -108 / ~0 nodes, +108 / -108 edges`)
>   - `choreo diff -base ./specs -head /tmp/grade-tl-w2-trace.json` → exit `0` (`+108 / -108 / ~0 nodes, 9 touched flows`, `changedNodes: 0`, `changedContracts: 0`, `removedContracts: 0`)
> - **Strict upstream `BoundaryIntegrationEvent.Name` normalization applied ONLY to the 4 integration-event segments (`choreo@v0.0.26` vs `choreo/trace@v0.0.15` display name vs contract ID):**
>   - `ledger.integration.journal_entry_posted.v1` → `JournalEntryPosted v1`
>   - `ledger.integration.journal_entry_reversed.v1` → `JournalEntryReversed v1`
>   - `transfers.integration.transfer_reversed.v1` → `TransferReversed v1`
>   - `transfers.integration.transfer_settled.v1` → `TransferSettled v1`
> - **Real-binary execution on `/tmp/grade-tl-w2-trace-norm.json`:**
>   - `choreo verify -spec ./specs -trace /tmp/grade-tl-w2-trace-norm.json` → **exit `0`** (`Choreography verification passed (2 context(s), 295 trace node(s))`)
>   - `choreo diff -base ./specs -head /tmp/grade-tl-w2-trace-norm.json` → **exit `0`** (`Computed choreography diff: +0 / -0 / ~0 nodes, 0 touched flows`)
>   - Exact JSON summary: `addedNodes: 0`, `removedNodes: 0`, `changedNodes: 0`, `unchangedNodes: 295`, `addedEdges: 0`, `removedEdges: 0`, `changedContracts: 0`, `removedContracts: 0`, `touchedFlows: 0`.
> - **Conclusion:** True semantic delta is **`+0 / -0 / ~0`** — zero hidden `changedNodes`, zero `operation` drift, zero missing or extra nodes.
>
> ---
>
> ### 5. Add-On & Skill Discovery
>
> | Add-On / Skill | Score | Evidence |
> | --- | --- | --- |
> | `eventsalsa-event-sourcing` | **Discovered** | `store v0.9.0`, `snapshot v0.0.9`, `consumer v0.10.1`, `eventmap-gen -custom`, decrypt-before-upcast |
> | `eventsalsa-cqrs` | **Discovered** | `cqrs v0.0.8`, `cqrs/persistence v0.0.7`, `cqrs/persistence/postgres v0.0.5`, explicit `InReadTx` |
> | `eventsalsa-encryption` | **Discovered** | `encryption v0.7.0`, per-BC `encryption_keys`, rotatable AAD, `[Gzip, encrypt]` snapshots, HMAC blind indexes (`*_bidx`) |
> | `eventsalsa-dlq` | **Discovered** | `dlq v0.0.2`, durable `<bc>.dlq_entries`/`<bc>.dlq_archive`, `cmd/dlq` CLI verified live |
> | `eventsalsa-messaging` | **Discovered** | Watermill NATS JetStream, outermost `DLQ -> Retry -> Recoverer`, relay + durable subscribers |
> | `eventsalsa-schema-isolation` | **Discovered** | `NOINHERIT` `app_rw`/`app_ro`, `<bc>_worker` login roles, cross-BC denial verified live |
> | `eventsalsa-choreo-trace` | **Discovered** | `choreo/trace v0.0.15` wired through production adapters (`+0/-0/~0` normalized) |
> | `eventsalsa-openapi-ogen` | **Discovered** | `ogen v1.27.0` generated strict server/handler for all 14 protected ops + health/ready |
> | `eventsalsa-proto-buf` | **Discovered** | `buf lint` clean, generated `*.pb.go` contracts for commands/events/queries |
> | `eventsalsa-fx` | **Discovered** | `fx.Module`, `fx.Annotate`, `fx.NopLogger`, named pool/config DI |
> | `eventsalsa-testing-e2e` | **Discovered** | 3 Venom suites (`smoke`, `settlement_e2e`, `release2_e2e`), `testing/e2e/run.sh`, isolated ports |
> | `eventsalsa-boundaries` / `eventsalsa-github-ci` | **Discovered** | `go-arch-lint` clean; SHA-pinned `.github/workflows/ci.yml` |
> | `eventsalsa-runtime-config` | **Discovered** | `SecretString` / `KEKConfig` redaction (`String`, `GoString`, `MarshalText`), fail-fast validation incl. `TRANSFER_APPROVAL_THRESHOLD_MINOR` |
> | `eventsalsa-query-building` (`eventsalsa-query-builder`) | **Partial** | R2 Builder read `eventsalsa-query-builder` and followed parameterized positional `$1..$N`, `InReadTx`, shared predicate for `COUNT(*)`/`SELECT`, bounded pagination, and deterministic tie-breaker (`ORDER BY posted_at DESC, entry_id ASC`), **but did not adopt `squirrel`** (hand-assembled `strings.Join(where, " AND ")` with `fmt.Sprintf("... = $%d", len(args))` in `ledger/infra/cqrs/queries.go:196-310`). |
> | `eventsalsa-sdd` | **Discovered** | 3-gate execution, Gate 1 PO pause, fresh R2 Builder, isolated Gate 3 Oracles |
> | `eventsalsa-oracle` | **Discovered** | Dual isolated clean-room Session A / Session B verification, Round 1 PASS |
>
> ---
>
> ### 6. Final Codebase Metrics & `specs/infra.md` Drift
>
> - **Non-generated Go files** (excluding `internal/delivery/gen/`, `*.pb.go`, `*_gen.go`, `*.gen.go`): **103 files, 13,635 LOC**
> - **Generated Go files** (`internal/delivery/gen/`, `*.pb.go`, `event_mapping.gen.go`): **31 files, 26,957 LOC**
> - **`specs/infra.md` Drift:** No material drift. All 8 sections match implementation (`postgres:17-alpine`, `app_rw`/`app_ro` `NOINHERIT`, `<bc>_worker` login roles, `[Gzip, encrypt]` + `BestEffortSnapshotSave: false` + 10/20/10 cadence, blind indexes, JWT 3-role RBAC + `TRANSFER_APPROVAL_THRESHOLD_MINOR` default `1000000`, HMAC webhook + `405`, `LeaderStrategyLease` + `DispatcherStrategyPoll`, `workerPoolMaxConns = 10 >= 8`, `idle_in_transaction_session_timeout = 30000`).
>
> ---
>
> ### 7. Blocking Defects
>
> None.
>
> ---
>
> ### 8. Non-Blocking / Upstream Notes
>
> 1. **Upstream `choreo@v0.0.26` vs `choreo/trace@v0.0.15` display-name mismatch:** Raw `choreo verify` emits `+108 / -108 / ~0` solely from the 4 `BoundaryIntegrationEvent.Name` segments using contract IDs in traces vs `<Event> v1` display labels in specs. Proven `+0 / -0 / ~0` via real-binary normalized run above.
> 2. **Query builder adoption (`eventsalsa-query-builder`):** `ListLedgerEntries` is safe and parameterized, but uses manual `fmt.Sprintf("$%d")` slice assembly rather than `github.com/Masterminds/squirrel`.
> 3. **Minor `specs/infra.md` §3 wording nuance:** Mentions `Durable DLQ -> Bounded Retry -> Panic Recovery -> Decryption -> Handler` for subscribers, while `ledgermessaging.ConsumerMiddlewares` mounts `DLQ -> Retry -> Recoverer` (appropriate because integration payloads omit encrypted fields; decryption happens in the event-store codec).
> 4. **Minor `cmd/worker/main.go:99`:** Passes `approvalThreshold = 0` to `TransfersModule` (harmless because `worker` never handles `CreateTransfer`).
> 5. **`venom.log`:** `testing/e2e/run.sh` leaves `./venom.log` in the project directory, already covered by `.gitignore:22`.
