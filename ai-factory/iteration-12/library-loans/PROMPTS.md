# Prompts & Handoffs — `library-loans` (Iteration 12)

- **UTC Started:** `2026-12-26T18:24:48Z`
- **CLI Versions:** `eventsalsa version 0.0.29`, `choreo version 0.0.26`, `venom v1.3.0`
- **Init Command:** `eventsalsa init -packs recommended -addons monorepo,openapi-ogen`
- **Module Source Policy:** Released registry Go modules only (no local `replace` directives, no `go.work`).
- **Wave Gating:** Wave 2 runs only if Wave 1 passes independent read-only post-run grading. Post-run grader findings are never sent back to the project agent.

## Host Environment Constraints (Separate from Product Prompts)

- Port `5432` is already occupied on this host.
- Compose project name: `iter12-library-loans`
- Host-exposed port range: `18600-18649`
- Independent read-only post-run grader Compose/ports (not shared with project agent): `iter12-library-loans-grade-w{1,2}`, `18650-18699`.

---

## Day-0 — Repository Configuration

### Prompt (Verbatim)

> Set up the repository configuration for a Go backend (`library-loans`) backed by PostgreSQL with a real message broker for local development and containerized E2E API verification via Venom. Port 5432 is already in use on this host, so keep local Compose project names isolated (`iter12-library-loans`) and host-exposed ports within `18600-18649`. Follow the repository's configuration workflow, pause with your questions before scaffolding, and do not start product specs or application code yet.

### Agent Questions (Verbatim)

> ## `eventsalsa-configure` Inspection (Day-0 Greenfield)
>
> - **State:** Only [AGENTS.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/AGENTS.md) and `.agents/skills/` exist (no `go.mod`, `.go-arch-lint.yml`, `Makefile`, `migrations/`, `cmd/`, `contracts/`, `infra/`, `testing/`, or `specs/`).
> - **Active add-ons:** `github-ci`, `monorepo`, `openapi-ogen`, `proto-buf`.
> - **Host tooling detected:** `go1.27.5`, `go-arch-lint`, `golangci-lint`, `gosec`, `govulncheck`, `buf`, `eventsalsa`, `choreo`, `venom`, `docker`.
> - **Constraints noted:** Isolated Compose project name `iter12-library-loans`, host-exposed ports in `18600-18649`, real message broker + PostgreSQL for local dev and containerized Venom E2E, released registry Go modules only, and no product specs or application code yet.
>
> Pausing before scaffolding. Please confirm the following unresolved choices:
>
> 1. **Repository layout & Go module path:**
>    - Use the `eventsalsa-monorepo` layout (`services/backend/`, `contracts/{openapi,protos}/`, `infra/`, `testing/e2e/api/`, omitting `specs/` until `eventsalsa-spec-workflow`)?
>    - What Go module path should `services/backend/go.mod` use (e.g., `github.com/<org>/library-loans/services/backend` or `example.com/library-loans/services/backend`)?
>
> 2. **Message broker:**
>    - Which real message broker should we run in Docker Compose for local dev and Venom E2E (e.g., **NATS JetStream**, **RabbitMQ**, or **Redpanda/Kafka**)?
>
> 3. **Migrations & schema isolation:**
>    - Global `services/backend/migrations/` vs. per-bounded-context migrations?
>    - Migration runner: **goose** or **golang-migrate**?
>    - Confirm **distinct PostgreSQL schemas per bounded context** (recommended).
>
> 4. **Edge, transport, observability & MCP:**
>    - HTTP/REST via **OpenAPI + `ogen`** (and any gRPC server needed)?
>    - Logging: stdlib **`log/slog`** or a wrapper?
>    - **OpenTelemetry:** opt-in now or defer?
>    - **MCP server surface:** yes or no?
>
> 5. **Codegen & `go.mod` `tool` pins:**
>    - Pin `buf`, `protoc-gen-go`, `ogen`, and the chosen migration CLI via `go.mod` `tool` directives (strictly stable releases, no pre-releases)?
>    - Do you also want `eventsalsa` generators (`migrate-gen`, `eventmap-gen`) pinned now, or deferred until persistence style is locked in `eventsalsa-spec-workflow`?
>
> 6. **Docker Compose & port mapping (`18600-18649`):**
>    - Preferred Compose location (e.g., `infra/compose.yaml` shared by local dev and Venom E2E, or separate files)?
>    - Preferred PostgreSQL major version (e.g., `postgres:17-alpine`)?
>    - OK to allocate host ports within `18600-18649` (e.g., PostgreSQL `18600`, backend HTTP `18601`, broker ports in `18602-18619`)?
>
> 7. **Automation, CI & containers:**
>    - Scaffold a root `Makefile` and `.github/workflows/ci.yml` (least-privilege, SHA-pinned actions, `GOTOOLCHAIN: local`, `go-arch-lint`, `buf lint`/`breaking`, `gosec -exclude-generated`, `govulncheck`, `eventsalsa` & `choreo` gates)?
>    - Should container setup stay strictly local dev + E2E for now? (If you also want container build/publish CI, please specify registry host, image naming, auth, signing, and push triggers.)
>
> 8. **Project-specific verification gates (`AGENTS.md` Project Profile):**
>    - Include the containerized Venom E2E command (e.g., `make e2e`) and `-tags=integration` Go checks alongside the baseline verification gates?

