<!-- eventsalsa-kit:begin -->
# Eventsalsa Architectural Rules

Core Clean Architecture, Bounded Context, and CQRS invariants for `eventsalsa` Go services.

## 1. Clean Architecture & Bounded Context Isolation

- **Domain core (`<context>/domain`):** Depends solely on itself, the Go standard library (plus `eventsalsa.dev/spectest` in `*_test.go`), and an optional minimal Shared Kernel. Keep any Shared Kernel tiny (immutable value primitives only) and never use it to leak domain state or weaken bounded-context containment. Define business refusals as exported sentinel errors distinguishable from infrastructure faults, classified centrally on the command bus.
- **Outer adapters (`<context>/infra`) and delivery edges:** `<context>/infra` adapters depend inward on their own context's `<context>/domain` and `<context>/public`, plus external `*/public` contracts via Anti-Corruption Layers (ACL)—never on another context's Domain or Infra. Isolate third-party external gateway clients (Outbound ACLs translating domain inputs to HTTP/gRPC/SDK calls) inside `<context>/infra`, injecting transport dependencies from `bootstrap` without exposing external SDKs to `<context>/domain`. Delivery entrypoints (HTTP, gRPC, CLI, including third-party inbound webhooks after signature verification) depend solely on `*/public` contracts and wired buses rather than `<context>/domain` or `<context>/infra`.
- **Published contracts:** Cross-context integration flows exclusively through immutable, versioned **Published Contracts** translated at Outbound and Inbound ACLs.
- **Composition root (`bootstrap`):** Instantiates and wires domain and adapter components into runnable CQRS buses and background daemons without containing business rules or owning external transport servers and routes. External delivery packages mount servers and CLI handlers over those wired buses.
- **Test tracing isolation:** Keep choreography tracing (`eventsalsa.dev/choreo`) strictly in test packages (`*_test.go`).

## 2. Tactical CQRS & Transactional Consistency

- **Write/read separation:** Mutate state exclusively via `command.Bus` (`error`) and serve presentation, API, and reporting reads via `query.Bus` (`query.Execute[R]`), mounting `query.DisallowInCommandMiddleware()` to enforce command-scope read isolation at runtime. Write paths must not invoke `query.Bus` or rely on async/presentation read models for invariants. Prefer single-aggregate invariants or async policies/compensations; for genuine set-based or cross-aggregate constraints (e.g., uniqueness, hard quotas), enforce them inside the write transaction via DB constraints, reservation tables, or same-transaction inline lookup tables. Match exact concrete types (`T` vs `*T`) across buses.
- **Single-command, single-aggregate atomicity:** Dispatch at most one command intent per delivery or inbound ACL request, committing **at most one aggregate** mutation per database transaction (alongside optional same-transaction inline projections). Coordinate multi-aggregate workflows asynchronously through committed events triggering pure domain policies that issue independent follow-up commands.
- **Edge auth & bus pipelines:** Authenticate callers and enforce authorization at the delivery edge before `command.Bus`. Order command middlewares outermost-first: `command.ObservabilityMiddleware -> command.DisallowNestedCommandMiddleware -> [optional inner / test trace middleware] -> command.ErrorClassifierMiddleware -> command.RetryMiddleware`, keeping rejections distinguishable via `command.IsRejected(err)`, and mount `query.ObservabilityMiddleware -> query.DisallowInCommandMiddleware` on `query.Bus`. Pass transactions explicitly; never store them in `context.Context`. Delivery and external ingress edges act as trust boundaries: keep internal errors explicit for domain logic and observability, map untrusted edge failures to uniform, non-disclosing external responses, and keep transport acknowledgements decoupled from domain outcomes.
- **Immutable versioned contracts:** Explicitly version all public commands, queries, integration contracts, and persisted domain event schemas (`v1`, `v2`, ...), introducing new versions side-by-side rather than mutating released schemas in place.

## 3. Tactical Definition vs. Implementation Interpretation

