<!-- eventsalsa-kit:begin -->
# Eventsalsa Architectural Rules

Core architectural guardrails for `eventsalsa` Go services.

## 1. Tactical Definition vs. Implementation Interpretation

- **Tactical definition (`specs/`):** Define what the system is and does in `.choreo` specifications and living `domain.md` rules using bounded contexts, aggregates, commands, events, policies, projections, published contracts, actors, external systems, scenarios, and field sensitivity (`@encrypt`)—decoupled from persistence, transport, and messaging mechanics.
- **Implementation interpretation:** Baseline skills, enabled add-ons, and optional `specs/**/infra.md` overrides define how each tactical element maps to Go packages, storage, messaging, encryption, and delivery edges.

## 2. Universal Architectural Invariants

- **Bounded-context autonomy:** A bounded context's domain core depends solely on itself, the Go standard library (plus `eventsalsa.dev/spectest` in tests), and an optional minimal Shared Kernel of immutable value primitives. Outer adapters depend inward on their own domain/public packages and peer `*/public` contracts via Anti-Corruption Layers (ACLs)—never on another context's domain or infrastructure. Delivery entrypoints depend solely on `*/public` contracts and wired buses (never `<ctx>/domain` or `<ctx>/infra`). Isolate third-party clients in outer adapters with transports injected from the composition root (`bootstrap`), which wires components without owning business rules or transport routes.
- **Single-aggregate atomicity & write/read separation:** Dispatch at most one command intent per request; each command mutates at most one aggregate per database transaction (alongside optional same-transaction inline projections). Serve presentation and reporting reads through `query.Bus`, never through write paths, and never base write invariants on `query.Bus` or async read models (use single-aggregate state, async policies/compensations, or same-transaction DB constraints/reservation/lookup tables for genuine set invariants). Coordinate multi-aggregate work asynchronously through committed events triggering pure domain policies that dispatch independent follow-up commands.
- **Explicit transactions & bus contracts:** Pass transactions explicitly; never hide them in `context.Context`. Express business refusals as exported domain sentinel errors distinct from infrastructure faults. Command pipelines enforce observability, block nested commands, classify refusals centrally, and retry transient infrastructure faults only (never business refusals); query pipelines block execution inside active command scopes. Match exact concrete types across buses.
- **Determinism & strictness (no deceptive fallbacks):** Fail loudly on invariant violations, missing required inputs, ambiguous bindings, conflicting declarations, and contract mismatches at the boundary where they occur. Never introduce silent repair, implicit coercion, default synthesis, ambient-state rescue, last-write-wins overwrites, zero-match fallbacks, or silent no-ops on live misuse. Test decorators and tracing wrappers must observe production behavior strictly without repairing missing production wiring, altering return values or errors, or synthesizing spans or outcomes that bypass real production adapters.
- **Trust boundaries at external edges:** Authenticate and authorize callers (and verify external ingress credentials/signatures) before command dispatch. Keep internal errors explicit for domain logic and observability, map untrusted edge failures to uniform non-disclosing external responses, and decouple transport acknowledgements from domain outcomes.
- **Immutable versioned schemas & contracts:** Version public contracts and persisted domain events side-by-side (`v1`, `v2`, ...) rather than mutating released schemas in place. Own database schemas in versioned SQL migrations rather than runtime auto-DDL.
- **Test-only behavioral tracing:** Keep choreography tracing (`eventsalsa.dev/choreo`) strictly in test packages (`*_test.go`), wrapping real production adapters.

## 3. Baseline Verification Gates

1. `gofmt -l .` is empty, `go vet ./...` passes, and `go test -race -count=1 ./...` passes.
2. `go-arch-lint check` passes when `.go-arch-lint.yml` is configured, along with any configured local lint and security checks.
3. `eventsalsa check-specs -dir .` passes when `specs/` exists, and `eventsalsa check-events -dir . [-against main]` passes when domain events exist.
4. When `specs/` contains `.choreo` specs: `choreo lint -strict`, live trace capture (`CHOREO_TRACE_OUT`) from wrapped real production adapters, `choreo verify`, and `choreo diff -base ./specs -head <trace>` pass with `+0 / -0 / ~0`.
5. Deterministic Go codegen is anchored in committed, idempotent `//go:generate` directives using module-pinned tools (`go generate ./...` stays clean); one-off migration scaffolds run manually.
6. For spec-driven work (greenfield builds, spec changes, and retirements), follow `eventsalsa-sdd` end-to-end and never declare work complete until every stage and verification gate it requires has passed.

