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

## Project Profile (`library-loans`)

- **Layout:** Backend-only monorepo (`specs/`, `services/backend/`, `contracts/{openapi,protos}/`, `infra/{local,e2e}/`, `testing/e2e/`; `clients/` deferred).
- **Go module path:** `github.com/example/library-loans/services/backend` (`go 1.27.5`; codegen/migration tools pinned via `go.mod` `tool` directives: `buf`, `protoc-gen-go`, `ogen`, `goose`; verification CLIs installed on host: `go-arch-lint`, `golangci-lint`, `gosec`, `govulncheck`, `eventsalsa`, `choreo`, `venom`).
- **Database & migrations:** PostgreSQL 17 (`postgres:17-alpine`) with `schema-isolation` (per-BC migrations under `services/backend/internal/component/<ctx>/infra/migrations/` using `goose`, owned by `app_migrator`; `NOINHERIT` `app_rw`/`app_ro` + `<bc>_rw`/`<bc>_ro` + `<bc>_worker`). Out-of-band role bootstrap SQL: [roles.sql](infra/local/postgres/roles.sql), reference template: [schema-template.sql](infra/local/postgres/schema-template.sql), local env password injector: [init-roles.sh](infra/local/postgres/init-roles.sh).
- **Local dev & broker:** NATS JetStream (`nats:2.11-alpine`) + PostgreSQL 17 under Compose project `iter13-library-loans` ([compose.yaml](infra/local/compose.yaml); host ports: API `19300`, Postgres `19301`, NATS `19302`, NATS monitor `19303`).
- **E2E stack & isolation:** Layered override [compose.override.yaml](infra/e2e/compose.override.yaml) under Compose project `iter13-library-loans-e2e` (ephemeral `tmpfs`; host ports: API `19310`, Postgres `19311`, NATS `19312`, NATS monitor `19313`), executed by [run.sh](testing/e2e/run.sh) with Venom (`testing/e2e/venom/*.yml`).
- **Entrypoints & runtime choices:** REST-only OpenAPI + `ogen` edge (`internal/delivery/`), Uber `fx` composition root (`internal/bootstrap/`), stdlib `log/slog` JSON logging, split binaries (`cmd/api`, `cmd/worker`, `cmd/dlq` operator CLI, `cmd/migrate`), OpenTelemetry deferred, MCP disabled, `dlq_archive` partitioning deferred to specs.
- **Specs & architecture source of truth:** [specs/infra.md](specs/infra.md) and per-BC `specs/<ctx>/domain.md` own runtime and business decisions.
- **Command shortcuts:** `make check`, `make fmt`, `make vet`, `make lint`, `make test`, `make build`, `make arch`, `make generate`, `make buf-lint`, `make buf-breaking`, `make security`, `make specs`, `make test-integration`, `make test-e2e`, `make local-up`, `make local-down`.
- **CI & PR workflows:** Least-privilege GitHub Actions ([ci.yml](.github/workflows/ci.yml), SHA-pinned actions) and selective choreography PR template ([pull_request_template.md](.github/pull_request_template.md)). Container/release publishing deferred.

### Required Verification Gates (for `eventsalsa-oracle` alongside baseline gates)

1. Standard backend gates: `make check` (`gofmt`, `go vet`, `go build`, `go test -race -count=1 ./...`, `go-arch-lint check --project-path services/backend`, `buf lint`, `eventsalsa check-specs -dir .`), `make lint`, and `make security`.
2. Live PostgreSQL integration suite: `make test-integration` with `CHOREO_TRACE_OUT` captured from wrapped real production adapters.
3. Containerized black-box E2E API suite: `make test-e2e` (`./testing/e2e/run.sh` against Compose project `iter13-library-loans-e2e` on ports `19310-19313` with clean cold start and teardown).