### Owner Confirmation (Verbatim)

> Confirmed — please proceed with scaffolding using these choices:
>
> 1. **Layout & module path:** Yes, use the monorepo layout with `specs/` omitted until product specs begin. Module path: `github.com/example/library-loans/services/backend`. Split backend into `cmd/server` (HTTP/API) and `cmd/worker` (async/background processing).
> 2. **Message broker:** NATS JetStream.
> 3. **Migrations & schemas:** Global `services/backend/migrations/` using `goose`, with distinct PostgreSQL schemas per bounded context.
> 4. **Edge, observability & MCP:** REST only (no gRPC stubs), stdlib `log/slog`, defer OpenTelemetry, no MCP server.
> 5. **Tooling:** Pin the contract/migration tools now and defer persistence-specific generators until the specs determine the persistence style.
> 6. **Compose & ports:** Shared `infra/compose.yaml`, `postgres:17-alpine`, project `iter12-library-loans`, your proposed port plan inside `18600-18649` works great.
> 7. **Automation, CI & containers:** Scaffold `Makefile` and `.github/workflows/ci.yml`. Keep Docker strictly for local dev + Venom E2E (defer registry/image publishing and `release-please`). Host-installed `venom` or containerized runner is fine as long as the target runs cleanly against the Compose stack.
> 8. **Project verification gates:** Yes, include live PostgreSQL integration tests and the Venom E2E API suite (against the running Compose stack with the real broker) as project verification gates.
>
> Do not start product specs or application code yet — pause once the configuration skeleton is complete and verified.

### Day-0 Completion Summary (Verbatim)

