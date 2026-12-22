# AI Factory Benchmark — Iteration 8

Tracking issue: [eventsalsa/eventsalsa#156](https://github.com/eventsalsa/eventsalsa/issues/156)

## Baseline

- `eventsalsa v0.0.17` (`eventsalsa init -packs recommended -addons monorepo,openapi-ogen`; `watermill` promoted into baseline)
- `choreo v0.0.19` / `choreo/trace v0.0.10` (`WrapTxReactor`, `ForMessageMetadata`, normalized `choreo/diff` v1→v2, aggregate stickies)
- `encryption v0.5.0` (stateless `envelope.Seal`/`Open`, native tombstones, `DeleteKeys`, `IsDestroyed`)
- `consumer v0.9.1` (`TxReactor`), `cqrs v0.0.5` (`cqrs/messaging`), `snapshot v0.0.5`
- Isolated worktrees driving `deepseek-flash` builders + fresh independent `read_only` Oracles
- Wave 1 (Greenfield) + Wave 2 (Day-2 Evolution), strictly isolated from `iteration-05/`, `iteration-06/`, and `iteration-07/`

## Scorecard

| Project | PR | Stack / Capabilities Tested | `choreo verify` (W1 / W2) | `choreo diff -base ./specs -head <trace>` | Oracle (W1 → W2) | Codebase & Worker Metrics |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| [`clinic-queue/`](./clinic-queue/) | [#16](https://github.com/eventsalsa/benchmarks/pull/16) (`475916f`) | Event-Sourced 2 BCs, `openapi-ogen`, `@encrypt(erasable, by: patient_id)`, `SealedPayload` + `envelope.Seal`/`Open` + `messaging.BuildAAD` + `CHOREO105`, `DestroyKeys`/`DeleteKeys`/`IsDestroyed`, direct `InTx`/`LoadTx`/`AppendTx` | **PASS** (`92` / `111` nodes) | `+0 / -0 / ~0` (W1 & W2; W1→W2 `+19 / -0 / ~0`) | `FAIL → PASS` → **`PASS`** | 159 non-gen `.go` files (131 prod, 6,986L, max prod **`206L`**). `540` turns, `3,508s`, `90.9M` tokens |
| [`treasury-ledger/`](./treasury-ledger/) | [#17](https://github.com/eventsalsa/benchmarks/pull/17) (`c31129f`) | Event-Sourced 2 BCs (`snapshot every 5`), `openapi-ogen` + webhook raw-body HMAC, `consumer.TxReactor` multi-command `BYTEA` outbox + `cqrs/messaging` + `trace.WrapTxReactor`, dual `actor`+`policy`, `.v1 deprecated -> .v2` (`choreo check -spec` PASS) | **PASS** (`107` / `107` nodes) | `+0 / -0 / ~0` (W1 & W2; W1→W2 **`+6 / -6 / ~0`**, 101 unchanged) | `FAIL → PASS` → **`PASS`** | 144 non-gen `.go` files (116 prod, 4,896L, max prod **`173L`**). `561` turns, `3,189s`, `88.1M` tokens |
| [`library-loans/`](./library-loans/) | [#15](https://github.com/eventsalsa/benchmarks/pull/15) (`e29e866`) | Pure State-Based PG CQRS, `openapi-ogen`, single-table `BYTEA` `outbox_messages`/`outbox_offsets`, whole-payload encryption + `PoisonQueueWithFilter -> Retry -> Recoverer -> Decrypt -> Handler` + `msg.Copy()` + `handler.AddMiddleware`, `TxBuffer` zero-creep, `run1`-vs-`run2` | **PASS** (`57` / `112` nodes) | `+0 / -0 / ~0` (W1, W2 & `run1`-vs-`run2`) | **`PASS`** → **`PASS`** | 115 non-gen `.go` files (100 prod, 4,835L, max prod `269L`). `354` turns, `2,285s`, `57.4M` tokens |

All 3 passed `gofmt`, `go vet`, `go vet -tags=integration`, `go generate` idempotency, `go test -race`, `go-arch-lint check`, `buf lint`, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict`, live PostgreSQL integration suites via `testcontainers-go`, `choreo verify`, `choreo diff` (`+0 / -0 / ~0`), and fresh Oracles on both waves — with **0 CRITICAL** findings and **3/3 first-try Wave 2 Oracle `PASS`**.

## Improvements Verified vs. Iteration 7

- **`#283` (`openapi-ogen`) 3/3 clean:** Integrated cleanly with bearer auth, `401`/`403`/`404`/`409`/`410` error mapping, webhook raw-body HMAC verification, and `choreo/trace`.
- **`#206` (`SealedPayload` + `envelope.Seal`/`Open`) first-try clean:** `clinic-queue` implemented the exact 4-field `SealedPayload` (omitting `nonce`/`aad`), scoped rotatable KEK, recomputed `messaging.BuildAAD`, `algorithm` allowlist, `MetaEncryption: none`, and confirmed `CHOREO105` verbatim.
- **`#274` (`choreo/diff` v1→v2) confirmed fixed:** `treasury-ledger` W1-vs-W2 spec diff dropped from `+43 / -43` churn in Iteration 7 to `+6 / -6 / ~0` (`101` unchanged, 2 touched flows) with deduplicated `(2 flows)` bullets.
- **Iteration 7 guardrails (`#279`, `#280`, `#281`, `#282`) all clean:** Zero `switch event.EventType` / manual `json.Unmarshal` in projections, zero CQRS bypass, direct `InTx`/`LoadTx`/`AppendTx` + `IsDestroyed` (no generic hook wrappers), and max non-gen prod file sizes dropped in `clinic-queue` (`279L → 206L`) and `treasury-ledger` (`236L → 173L`).
- **`eventsalsa-watermill` baseline + `consumer.TxReactor` + `cqrs/messaging` + runnable `cmd/`:** Verified live across all 3 projects (`BYTEA` outbox, middleware ordering, `msg.Copy()`, `handler.AddMiddleware`, `ErrKeyDestroyed` skip, zero `TxBuffer` creep).

## Key Follow-Up Findings

1. **`store/migrate-gen` ([eventsalsa#301](https://github.com/eventsalsa/eventsalsa/issues/301)):** Generated snapshot migrations contain `;` inside SQL comments, breaking naive `;`-splitting migration runners.
2. **`choreo/trace` ([eventsalsa#302](https://github.com/eventsalsa/eventsalsa/issues/302)):** `ForMessageMetadata` after a `TxReactor` → SQL outbox hop reattaches follow-up commands to the originating event step instead of the policy step.
3. **`choreo/trace` ([eventsalsa#303](https://github.com/eventsalsa/eventsalsa/issues/303)):** State-Based outbox-to-broker trace bridging (`TxBuffer` across SQL outbox into Watermill router) currently requires ~250 lines of manual glue in `integration_test/`.
4. **`kit` skill polish (architectural phrasing):** Fail-closed envelope metadata parsing & retry classification (`eventsalsa-encryption` §7 / `eventsalsa-watermill`), `context.WithoutCancel` note for short-lived `Reactor`/`watermill-sql/v4` contexts with `PreserveContext: true`, `openapi-ogen` resource splitting & fail-closed operation-to-role checks + `SecurityError` unwrapping, real-handler-only trace wiring (`eventsalsa-choreo-trace`), and unconditional projection `on` clause note (`eventsalsa-choreo`).
5. **Existing open issue ([eventsalsa#237](https://github.com/eventsalsa/eventsalsa/issues/237)):** `store/eventmap-gen` still emits zero `UpcastFrom` dispatch in `store v0.7.0`.
