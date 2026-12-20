# AI Factory Benchmark — Iteration 5

Tracking issue: [eventsalsa/eventsalsa#156](https://github.com/eventsalsa/eventsalsa/issues/156)

## Baseline

- `eventsalsa v0.0.11` (`eventsalsa init -packs recommended -addons monorepo`)
- `choreo v0.0.15` / `choreo/trace v0.0.7`
- Git SHA-256 isolated worktrees (`self` Coordinators driving `grok-bridge` `deepseek-flash` builders + independent `read_only` Oracles)
- Wave 1 (Greenfield) + Wave 2 (Day-2 Evolution) completed in ~38 min wall time

## Scorecard

| Project | PR | Stack / Capabilities Tested | `choreo diff -base ./specs -head <trace>` | `choreo verify` | Oracle (W1 → W2) | Codebase & Worker Metrics |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| [`clinic-queue/`](./clinic-queue/) | [#2](https://github.com/eventsalsa/benchmarks/pull/2) (`7fc3a22`) | Event-Sourced 2 BCs, `@encrypt(erasable, by: patient_id)` + crypto-shredding, `-> noop`, Protobuf | `+0 / -0 / ~0` (W1 & W2) | PASS (standalone `noop` scenario) | FAIL → **PASS** | 73 files, 8,076 Go lines (max non-gen prod `399L`). `365` turns, `1,967s`, `60.5M` tokens |
| [`treasury-ledger/`](./treasury-ledger/) | [#3](https://github.com/eventsalsa/benchmarks/pull/3) (`5e37271`) | Event-Sourced 2 BCs (`snapshot every 5`), `external BankPayoutGateway`, `.v1 deprecated -> .v2` (`choreo check -spec`), `v2 upcasts v1`, `-> noop` | `+0 / -0 / ~0` (W1 & W2) | FAIL (upstream [#232](https://github.com/eventsalsa/eventsalsa/issues/232)) | FAIL → **PASS** | 84 non-gen `.go` files, 6,620 lines (max non-gen prod `270L`). `344` turns, `2,010s`, `64.4M` tokens |
| [`library-loans/`](./library-loans/) | [#1](https://github.com/eventsalsa/benchmarks/pull/1) (`0ab20c7`) | State-Based PG CQRS + `watermill-sql/v4` outbox (zero `store`/`consumer`/`cqrspostgres` in prod), conditional `LoanReturned` branching, `RecordProjectionUpdate`, `-> noop` | `+0 / -0 / ~0` (W1 & W2) | FAIL (upstream [#232](https://github.com/eventsalsa/eventsalsa/issues/232)) | FAIL → **PASS** | 59 `.go` files, 4,420 lines (max non-gen prod `270L`). `282` turns, `1,895s`, `41.0M` tokens |

All 3 passed `gofmt`, `go vet`, `go test -race`, `go-arch-lint check`, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict`, `go generate` reproducibility (where applicable), and PostgreSQL integration suites.

## Follow-Up Issues Filed (`eventsalsa/eventsalsa`)

- [#232](https://github.com/eventsalsa/eventsalsa/issues/232) — `choreo` / `choreo/trace`: `checkNoopFlowTraces` sibling-trace bug (3/3), `commandId` canonical root-sort bug (2/3), redundant `on E { projects P }` lint/dedup, `choreo_grammar` `-> noop` check.
- [#233](https://github.com/eventsalsa/eventsalsa/issues/233) — `encryption` / `store` / `consumer`: `DestroyKeys` hard-DELETE key resurrection hazard, `eventmap-gen` native upcast gap, `consumer` README `MaxConcurrentHandlers` drift, `choreo/trace` indirect deps in State-Based `go.mod`, `protoc` & Watermill truncate order notes.
- [#234](https://github.com/eventsalsa/eventsalsa/issues/234) — `kit`: `go-arch-lint` `<ctx>/infra` self-dep & `migrations` component, `reaches` domain-events-only clarification, `FromStateRepository`, `GetActiveKey`-only codec & tombstone rules, per-BC `consumer` schema qualification, and `grok-bridge`/`sha256` sandbox notes.