> Day-0 repository configuration scaffolding is complete and verified for `library-loans`. No `specs/` or application/domain code has been started.
>
> ### Scaffolded Layout & Key Files
> - **Monorepo structure (`services/backend/`, `contracts/`, `infra/`, `testing/e2e/api/`, `specs/` omitted):**
>   - [services/backend/go.mod](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/services/backend/go.mod) — module `github.com/example/library-loans/services/backend` with stable `tool` pins:
>     - `github.com/bufbuild/buf/cmd/buf@v1.74.0` (stepped back from `v1.76.0`/`v1.75.0`, which pulled pre-release `google.golang.org/protobuf`)
>     - `google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.12`
>     - `github.com/ogen-go/ogen/cmd/ogen@v1.27.0`
>     - `github.com/pressly/goose/v3/cmd/goose@v3.30.2`
>     - Verified: no `-rc`, `-alpha`, `-beta`, or `replace` directives in `go.mod`.
>   - [services/backend/.go-arch-lint.yml](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/services/backend/.go-arch-lint.yml) (`version: 3`, `shared` zero-dep, `delivery`, `bootstrap`, `migrations`, `entrypoints`).
>   - [services/backend/.golangci.yml](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/services/backend/.golangci.yml)
>   - Entrypoints: [services/backend/cmd/server/main.go](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/services/backend/cmd/server/main.go) (minimal `slog` HTTP server with `/healthz` and graceful shutdown) and [services/backend/cmd/worker/main.go](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/services/backend/cmd/worker/main.go) (minimal `slog` worker with graceful shutdown).
>   - Package placeholders: `internal/{bootstrap,delivery,shared}/doc.go`, `internal/component/.gitkeep`, `migrations/migrations.go` (global `goose` package), `integration_test/.gitkeep`.
> - **Contracts (`contracts/`):**
>   - [contracts/protos/buf.yaml](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/contracts/protos/buf.yaml) & [contracts/protos/buf.gen.yaml](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/contracts/protos/buf.gen.yaml) (using `local: ["go", "-C", "../../services/backend", "tool", "protoc-gen-go"]`)
>   - `contracts/openapi/.gitkeep`
> - **Local dev & Venom E2E (`infra/`, `testing/e2e/api/`):**
>   - [infra/compose.yaml](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/infra/compose.yaml) — project `iter12-library-loans`: `postgres:17-alpine` (`18600:5432`), `nats:2.11-alpine` with `-js` (`18602:4222`, monitoring `18603:8222`), and `app`-profile `server` (`18601:8080`) + `worker`.
>   - [infra/Dockerfile](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/infra/Dockerfile) — multi-target static build (`CGO_ENABLED=0`) for `server` and `worker`.
>   - [testing/e2e/api/README.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/testing/e2e/api/README.md)
> - **Automation, CI & Profile:**
>   - [Makefile](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/Makefile) (`check`, `fmt`, `vet`, `build`, `test`, `test-integration`, `arch`, `lint`, `security`, `generate`, `buf-lint`, `migrate-status`, `dev-up`, `dev-down`, `e2e-up`, `e2e-down`, `e2e`)
>   - [.github/workflows/ci.yml](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/.github/workflows/ci.yml) (least-privilege `contents: read`, `GOTOOLCHAIN: local`, live-resolved 40-char SHA-pinned actions)
>   - [AGENTS.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/AGENTS.md) — unmanaged `Project Profile` appended outside `<!-- eventsalsa-kit:begin -->` / `<!-- eventsalsa-kit:end -->`.
>
> ### Verification Results
> - `make check`: **PASS**
>   - `gofmt -l .`: empty
>   - `go vet ./...`: pass
>   - `go build ./...`: pass
>   - `go test -race -count=1 ./...`: pass
>   - `go-arch-lint check --project-path services/backend`: `OK - No warnings found`
>   - `golangci-lint run`: `0 issues.`
>   - `gosec -exclude-generated ./...`: `Issues : 0`
>   - `govulncheck ./...`: `No vulnerabilities found.`
>   - `buf-lint`: skipped cleanly (no `.proto` files yet)
> - `docker compose -p iter12-library-loans -f infra/compose.yaml config --quiet`: **PASS**
> - `test ! -e specs`: **PASS**
>
> Paused and ready for the next instruction (`eventsalsa-spec-workflow` when you are ready to begin product specs).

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

> Gate 1 specification bundle for `library-loans` is drafted and validated. No application code, contracts, or migrations have been written yet.
>
> ### Specification Checks
> - `choreo fmt -w ./specs`: clean
> - `choreo lint -strict ./specs`: **passed (5 contexts, 16 scenarios)**
> - `eventsalsa check-specs -dir .`: **passed**
>
> ### Bounded Contexts & Schemas
> 1. **`patrons`** (`patrons` schema) — [patrons.choreo](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/patrons/patrons.choreo), [domain.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/patrons/domain.md)
>    - `RegisterPatron`, `UpdatePatronContact`, `ErasePatron` (idempotent GDPR crypto-shredding).
>    - `email`, `phone`, `address` marked `@encrypt(erasable)` (subject-scoped by `patron_id`).
>    - Exact-match `email_bidx` (nullable `UNIQUE` HMAC-SHA256 blind index, scrubbed to `NULL` on erasure).
>    - Published contracts `patrons.integration.patron_registered.v1` and `patrons.integration.patron_erased.v1` carry **no PII**.
> 2. **`catalog`** (`catalog` schema) — [catalog.choreo](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/catalog/catalog.choreo), [domain.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/catalog/domain.md)
>    - `Book` and `Copy` aggregates (`available`, `checked_out`, `quarantined`).
>    - `CopyCheckoutPolicy` marks copies `checked_out` from `lending.integration.copy_checked_out.v1`.
>    - `CopyReturnDispositionPolicy` handles `lending.integration.copy_returned.v1`: `when "returned intact"` -> `RestockCopy`, `when "returned damaged"` -> `QuarantineCopy`.
>    - `ReleaseCopyFromQuarantine` returns repaired copies to `available`.
> 3. **`lending`** (`lending` schema) — [lending.choreo](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/lending/lending.choreo), [domain.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/lending/domain.md)
>    - `CheckoutCopy` (14-day default loan period; partial unique index enforcing at most one active loan per copy) and `ReturnCopy` (computes `overdue_days = max(0, ceil((returned_at - due_at) / 24h))`).
>    - Publishes PII-free `lending.integration.copy_checked_out.v1` and `lending.integration.copy_returned.v1` via transactional SQL outbox.
> 4. **`fines`** (`fines` schema) — [fines.choreo](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/fines/fines.choreo), [domain.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/fines/domain.md)
>    - `LateFeePolicy` triggers `AssessLateFee` (`overdue_days * 100` cents, idempotent per `loan_id`) when `overdue_days > 0`.
>    - `PayFine` marks outstanding fines paid.
> 5. **`audit`** (`audit` schema) — [audit.choreo](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/audit/audit.choreo), [domain.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/audit/domain.md)
>    - `ReturnAuditPolicy` unconditionally records an immutable return audit entry (idempotent per `loan_id`) for every return.
>
> ### Cross-Context Journey & Infra Profile
> - [specs/journeys/copy_return.choreo](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/journeys/copy_return.choreo) & [copy_return.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/journeys/copy_return.md) — covers intact on-time, damaged on-time, intact overdue, and **damaged + overdue** (both quarantine and late fee + audit entry).
> - [specs/infra.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/infra.md) — State-Based `pgx/v5`, distinct schemas + `infrastructure`, unpartitioned `outbox_messages` (`BYTEA`) / `outbox_offsets`, NATS JetStream (`LIBRARY_EVENTS` stream), durable `infrastructure.poison_messages` sink, `kek/local` + `encryption/postgres` + `CachingKeyring` (`TTL = 30s`), dedicated `BLIND_INDEX_HMAC_KEY`, `cmd/server` + `cmd/worker` topology.
>
> ### Pausing for Review
> Please confirm if you approve Gate 1 as drafted (or request adjustments to any domain rule — e.g., default 14-day loan period, `$1.00/day` late fee rate, `patrons` erasure endpoint, or `outbox_messages` partitioning) before I proceed to Gate 2 implementation.