<!-- eventsalsa-kit-addons: dlq,fx,github-ci,monorepo,openapi-ogen,pr-workflows,proto-buf,schema-isolation,storming,testing-e2e,ux -->

## Active Eventsalsa Skills

Full skill guides live in `.agents/skills/<name>/SKILL.md` (with optional idiomatic examples under `references/`):

- **`eventsalsa-boundaries`**: Interpret bounded-context isolation into layout-neutral .go-arch-lint.yml rules, canonical <ctx>/infra subpackages, one-concept-per-file cohesion, and runnable cmd/ entrypoints.
- **`eventsalsa-choreo-trace`**: Instrument test-only eventsalsa.dev/choreo/trace decorators around real production adapters and run flat real-PostgreSQL integration suites exporting CHOREO_TRACE_OUT.
- **`eventsalsa-configure`**: Configure and bootstrap repository structure, tooling, .go-arch-lint.yml, add-on wiring, and a concise AGENTS.md Project Profile on Day-0 greenfield setup or Day-2 add-on additions before eventsalsa-sdd.
- **`eventsalsa-cqrs`**: Interpret commands, events, policies, queries, rejections, causation, ACLs, and versioned public contracts in Go using pure Decider models, spectest, command.Bus, and query.Bus.
- **`eventsalsa-encryption`**: Interpret @encrypt(erasable|rotatable [, by: <field>]) annotations into subject-scoped crypto-shredding, rotatable DEKs, encrypted snapshots, HMAC blind indexes, and stateless transit sealing.
- **`eventsalsa-event-sourcing`**: Interpret aggregates, versioned events, projections, and reactors as append-only Event-Sourced streams using eventsalsa/store, snapshot, cqrs/persistence/postgres, and consumer.
- **`eventsalsa-messaging`**: Interpret cross-context contracts, transactional outboxes, broker-routed policies, durable dead-lettering, causal metadata, and supervised async workers cleanly.
- **`eventsalsa-oracle`**: Run independent two-session clean-room verification (symbolic gates, Spec Closure traceability, blind acceptance probes, semantic fidelity, and whole-system infra.md drift audits) isolated from builders.
- **`eventsalsa-query-builder`**: Interpret complex or dynamic SQL queries safely on both read-side query.Bus handlers and write-side State-Based repositories using parameterized query builders (Squirrel recommended).
- **`eventsalsa-refactoring`**: Refactor stacked or bloated Go files and misplaced <ctx>/infra subpackages incrementally into cohesive single-concept files and canonical subpackages on touched code.
- **`eventsalsa-runtime-config`**: Load, validate, and isolate typed runtime application configuration from environment variables with fail-fast startup errors and redacted secrets.
- **`eventsalsa-sdd`**: Run the thin architect-led spec-driven development pipeline (Gate 1 Spec Freeze, Gate 2 fresh delegated Builder, Gate 3 mandatory clean-room Oracles) for greenfield builds, spec changes, and retirements.
- **`eventsalsa-state-based`**: Interpret aggregates as relational PostgreSQL state using eventsalsa.dev/cqrs/persistence, explicit pgx transactions, version-checked OCC, read-only queries, and transactional outboxes.
- **`eventsalsa-tactical`**: Define bounded contexts, aggregates, commands, events, policies, projections, contracts, actors, external systems, scenarios, and living specs in .choreo and domain.md, and verify them with choreo and eventsalsa CLI gates.
- **`eventsalsa-dlq`**: Durable PostgreSQL dead-letter queue guardrails: decoupled hot/archive tables, non-dropping capture, explicit redrive semantics, GDPR scrubbing, and optional cmd/dlq CLI
- **`eventsalsa-fx`**: Uber fx DI composition root boundaries with decoratable runtime bindings
- **`eventsalsa-github-ci`**: Least-privilege GitHub Actions CI & security gates (fmt, lint, arch, specs, events, choreo, SHA pinning)
- **`eventsalsa-monorepo`**: Monolith-first monorepo layout (specs/, services/backend/, contracts/, clients/, infra/, testing/) and scoped shared kernels
- **`eventsalsa-openapi-ogen`**: Thin contract-first OpenAPI + ogen REST handlers delegating to command.Bus and query.Execute
- **`eventsalsa-pr-workflows`**: Integrate choreography diffs, checks, and visual previews cleanly into PR workflows
- **`eventsalsa-proto-buf`**: Protobuf public contracts, package versioning, reproducible buf codegen, and safe boundary decoding
- **`eventsalsa-schema-isolation`**: Per-BC PostgreSQL schema isolation via NOINHERIT CQRS login roles, SET LOCAL ROLE, and dedicated worker roles
- **`eventsalsa-storming`**: Event Storming workshop facilitation producing session-scoped .choreo specs and domain.md files
- **`eventsalsa-testing-e2e`**: Black-box end-to-end testing guardrails: cold-start isolation, real auth/RBAC, canary secrecy, DLQ durability, and runner choices
- **`eventsalsa-ux`**: Optional client UI/UX spec separation (DESIGN.md visual system + ux.md behavioral flows under specs/_ux/)
<!-- eventsalsa-kit:end -->