- Keep tactical modeling (aggregates, commands, events, policies, read models, contracts, ACLs, external systems) decoupled from persistence, transport, and messaging mechanics; baseline skills and enabled add-ons define how they map to Go.

## 4. Baseline Verification Gates

1. `gofmt -l .` returns empty output and `go vet ./...` passes.
2. `go test -race -count=1 ./...` passes.
3. `go-arch-lint check` passes when `.go-arch-lint.yml` is configured.
4. `eventsalsa check-events -dir . [-against main]` passes when domain events exist, and `eventsalsa check-specs -dir . [-level strict|loose]` passes when a `specs/` bundle exists.
5. When `specs/` contains `.choreo` specs: `choreo lint -strict`, live trace capture (`CHOREO_TRACE_OUT`), `choreo verify`, and `choreo diff -base ./specs -head <trace>` pass with `+0 / -0 / ~0`. Choreography trace spans must originate from wrapping real production adapters, never manually synthesized in tests.
6. Anchor deterministic Go codegen in committed, idempotent `//go:generate` directives using module-pinned `go run` / `go tool` invocations (`go generate ./...` stays clean); run one-off/timestamped migration generators manually.

<!-- eventsalsa-kit-addons: github-ci,monorepo,openapi-ogen,proto-buf -->

## Active Eventsalsa Skills

Full skill guides live in `.agents/skills/<name>/SKILL.md`:

- **`eventsalsa-boundaries`**: .go-arch-lint.yml (v3) dependency boundaries across any layout and generic file cohesion rules preventing taxonomy-based stacking inside Go packages.
- **`eventsalsa-choreo`**: .choreo specification grammar, context-scoped specs/ bundle layout (<ctx>/<ctx>.choreo, domain.md, optional infra.md, scenarios, journeys), choreo CLI (fmt/lint/verify/diff/check), and eventsalsa check-specs/check-events gates.
- **`eventsalsa-choreo-trace`**: Test-only eventsalsa.dev/choreo/trace instrumentation for Event-Sourced and State-Based flows, projections (WrapInlineProjection and RecordProjectionUpdate), reactors, relays, ACLs, external calls, and CHOREO_TRACE_OUT export.
- **`eventsalsa-configure`**: Configure and bootstrap repository structure, tooling, .go-arch-lint.yml, add-on wiring, and a concise AGENTS.md Project Profile on Day-0 greenfield setup or Day-2 add-on additions before eventsalsa-spec-workflow.
- **`eventsalsa-cqrs`**: Write/read bus separation (command.Bus vs. query.Bus), concrete type matching, rejection classification, causation propagation, versioned public contracts, and ACLs.
- **`eventsalsa-encryption`**: Implement subject-scoped erasable crypto-shredding, rotatable envelope encryption, stateless encryption in transit (SealedPayload, envelope.Seal/Open), eventmap-gen -custom field codecs, encrypted snapshots, and HMAC blind indexes cleanly.
- **`eventsalsa-event-sourcing`**: Event-Sourced persistence with eventsalsa/store, migrate-gen, eventmap-gen, snapshot, cqrspostgres (InTx/InReadTx, inline projections, batch EventCodec), async consumer (Projector/Reactor, DLQs), PgBouncer/pools, and testcontainers-go.
- **`eventsalsa-oracle`**: Run independent verification passes (symbolic gates, Spec Closure -> spectest traceability, blind acceptance tests, clean-room semantic fidelity, and whole-system infra.md drift audits) isolated from implementation builders.
- **`eventsalsa-refactoring`**: Refactor stacked or bloated Go files and misplaced <ctx>/infra/ subpackages into cohesive single-concept files and canonical subpackages on touched code.
- **`eventsalsa-spec-workflow`**: Run an architect-led multi-stage workflow for greenfield builds, spec changes, and feature eliminations—negotiating and locking .choreo, domain.md, and optional infra.md specs first before cohesive implementation and clean-room Oracle verification.
- **`eventsalsa-state-based`**: State-Based PostgreSQL CQRS with persistence.StateRepository[S], persistence.FromStateRepository, persistence.NewAdapter + pgx.BeginFunc, WHERE version = $N OCC, explicit read-only tx, PgBouncer/pool sizing, and testcontainers-go.
- **`eventsalsa-tactical`**: Tactical DDD concepts (Bounded Context, Aggregate, Command, Event, Policy, Read Model, Contract, ACL, External), functional Decider[S, E], exported sentinels, spectest, and Event-Sourced vs. State-Based selection.
- **`eventsalsa-watermill`**: Implement cross-context contracts, BYTEA SQL outboxes (outbox_messages / outbox_offsets), TxReactor command outboxes, envelope-encrypted queued messages, router/DLQ middleware ordering, causation propagation, and runnable cmd/ worker entrypoints with Watermill.
- **`eventsalsa-github-ci`**: GitHub Actions CI & Security gates (fmt, lint, go-arch-lint, check-events, choreo verify/diff, gosec, SHA pinning)
- **`eventsalsa-monorepo`**: Monolith-first monorepo layout (services/backend/, clients/, contracts/, specs/), blast-radius shared kernels, and trunk-based hotfixes
- **`eventsalsa-openapi-ogen`**: Thin OpenAPI + ogen transport handlers delegating cleanly to command.Bus and query.Execute
- **`eventsalsa-proto-buf`**: Protobuf public contracts, *pb pointer discipline, timestamppb guards, protojson, and gosec flags
<!-- eventsalsa-kit:end -->

