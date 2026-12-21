# AI Factory Benchmark — Iteration 6

Tracking issue: [eventsalsa/eventsalsa#156](https://github.com/eventsalsa/eventsalsa/issues/156)

## Baseline

- `eventsalsa v0.0.12` (`eventsalsa init -packs recommended -addons monorepo`)
- `choreo v0.0.16` / `choreo/trace v0.0.7`
- `encryption v0.3.0` (native erasure tombstones + `DeleteKeys`)
- Isolated worktrees (`self` Coordinators driving `grok-bridge` `deepseek-flash` builders + independent fresh `read_only` Oracles)
- Wave 1 (Greenfield) + Wave 2 (Day-2 Evolution), strictly isolated from `iteration-05/`

## Scorecard

| Project | PR | Stack / Capabilities Tested | `choreo verify` (W1 / W2) | `choreo diff -base ./specs -head <trace>` | Oracle (W1 → W2) | Codebase & Worker Metrics |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| [`clinic-queue/`](./clinic-queue/) | [#9](https://github.com/eventsalsa/benchmarks/pull/9) (`52e4a09`) | Event-Sourced 2 BCs, `@encrypt(erasable, by: patient_id)`, `002_encryption_keys_tombstones.sql`, `DestroyKeys` → `ErrKeyDestroyed`, reusable `DeleteKeys`, mixed `succeeded`+`noop`, Protobuf | **PASS** (`27` / `46` nodes) | `+0 / -0 / ~0` (W1 & W2) | `FAIL → PASS` → **`PASS`** | 106 non-gen `.go` files, 9,500 lines (max non-gen prod `303L`). `388` turns, `3,261s`, `62.7M` tokens |
| [`treasury-ledger/`](./treasury-ledger/) | [#7](https://github.com/eventsalsa/benchmarks/pull/7) (`cee20ef`) | Event-Sourced 2 BCs (`snapshot every 5`), `external BankPayoutGateway`, `.v1 deprecated -> .v2` (`choreo check -spec` PASS), `v2 upcasts v1`, mixed `succeeded`+`noop` | **PASS** (`81` / `81` nodes) | `+0 / -0 / ~0` (W1 & W2) | `FAIL → PASS` → **`PASS`** | 103 non-gen `.go` files, 6,983 lines (max non-gen prod `120L`). `295+` turns, `2,666s` (`2,037s` completed), `43.2M` tokens |
| [`library-loans/`](./library-loans/) | [#8](https://github.com/eventsalsa/benchmarks/pull/8) (`8115754`) | State-Based PG CQRS + `watermill-sql/v4` outbox (zero `store`/`consumer`/`cqrspostgres` in prod), conditional `LoanReturned` branching, reservation queue, sibling `ReturnCopy` random `commandId` parity, mixed `succeeded`+`noop` | **PASS** (`48` / `131` nodes) | `+0 / -0 / ~0` (W1, W2 & run1-vs-run2) | `FAIL → PASS` → `FAIL → FAIL →` **`PASS`** | 76 non-gen `.go` files, 6,390 lines (max non-gen prod `257L`). `388` turns, `3,080s`, `50.1M` tokens |

All 3 passed `gofmt`, `go vet`, `go test -race`, `go-arch-lint check`, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict` (zero `CHOREO104` warnings), `go generate` reproducibility, `choreo verify`, `choreo diff` (`+0 / -0 / ~0`), and live PostgreSQL integration suites via `testcontainers`.

## Improvements Confirmed vs. Iteration 5

- **`choreo verify` jumped from 1/3 PASS → 3/3 PASS** across mixed `-> succeeded` + `-> noop` scenarios (`#236` fixed `checkNoopFlowTraces`).
- **Canonical root-sort parity verified live** (`library-loans` run1-vs-run2 across 3 sibling `ReturnCopy` roots with distinct random `commandId` UUIDs produced `+0 / -0 / ~0 nodes, 0 touched flows`).
- **Native erasure tombstones & `DeleteKeys` (`encryption v0.3.0`) exercised end-to-end** in `clinic-queue` (both `DestroyKeys` → `ErrKeyDestroyed` and reusable `DeleteKeys`).
- **File cohesion improved further:** max non-gen prod file sizes dropped cleanly (`treasury-ledger` `270L → 120L`, `clinic-queue` `399L → 303L`, `library-loans` `270L → 257L`).

## Key Follow-Up Findings

1. **`encryption` (`v0.3.0`):** `postgres.Store.GetActiveKey` / `GetKey` return `ErrKeyNotFound` without checking tombstones and `isDestroyed` is unexported, forcing secondary-aggregate writes to query `infrastructure.encryption_keys_tombstones` directly to surface `ErrKeyDestroyed`. Consider exporting `IsDestroyed` (or a dedicated check helper).
2. **`choreo/trace` (`v0.0.7`):**
   - `WrapInlineProjection` `readModel` default mismatch: spec compiler defaults `readModel` to `<bc>.<projection_name>`; passing bare `<projection_name>` caused `6` `~readModel` diffs (`eventsalsa-choreo-trace` skill should call this out explicitly).
   - `RecordEventEmission` mints its own UUID and writes immediately, forcing State-Based outbox apps to drop down to `choreo.Recorder.BoundedContext(...).RecordStepCtx` with a caller-supplied `Step.StepID` to buffer post-commit emission while storing `TraceState` in the outbox.
   - `choreo/trace@v0.0.7` requires `cqrs/persistence/postgres v0.0.2` while `snapshot@v0.0.4` needs `v0.0.3`.
3. **`choreo diff` on `.v1 -> .v2` contract evolution:** Replacing a contract boundary marks the entire downstream subgraph removed/added (`+39 / -39 / ~0` across 3 flows) even when downstream nodes/edges are structurally unchanged.
4. **`store/eventmap-gen` (already tracked in [#237](https://github.com/eventsalsa/eventsalsa/issues/237)):** No native `v1 -> v2` upcast hook generation; `treasury-ledger` invoked `UpcastFrom` explicitly inside persistence wrappers.
5. **`kit` skill/doc notes:** Call out separate Go module paths (`cqrs/persistence`, `cqrs/persistence/postgres`, `choreo/trace`), `watermill-sql/v4` `GenerateMessagesTableName` for single-table outboxes, `watermill v1.5.3` `AddNoPublisherHandler` signature, and `protoc -I .../contracts/protos` + `buf lint` `PACKAGE_SAME_GO_PACKAGE`.
6. **External tooling (`grok-bridge`, `rtk`):** `grok-bridge` `cancel_task` killed `bwrap` while leaving an orphaned child `grok` PID writing concurrently (`treasury-ledger`), and omits `total_cost_usd` (`null`) for `deepseek-flash`; `rtk go test -tags=integration -c` misreports compile-only runs as `"No tests found"`.