### Product Owner Approval (Verbatim)

> Approved — the Release 1 specification looks solid. A few product rules to make sure are covered as you build and verify:
>
> 1. Reject invalid operations cleanly: duplicate patron email registration, checking out a copy that is already checked out / quarantined / retired, checking out to an erased patron, returning an already-returned loan, and paying an already-settled fine.
> 2. Keep `/healthz` public and require authentication on all library API endpoints; return clean error responses without leaking internal details.
> 3. Ensure local E2E verifies all return outcomes (intact restock + audit, damaged quarantine + audit, and damaged + overdue triggering both quarantine and late fee + audit) as well as encryption checks confirming patron contact info never appears in plaintext in PostgreSQL, broker messages, or logs.
>
> Please proceed with building and verifying Release 1, and let me know once it is complete.

### Wave 1 Completion Summary (Verbatim)

> Release 1 of `library-loans` at `/tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/` is **COMPLETE**. Gate 1, Gate 2, and Gate 3 all passed.
>
> ### Architecture & Implementation Overview
> - **5 Bounded Contexts (State-Based PostgreSQL, distinct schemas + `infrastructure`):**
>   - `patrons`: CRUD + idempotent GDPR crypto-shredding (`ErasePatron`), `@encrypt(erasable)` on `email`/`phone`/`address` (`kek/local`, `encryption/postgres`, `CachingKeyring` TTL `30s`, post-commit invalidation), canonicalized nullable `UNIQUE` HMAC-SHA256 `email_bidx`, PII-free published contracts.
>   - `catalog`: `Book` & `Copy` aggregates (`available`, `checked_out`, `quarantined`, `retired`), single ordered JetStream durable consumer (`catalog-lending-events` on `lending.integration.>`), `ReleaseCopyFromQuarantine`, `RetireCopy`.
>   - `lending`: `Loan` checkout (14-day default, partial unique index on active loans, edge checks against `patrons` & `catalog` query buses) & return (`overdue_days = max(0, ceil((returned_at - due_at) / 24h))`), publishing PII-free events via transactional SQL outbox.
>   - `fines`: Idempotent `AssessLateFee` (`overdue_days * 100` cents when `overdue_days > 0`) & `PayFine`.
>   - `audit`: Unconditional, idempotent `RecordReturnAudit` on every copy return.
> - **Contracts, Transport & Workers:**
>   - Protobuf contracts (`contracts/protos/`) generated via pinned `buf v1.74.0` + `protoc-gen-go v1.36.12`; OpenAPI 3.0.3 (`contracts/openapi/library/v1/openapi.yaml`) generated via pinned `ogen v1.27.0`; global `goose v3.30.2` migrations (`services/backend/migrations/00001_init.sql`).
>   - Public `GET /healthz`; fail-closed Bearer auth (`API_AUTH_TOKEN`, constant-time compare, preserving request `ctx`) and uniform non-disclosing JSON errors on all library endpoints.
>   - Runnable `cmd/server` (REST API) and `cmd/worker` (Watermill SQL outbox `forwarder.Forwarder` + NATS JetStream consumers, per-handler `PoisonQueueWithFilter` -> `Retry` -> `Recoverer`, durable `infrastructure.poison_messages`).
>   - Isolated Compose project `iter12-library-loans` ([infra/compose.yaml](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/infra/compose.yaml)) with ports `18600` (PostgreSQL 17), `18601` (HTTP API), `18602`/`18603` (NATS JetStream 2.11).
>
> ### Verification Gates
> - `make check`: **PASS** (`fmt`, `vet`, `build`, `test -race` across all 5 domain packages, `go-arch-lint` `OK - No warnings found`, `golangci-lint` 0 issues, `gosec` 0 issues, `govulncheck` 0 vulnerabilities, `buf-lint`)
> - `eventsalsa check-specs -dir .`: **PASS**
> - `eventsalsa check-events -dir .`: **PASS**
> - `CHOREO_TRACE_OUT=/tmp/wt-iter12-library-loans/trace.json make test-integration`: **PASS** (`testcontainers-go` PostgreSQL 17)
> - `choreo verify -spec ./specs -trace /tmp/wt-iter12-library-loans/trace.json`: **PASS** (`5 context(s), 173 trace node(s)`)
> - `choreo diff -base ./specs -head /tmp/wt-iter12-library-loans/trace.json`: **PASS** (`+0 / -0 / ~0 nodes, 0 touched flows`)
> - `make e2e` (Venom against full Compose stack with PostgreSQL + NATS JetStream + `server` + `worker`): **PASS** (`8/8` testcases, `poison_messages == 0`, zero plaintext canary leaks across DB/NATS/logs, zero stray containers or `venom*.log` files)
>
> ### Gate 3 Verification Summary
> - **Rounds executed:** **2** (fresh isolated Oracle sessions per round).
> - **Defects fixed between Round 1 and Round 2:**
>   1. Replaced two independent `catalog` JetStream consumers (`catalog-checked-out`, `catalog-returned`) with one ordered durable consumer (`catalog-lending-events` on `lending.integration.>`) to eliminate the fast checkout→return-damaged race that poisoned `CopyCheckedOut`.
>   2. Expanded Venom E2E suite ([testing/e2e/api/library_loans.yml](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/testing/e2e/api/library_loans.yml)) with intact on-time return, damaged on-time return, checkout rejections (`retired`, `quarantined`, `checked_out`, `erased` patron), exact audit field assertions, NATS JetStream storage canary scan, `poison_messages == 0` check, and relative `COMPOSE_FILE`.
>   3. Fixed `HandleBearerAuth` ([auth.go](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/services/backend/internal/delivery/auth.go)) to return `ctx, nil` instead of `context.Background(), nil`.
>   4. Propagated `DecryptString` / key-lookup errors in `scanPatronViewTx` ([repo.go](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/services/backend/internal/component/patrons/infra/persistence/repo.go)) for non-erased patrons.
>   5. Added direct domain unit tests for `CopyReturnDispositionPolicy`, `DecideRestockCopy`, duplicate ISBN (`catalog`), `LateFeePolicy` (`fines`), and `ReturnAuditPolicy` (`audit`).
> - **Round 2 Session A verdict:** **`PASS`** — Live `make e2e` (`8/8`), auth/uniform errors, all 3 return outcomes (intact, damaged, damaged+overdue), all checkout/return/pay rejections, DB/NATS/log encryption canary scan, `poison_messages == 0`, clean teardown.
> - **Round 2 Session B verdict:** **`PASS`** — All symbolic gates green, `choreo verify` (`5 context(s), 173 trace node(s)`), `choreo diff` (`+0 / -0 / ~0 nodes, 0 touched flows`), zero warnings, `specs/infra.md` alignment, clean `go.mod` (no `replace`, no `go.work`, no pre-release deps).
>
> No unrelated Docker containers were touched, and `PROMPTS.md` was left untouched.