## Project Profile

- **Layout & module:** Monolith-first monorepo (`eventsalsa-monorepo`). Backend module lives at `services/backend/` (`github.com/example/treasury-ledger/services/backend`) with `cmd/server` (REST HTTP API) and `cmd/worker` (async/background processing). Bounded contexts go under `services/backend/internal/component/<ctx>/{domain,public,infra}/`. `specs/` is omitted until `eventsalsa-spec-workflow` begins.
- **Contracts & tooling:** Protobuf schemas under `contracts/protos/` (`buf.yaml`, `buf.gen.yaml`); OpenAPI contracts under `contracts/openapi/`. Codegen/migration CLIs (`buf`, `protoc-gen-go`, `ogen`, `goose`) are pinned via Go `tool` directives in `services/backend/go.mod`; persistence-specific generators are deferred until `specs/infra.md` locks the persistence style.
- **Migrations & schema isolation:** Global `services/backend/migrations/` managed via `goose`, using **distinct PostgreSQL schemas per bounded context** within one PostgreSQL instance.
- **Local dev environment:** `infra/compose/docker-compose.yml` (project `iter11-treasury-ledger`) runs PostgreSQL 17 (`127.0.0.1:18201->5432`) and NATS JetStream (`127.0.0.1:18202->4222`, monitor `127.0.0.1:18203->8222`). API server defaults to `:18200` (all host ports stay within `18200-18249`).
- **Edge, observability & MCP:** REST only (`openapi-ogen`), stdlib `log/slog`, OpenTelemetry deferred, no MCP server.
- **Command shortcuts (`Makefile`):** `make verify` (fmt, vet, build, race tests, `go-arch-lint`), `make generate`, `make up` / `make down`, `make migrate-up` / `make migrate-status`, `make test-integration`, `make e2e`.
- **CI:** `.github/workflows/ci.yml` (least-privilege, SHA-pinned actions).
- **Project-specific verification gates (run alongside baseline gates during Oracle verification):**
  - `make test-integration` (live PostgreSQL integration tests under `services/backend/integration_test/` with `-tags=integration`)
  - `make e2e` (Venom API suite in `testing/e2e/api/` against the running `iter11-treasury-ledger` Compose stack with PostgreSQL + NATS JetStream)
- **Runtime & architecture source of truth:** See [specs/infra.md](specs/infra.md).