## Project Profile

- **Layout:** Backend-only monorepo (`services/backend/`, `contracts/{openapi,protos}/`, `infra/{local,e2e}/`, `testing/e2e/`). `clients/` is deferred; `specs/` is omitted until `eventsalsa-sdd` starts.
- **Go module:** `github.com/example/treasury-ledger/services/backend` (`cmd/server`, `cmd/worker`, `cmd/dlq`).
- **Migrations & schema isolation:** Per-BC SQL migrations under `internal/component/<ctx>/infra/migrations/` using `goose` (`go tool goose`), targeting PostgreSQL 17 (`postgres:17-alpine`) with `app_migrator`, `LOGIN NOINHERIT` `app_rw`/`app_ro` base roles, `<bc>_rw`/`<bc>_ro` schema-scoped roles, and `<bc>_worker` roles. Local role bootstrap lives in `infra/local/init-roles.sh` (out-of-band env passwords, never in SQL migrations).
- **Broker & Compose isolation:** NATS JetStream (`nats:2-alpine`). Local stack: `infra/local/compose.yaml` (`iter13-treasury-ledger`, host ports: DB `19200`, API `19201`, NATS `19202`, NATS mon `19203`). E2E override: `infra/e2e/compose.override.yaml` (`iter13-treasury-ledger-e2e`, ephemeral `tmpfs` volumes, host ports: DB `19210`, API `19211`, NATS `19212`, NATS mon `19213`). All host-exposed ports stay strictly within `19200-19249`.
- **Edge, logging & observability:** REST only (`openapi-ogen`, no gRPC or MCP), stdlib `log/slog` JSON, OpenTelemetry deferred.
- **Active add-on wiring:**
  - `proto-buf`: `contracts/protos/buf.yaml`, `contracts/protos/buf.gen.yaml`, module-pinned `buf` and `protoc-gen-go`.
  - `openapi-ogen`: `contracts/openapi/`, module-pinned `ogen`.
  - `dlq`: `cmd/dlq` operator CLI stub; archive partitioning strategy deferred to `specs/infra.md`.
  - `testing-e2e`: Venom runner via `testing/e2e/run.sh` and `testing/e2e/venom/*.yml` (no Bruno OpenCollection).
  - `github-ci` & `pr-workflows`: `.github/workflows/ci.yml` (SHA-pinned, read-only permissions; release publishing deferred), `.github/pull_request_template.md`.
- **Pinned `go.mod` tools (stable only):** `buf` (`v1.74.0`, stepped back from `v1.76.0`/`v1.75.0` to avoid `protobuf` pre-release/pseudo-version), `protoc-gen-go`, `ogen`, `goose`.
- **Host verification CLIs:** `go-arch-lint`, `golangci-lint`, `gosec`, `govulncheck`, `eventsalsa`, `choreo`, `venom`.
- **Command shortcuts:** `make verify`, `make e2e`, `make dev-up`, `make dev-down`, `make test-integration`, `make arch`, `make lint`, `make security`, `make buf-lint`, `make specs`.
- **Required project verification gates (alongside baseline gates):**
  1. `make test-integration` — live PostgreSQL integration tests (`-tags=integration`, with `CHOREO_TRACE_OUT` once `.choreo` specs exist).
  2. `make e2e` — cold-start containerized Venom suite against `infra/local/compose.yaml` + `infra/e2e/compose.override.yaml` under isolated project `iter13-treasury-ledger-e2e` and ports `19210-19213` with guaranteed teardown.
  3. `make buf-lint` and `go generate ./...` idempotency check (plus `make buf-breaking` on PRs once `.proto` files exist).
  4. `make lint` (`golangci-lint`) and `make security` (`gosec -exclude-generated ./... && govulncheck ./...`).
- **Architecture & runtime choices source of truth:** [specs/infra.md](specs/infra.md) (frozen for Release 1; single source of truth for persistence style, broker, DLQ, encryption, auth, and pool sizing).