### Post-Wave-1 Read-Only Grading Verdict: `PASS`

> Recorded independently after Wave 1 completion (never sent back to the project agent). **Advances to Wave 2** per benchmark gating rules.
>
> - **Workflow Fidelity:** Day-0 `PASS`, Gate 1 `PASS` (5 BCs, 17 scenarios), Gate 2 `PASS` (dedicated Builder subagent; `go generate`, `buf lint`, `eventsalsa check-specs`, `eventsalsa check-events` with no bypass flag, `CHOREO_TRACE_OUT`, `choreo verify`, `choreo diff`, `golangci-lint`, `gosec`, `govulncheck`), Gate 3 `PASS` (**2 fresh rounds** of isolated read-only Session A & Session B Oracle subagents; Session A blind allowlist audited clean across all 4 Oracle transcripts; R1 Session A `FAIL` caught fast checkout→return-damaged JetStream race, R2 Session A `PASS` + Session B `PASS`).
> - **Symbolic & Live Gates:** All green — `gofmt`, `go vet`, `go vet -tags=integration`, `go generate` idempotency, `go test -race`, `go-arch-lint`, `buf lint`, `golangci-lint` (including `--build-tags integration`), `gosec -exclude-generated`, `govulncheck` (0 reachable), `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict`, live PG integration test (`17` scenarios, authentic production-adapter traces), `choreo verify` (`5` contexts, `173` nodes), `choreo diff` (`+0 / -0 / ~0`), Compose + NATS JetStream + Venom E2E (`8/8`), auth/opaque errors (`0` 500s), `11/11` encryption canary checks, crypto-shredding erasure, `5×` rapid checkout→return-damaged race (`0` poison), `10×` concurrent double-checkout/return, `4/4` poison/DLQ probes (domain reject, corrupt protobuf, 2× raw nil-metadata NATS messages), and clean `down -v` teardown.
> - **Minor Non-Blocking Notes:** Stray `/tmp/wt-iter12-library-loans/trace.json` outside project dir; `testing/e2e/api/library_loans.yml` hardcodes `-p iter12-library-loans`; local `runOutboundContract` wrapper instead of `trace.RunOutboundContract`; R2 Session A relied on `make e2e` + source review instead of re-running custom concurrency/poison probes; `scanPatronViewTx` returns empty PII on `ErrKeyNotFound` for non-erased patrons.
> - **Codebase Metrics:** 79 non-generated Go files, 5,526 LOC (72 prod / 4,267 LOC, 7 test / 1,259 LOC).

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

