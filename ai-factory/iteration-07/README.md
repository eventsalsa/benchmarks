# AI Factory Benchmark — Iteration 7

Tracking issue: [eventsalsa/eventsalsa#156](https://github.com/eventsalsa/eventsalsa/issues/156)

## Baseline

- `eventsalsa v0.0.14` (`eventsalsa init -packs recommended -addons monorepo`)
- `choreo v0.0.18` / `choreo/trace v0.0.9`
- `encryption v0.4.0` (native erasure tombstones, `DeleteKeys`, exported `postgres.IsDestroyed`)
- Isolated worktrees driving `deepseek-flash` builders + fresh independent `read_only` Oracles
- Wave 1 (Greenfield) + Wave 2 (Day-2 Evolution), strictly isolated from `iteration-05/` and `iteration-06/`

## Scorecard

| Project | PR | Stack / Capabilities Tested | `choreo verify` (W1 / W2) | `choreo diff -base ./specs -head <trace>` | Oracle (W1 → W2) | Codebase & Worker Metrics |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| [`clinic-queue/`](./clinic-queue/) | [#13](https://github.com/eventsalsa/benchmarks/pull/13) (`878355e`) | Event-Sourced 2 BCs, `@encrypt(erasable, by: patient_id)`, `DestroyKeys` → `ErrKeyDestroyed`, `DeleteKeys`, exported `IsDestroyed`, `WrapInlineProjection` bare `readModel` normalization, mixed `succeeded`+`noop`, Protobuf | **PASS** (`65` / `75` nodes) | `+0 / -0 / ~0` (W1 & W2) | `FAIL → PASS` → **`PASS`** | 113 non-gen `.go` files, 9,859 lines (max non-gen prod `279L`). `588` turns, `3,888s`, `103.2M` tokens |
| [`treasury-ledger/`](./treasury-ledger/) | [#11](https://github.com/eventsalsa/benchmarks/pull/11) (`551aad1`) | Event-Sourced 2 BCs (`snapshot every 5`), bare outbound-only `external BankPayoutGateway`, inbound `external BankWebhook { dispatches ... via "..." }`, dual `actor`+`policy` `RetryPayout`, `.v1 deprecated -> .v2` (`choreo check -spec` PASS), `v2 upcasts v1` | **PASS** (`129` / `129` nodes) | `+0 / -0 / ~0` (W1 & W2) | `FAIL → PASS` → **`PASS`** | 86 non-gen `.go` files, 6,269 lines (max non-gen prod `236L`). `332` turns, `2,173s`, `51.2M` tokens |
| [`library-loans/`](./library-loans/) | [#12](https://github.com/eventsalsa/benchmarks/pull/12) (`f1ee722`) | Pure State-Based PG CQRS + `watermill-sql/v4` outbox (zero `store`/`consumer`/`cqrspostgres` imports), conditional `LoanReturned` branching via `LateReturnRecorded`, reservation queue, sibling `ReturnCopy` parity, `trace.WithEventStepID` + `trace.NewTxBuffer` | **PASS** (`53` / `106` nodes) | `+0 / -0 / ~0` (W1, W2 & `run1`-vs-`run2`) | **`PASS`** → **`PASS`** | 78 non-gen `.go` files, 7,326 lines (max non-gen prod `221L`). `292` turns, `2,389s`, `671K` in / `585K` out (cache-read N/R) |

All 3 passed `gofmt`, `go vet`, `go vet -tags=integration`, `go generate` idempotency, `go test -race`, `go-arch-lint check`, `buf lint`, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict`, live PostgreSQL integration suites via `testcontainers-go`, `choreo verify`, `choreo diff` (`+0 / -0 / ~0`), and fresh Oracles on both waves.

## Improvements Verified vs. Iteration 6

- **Context-scoped `.choreo` DSL (`#252`) 3/3 clean:** Zero `actors.choreo`, zero `public`/`by`/`from` on `command`, zero `PublicCommand`/`WithPublicCommands()`. Dual `actor`+`policy` (`RetryPayout`), bare outbound-only `external BankPayoutGateway`, and inbound `external BankWebhook { dispatches ... via "..." }` all passed first try.
- **`encryption/postgres` `IsDestroyed` (`v0.4.0`):** `clinic-queue` discovered and used `IsDestroyed` natively in 4 production sites with zero direct SQL against `encryption_keys_tombstones` in prod.
- **`WrapInlineProjection` auto-prefixing (`choreo/trace v0.0.9`):** Zero `~readModel` diffs on the first `choreo verify` in both Wave 1 and Wave 2 of `clinic-queue`.
- **`trace.WithEventStepID` + `trace.NewTxBuffer` zero-creep verified:** `library-loans` kept tracing strictly inside `integration_test/fixture_test.go` with zero `choreo`, `TxBuffer`, `TxRunner`, or test-only commit-hook references in `internal/` or `cmd/`, and hit first-try Oracle `PASS` on both Wave 1 and Wave 2 (up from `FAIL -> PASS -> FAIL -> FAIL -> PASS` in Iteration 6).
- **`choreo/trace v0.0.9` MVS deps clean:** Zero downgrade conflicts with `snapshot v0.0.4` and `cqrs/persistence/postgres v0.0.3`.
- **Max non-gen prod file sizes improved in 2/3 projects:** `clinic-queue` `303L → 279L`, `library-loans` `257L → 221L` (`treasury-ledger` `120L → 236L`).

## Key Follow-Up Findings

1. **`choreo/diff` ([eventsalsa#274](https://github.com/eventsalsa/eventsalsa/issues/274)):** `treasury-ledger` W1-vs-W2 spec diff still reported `+43 / -43 / ~0` (`86` unchanged, `4/24` touched flows) because `normalizeAncestorContractSegment` normalizes `.v<digits>` only in `fields[4]` (`boundaryTarget`), missing version labels in the `BoundaryIntegrationEvent` `Name` (`fields[2]`, e.g., `"Expense Approved v1"` → `"Expense Approved v2"`). `Contract & Node Changes` also repeats identical boundary bullets once per flow (24 lines instead of 6).
2. **`kit` skill refinements ([eventsalsa#275](https://github.com/eventsalsa/eventsalsa/issues/275)):** Remove stale `WrapInlineProjection` bare-`readModel` warning; document `encryption/postgres` `IsDestroyed`, `watermill/components/forwarder` import path, `BlockPublishUntilSubscriberAck` wrapper ack forwarding, portable `buf generate` `//go:generate` anchor, shared `<bc>.consumer_*` daemon warning, unconditional `policy` expansion on contracts, non-outbox `TxBuffer` handling, and `eventsalsa init` file perms.
3. **`store/eventmap-gen` ([eventsalsa#237](https://github.com/eventsalsa/eventsalsa/issues/237)):** Still emits zero `UpcastFrom` dispatch; `treasury-ledger` used manual `persistence.DecodeEvent` wrappers.
4. **Host / sandbox notes (non-kit):** Restarting the host refreshes `eventsalsa-choreo` MCP server `choreo_grammar` from the pre-`#252` binary; `bwrap` blocks `/var/run/docker.sock` (Lead ran real `testcontainers-go` suites outside `bwrap`) and denied writes to `/home/yoan/go/pkg/sumdb/sum.golang.org/latest` when fetching `encryption v0.4.0`.