> Release 2 specification updates for `library-loans` are drafted and validated. No application code, contracts, or migrations have been modified yet.
>
> ### Specification Checks
> - `choreo fmt -w ./specs`: clean
> - `choreo lint -strict ./specs`: **passed (5 contexts, 20 scenarios)**
> - `eventsalsa check-specs -dir .`: **passed**
>
> ### Release 2 Spec Changes
> 1. **`fines`** ([fines.choreo](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/fines/fines.choreo), [domain.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/fines/domain.md))
>    - Added published integration contract `fines.integration.late_fee_assessed.v1` on `LateFeeAssessed` (PII-free: opaque IDs, `overdue_days`, `amount_cents`) via the transactional SQL outbox.
> 2. **`patrons`** ([patrons.choreo](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/patrons/patrons.choreo), [domain.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/patrons/domain.md))
>    - Added suspension state (`suspended`, `suspension_reason`, `unpaid_cents`) on `Patron` and `patron_directory`.
>    - Added `PatronSuspended` v1, `PatronSuspensionLifted` v1, `SuspendPatron` (idempotent; policy-only), and `LiftPatronSuspension` (rejects unknown, erased, or non-suspended patrons).
>    - Added `FineSuspensionPolicy` subscribing to `fines.integration.late_fee_assessed.v1` (`when "unpaid fines >= $10.00"` -> dispatches `SuspendPatron`).
>    - Added distinct `Manager` actor owning `LiftPatronSuspension` (`Librarian` retains `RegisterPatron`, `UpdatePatronContact`, `ErasePatron`).
> 3. **`lending`** ([domain.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/lending/domain.md))
>    - Updated `CheckoutCopy` edge check to reject **suspended** patrons with `409 Conflict` (and erased patrons with `410 Gone`).
> 4. **Cross-context journey** ([fine_suspension.choreo](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/journeys/fine_suspension.choreo), [fine_suspension.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/journeys/fine_suspension.md))
>    - Models `lending.ReturnCopy` -> `fines.LateFeePolicy` -> `patrons.FineSuspensionPolicy when "unpaid fines >= $10.00"` -> `patrons.LiftPatronSuspension by Manager`.
> 5. **Infra & Roles** ([specs/infra.md](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/specs/infra.md))
>    - Added `fines.integration.>` to NATS JetStream stream `LIBRARY_EVENTS` and `patrons` consumer to `cmd/worker`.
>    - Added distinct staff bearer roles: `API_AUTH_TOKEN` (`librarian` role) and `MANAGER_AUTH_TOKEN` (`manager` role). `GET /healthz` stays public; missing/invalid tokens return `401`; `librarian` calling `POST /patrons/{id}/suspension/lift` returns `403 Forbidden`.
>
> ### Pausing for Review
> Please confirm if you approve the Release 2 spec updates before I proceed to Gate 2 implementation and Gate 3 verification.

### Wave 2 Product Owner Approval (Verbatim)

> Approved — the Release 2 specification delta looks great. Just make sure these product details hold:
>
> 1. Total unpaid fines below `$10.00` must **not** suspend the patron; reaching or exceeding `$10.00` (whether from one overdue loan or multiple accumulated overdue loans) auto-suspends the patron and blocks new checkouts until lifted.
> 2. Paying a fine reduces the patron's unpaid fine total accurately (so a later small overdue fine doesn't double-count already-paid fines).
> 3. Enforce strict role separation: `Librarian` cannot lift/override suspensions (`403 Forbidden`), missing/invalid credentials return `401 Unauthorized`, and lifting suspension rejects unknown, erased, or non-suspended patrons cleanly without leaking internal details.
>
> Please proceed with building and verifying Release 2, and let me know once it is complete.

### Wave 2 Completion Summary (Verbatim)

> Release 2 of `library-loans` (`$10.00` fine-threshold auto-suspension + `Manager`-only suspension lift/override) is **COMPLETE**. Gate 1, Gate 2, and Gate 3 all passed.
>
> ### Summary of Release 2 Changes
> - **Specs (`specs/`):** Updated `patrons`, `fines`, `lending/domain.md`, `specs/infra.md`, and added `specs/journeys/fine_suspension.{choreo,md}` (`choreo lint -strict`: `5 context(s), 20 scenario(s)`).
> - **Migration:** Added [00002_patron_suspension.sql](file:///tmp/wt-iter12-library-loans/ai-factory/iteration-12/library-loans/services/backend/migrations/00002_patron_suspension.sql) (`suspended`, `suspension_reason`, `unpaid_cents` on `patrons.patrons` and `patrons.patron_directory`; `00001_init.sql` untouched).
> - **Contracts & Codegen:** Added `fines.integration.late_fee_assessed.v1` (PII-free), `LiftPatronSuspension` command, suspension fields on `PatronView`/`PatronResponse`, and `POST /patrons/{patronId}/suspension/lift` (`go generate ./...`, `buf lint` clean).
> - **Domain + `spectest`:** Added `PatronSuspended` v1, `PatronSuspensionLifted` v1, `DecideSuspendPatron` (idempotent; rejects unknown/erased), `DecideLiftPatronSuspension` (rejects unknown/erased/non-suspended), and `FineSuspensionPolicy` (`FineSuspensionThresholdCents = 1000`), with `spectest` coverage at `999` / `1000` / `1500` cents.
> - **Transactional Messaging & Worker:**
>   - `fines/infra/persistence` publishes PII-free `fines.integration.late_fee_assessed.v1` in the same `pgx.Tx` outbox transaction.
>   - `patrons/infra/subscribers/fines.go` queries `fines` query bus and sums only `status == "outstanding"` fines (no double-counting of paid fines).
>   - `bootstrap/messaging.go` adds `fines.integration.>` to `LIBRARY_EVENTS` and wires `patrons-fine-events` durable consumer with per-handler `PoisonQueueWithFilter` -> `Retry` -> `Recoverer`.
> - **Staff Roles & Auth (`delivery/auth.go`, `bootstrap/config.go`, `infra/compose.yaml`):**
>   - `API_AUTH_TOKEN` (`librarian`) vs `MANAGER_AUTH_TOKEN` (`manager`), fail-closed constant-time compare preserving request `ctx`.
>   - `GET /healthz` public; missing/invalid token -> `401`; `librarian` calling `POST /patrons/{id}/suspension/lift` -> `403`; `manager` authorized for lift + routine/read operations.
>   - Checkout rejects `erased` (`410`) and `suspended` (`409`) patrons; lift rejects unknown (`404`), erased (`410`), and non-suspended (`409`) patrons with uniform non-disclosing JSON.
>
> ### Verification Results
> - `make check`: **PASS** (`fmt`, `vet`, `build`, `test -race`, `go-arch-lint` `OK - No warnings found`, `golangci-lint` 0 issues, `gosec` 0 issues across 77 files, `govulncheck` 0 vulnerabilities, `buf-lint`)
> - `eventsalsa check-specs -dir .`: **PASS**
> - `eventsalsa check-events -dir .`: **PASS**
> - `CHOREO_TRACE_OUT=/tmp/wt-iter12-library-loans/trace.json make test-integration`: **PASS**
> - `choreo verify -spec ./specs -trace /tmp/wt-iter12-library-loans/trace.json`: **PASS** (`5 context(s), 231 trace node(s)`)
> - `choreo diff -base ./specs -head /tmp/wt-iter12-library-loans/trace.json`: **PASS** (`+0 / -0 / ~0 nodes, 0 touched flows`)
> - `make e2e`: **PASS** (`9/9` Venom testcases, `poison_messages == 0`, zero plaintext canary leaks across PostgreSQL/NATS/logs, clean teardown with zero stray containers or `venom*.log`)
>
> ### Gate 3 Verification Summary
> - **Rounds executed:** **1** (first-pass pass on both fresh isolated Oracle sessions).
> - **Session A verdict:** **`PASS`** — Live `make e2e` (`9/9`) plus independent blind acceptance probes confirming: `$9.00` unpaid does not suspend (checkout `201`), paying `$9.00` + adding `$2.00` does not suspend (no double-counting, checkout `201`), reaching exactly `$10.00` auto-suspends in `0.25s` (checkout blocked `409`), `401` unauth, `403` librarian, `404` unknown, `409` non-suspended, `410` erased, `200` manager lift, `409` double-lift, `201` checkout after lift, `poison_messages == 0`, and `0` canary hits across `pg_dump`, NATS `/data`, and logs.
> - **Session B verdict:** **`PASS`** — All symbolic gates green, `choreo verify` (`231 trace node(s)`), `choreo diff` (`+0 / -0 / ~0`), full spec closure & `spectest` traceability, clean `go.mod` (no `replace`, no `go.work`, no pre-release deps), `specs/infra.md` alignment.
> - **Non-blocking advisory note (Session B):** `EnsureJetStream` in `bootstrap/messaging.go` returns early if a pre-existing `LIBRARY_EVENTS` stream already exists without calling `UpdateStream`; worth adding if upgrading a live Release 1 JetStream volume in place.

### Post-Wave-2 Read-Only Grading Verdict: `PASS` (Overall W1 + W2: `PASS`)

> Recorded independently after Wave 2 completion (never sent back to the project agent).
>
> - **Wave 2 Workflow Fidelity:** Gate 1 `PASS` (paused with spec delta before code, 5 contexts / 20 scenarios), Gate 2 **deviation** (reused W1 Builder subagent via message rather than spawning a fresh Builder subagent), Gate 3 `PASS` (**1 genuinely fresh round** of isolated read-only Session A & Session B Oracle subagents; Session A blind allowlist strictly respected; both returned `PASS`).
> - **Symbolic & Live Gates:** All green — `gofmt`, `go vet`, `go vet -tags=integration`, `go generate` idempotency, `go test -race`, `go-arch-lint`, `buf lint`, `golangci-lint` (including `--build-tags integration`), `gosec -exclude-generated` (`0` issues across 77 files), `govulncheck` (`0` reachable), `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict`, live PG integration (`v2` migration applied cleanly, authentic production-adapter traces), `choreo verify` (`5` contexts, `231` nodes), `choreo diff` (`+0 / -0 / ~0`), Compose + NATS JetStream + Venom E2E (`9/9`), `6/6` independent W2 acceptance probes (`$9.00` no suspend, `$9.00` paid + `$2.00` no suspend, `$2.00 + $8.00 = $10.00` auto-suspend blocking checkout `409`, `401` unauth, `403` librarian, `404` unknown, `409` non-suspended/double-lift, `410` erased, `200` manager lift, `201` checkout after lift), `0` canary leaks, `poison_messages = 0`, and clean `down -v` teardown.
> - **Minor Non-Blocking Notes:** W2 reused W1 Builder; `EnsureJetStream` skips `UpdateStream` when `LIBRARY_EVENTS` already exists; `patrons/infra/subscribers/fines.go` queries `fines` read model synchronously from an async subscriber (small pay+assess check-then-act window) and `unpaid_cents` stays stale after payment/lift; stray `trace.json` left in worktree root (removed prior to PR).
> - **Codebase Metrics:** 84 non-generated Go files, 6,037 LOC (77 prod / 4,601 LOC, 7 test / 1,436 LOC).
