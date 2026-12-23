# AI Factory Benchmark — Iteration 9 (First Unbiased Run)

Tracking issue: [eventsalsa/eventsalsa#156](https://github.com/eventsalsa/eventsalsa/issues/156)  
Protocol: [`.agents/skills/ai-factory-benchmark/SKILL.md`](../../.agents/skills/ai-factory-benchmark/SKILL.md)

## Baseline

- `eventsalsa v0.0.20` (`eventsalsa init -packs recommended -addons monorepo,openapi-ogen`)
- `choreo v0.0.23` / `choreo/trace v0.0.11` (policy `when "..."` guards, `trace.WithPolicy`, unified viewer layout)
- `store v0.8.0` (native `eventmap-gen -upcast`; note `library-loans` resolved `store v0.7.0` via MVS)
- `snapshot v0.0.6`, `encryption v0.5.0`, `consumer v0.9.1`, `cqrs v0.0.5`
- **First iteration run strictly under the unbiased protocol:** product-only prompts (zero SDK/CLI/flag/lint-code hints), verbatim `PROMPTS.md` archived in every project, product-owner-only spec negotiation, zero backseat coaching, fresh read-only Oracles using only each repo's own `AGENTS.md` / `.agents/` skills, and strict isolation from `iteration-05/`..`iteration-08/`.
- Builders & Oracles: `deepseek-flash` (`reasoning_effort: high`) via `grok-bridge`.

## Scorecard

| Project | PR | Stack / Shape | `choreo verify` (W1 / W2) | `choreo diff -base ./specs -head <trace>` | Oracle (W1 → W2) | Codebase & Worker Metrics |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| [`clinic-queue/`](./clinic-queue/) | [#20](https://github.com/eventsalsa/benchmarks/pull/20) (`4f89883`) | Event-Sourced 2 BCs, `openapi-ogen`, `@encrypt(erasable)`, `SealedPayload`, `eventmap-gen -upcast` (W2) | **PASS** (`83` / `92` nodes) | `+0 / -0 / ~0` (W1 & W2) | `R1–R4 FAIL → R5 PASS` → **`R1 PASS`** | 187 non-gen `.go` (152 prod, 6,763L, max prod `235L`). `750` turns, `5,107s`, `123.8M` tok |
| [`treasury-ledger/`](./treasury-ledger/) | [#22](https://github.com/eventsalsa/benchmarks/pull/22) (`0337707`) | Event-Sourced 2 BCs (`snapshot every 5`), `openapi-ogen` + HMAC webhook, `consumer.TxReactor` outbox, `.v1 → .v2` + `compliance` `when` (W2) | **PASS** (`67` / `102` nodes) | `+0 / -0 / ~0` (W1 & W2; W1→W2 `+36 / -1 / ~0`) | `R1–R4 FAIL → R5 PASS` → **`R1 PASS`** | 154 non-gen `.go` (120 prod, 6,003L, max prod `225L`). `896` turns, `6,573s`, `157.2M` tok |
| [`library-loans/`](./library-loans/) | [#21](https://github.com/eventsalsa/benchmarks/pull/21) (`3a7f37e`) | State-Based PG CQRS, `openapi-ogen`, `BYTEA` outbox, multi-policy `LoanReturned` (`when` + fan-out), `run1`-vs-`run2` | **PASS** (`68` / `100` nodes) | `+0 / -0 / ~0` (W1, W2 & `run1`-vs-`run2`) | `R1–R3 FAIL → R4 PASS` → `R1 FAIL → R2 PASS` | 150 non-gen `.go` (130 prod, 5,257L, max prod `305L`). `840` turns, `6,067s`, `131.8M` tok |

All 3 archived verbatim `PROMPTS.md` and passed `gofmt`, `go vet`, `go vet -tags=integration`, `go generate` idempotency, `go test -race`, `go-arch-lint check`, `buf lint`, `eventsalsa check-specs`, `eventsalsa check-events`, `choreo lint -strict`, live PostgreSQL integration tests, `choreo verify`, `choreo diff` (`+0 / -0 / ~0`), and fresh Oracles on both waves (**3/3 W2 `PASS`, 2/3 W2 first-try `PASS`**).

## Unprompted Discovery Table

*Every capability below was omitted from all Wave 1 and Wave 2 prompts.*

| Capability | Status | Project(s) & How Discovered |
| :--- | :--- | :--- |
| `store v0.8.0` `eventmap-gen -upcast` | **Discovered** | `clinic-queue` (W2 `R1 PASS` — full + redacted codecs, tested against legacy v1 DB rows) |
| `choreo/trace v0.0.11` `ForMessageMetadata(..., trace.WithPolicy)` | **Discovered** | `treasury-ledger` (`+0 / -0 / ~0` across W1 `67` & W2 `102` nodes) |
| `choreo v0.0.23` policy `when "..."` guards + unguarded fan-out | **Discovered (2/2)** | `library-loans` (W1: unguarded `ReturnAuditPolicy` + `when` intact/damaged/overdue) & `treasury-ledger` (W2: `compliance` `when` threshold) |
| `SealedPayload` + `envelope.Seal`/`Open` + `CHOREO105` | **Discovered** | `clinic-queue` (transit KEK rotation added after Oracle W1 R1/R2) |
| `consumer.TxReactor` atomic multi-message fan-out | **Discovered** | `treasury-ledger` (`SettlementFanoutReactor`, W1 Phase A) |
| `snapshot v0.0.6` SQL comment semicolon fix | **Used** | `treasury-ledger` (0 migration errors; `clinic-queue` disabled snapshots) |
| `openapi-ogen` (per-context + fail-closed auth) | **Discovered (3/3)** | All 3 projects |
| `context.WithoutCancel` on short-lived contexts | **Partial (1/3)** | `clinic-queue` (`poison_store.go`); missed in `treasury-ledger` `Retry.ShouldRetry` |
| Anti-stacking & canonical `infra/` subpackages on W1 | **Missed initially** | All 3 required W1 Oracle rounds for stacking / placement (`projections.go` in `persistence/`, Watermill handlers in `reactors/`). Addressed separately in [eventsalsa#326](https://github.com/eventsalsa/eventsalsa/pull/326) (`eventsalsa-refactoring`). |

## Key Follow-Up Findings

1. **`store` `eventmap-gen` (`v0.7.0`, `library-loans`):** Emitted bare `"uuid"` import + `uuid.Nil()` under Go 1.27.5, forcing a custom `eventmapgenfix` post-processor. Verify against `store v0.8.0` and file/fix.
2. **`eventsalsa check-events` (`v0.0.20`, `library-loans`):** False negative (`EVENT006`) — passed despite 4 `@encrypt(erasable)` fields lacking `eventmap-gen -custom` codecs.
3. **`choreo check` (`clinic-queue`):** Rejects `-base` flag (inconsistent with `choreo diff -base`).
4. **`eventsalsa-watermill` (Critical caught by Oracle W1 R3 in `treasury-ledger`):** Global router `PoisonQueueWithFilter` / `Retry` middleware wraps the SQL outbox forwarder handler and can silently drop committed outbox rows with stripped payloads. Also note exempting `context.Canceled`/`context.DeadlineExceeded` in `Retry.ShouldRetry`.
5. **`eventsalsa-event-sourcing` (`treasury-ledger`):** Document `SELECT ... FOR UPDATE` ordering for aggregate-balance inline projections under READ COMMITTED concurrency, and explicit `consumer.WithFailurePolicy(consumer.FailurePolicyRetry)` on `AddTxReactor`.
6. **`eventsalsa-state-based` / `eventsalsa-encryption` (`library-loans`):** Clarify whether state-based + `@encrypt` contexts should skip `eventmap-gen` (avoiding unused `store` imports) or emit standalone codecs, and highlight async policy vs. immediate follow-up command ordering races.
7. **Workflow & sandbox ergonomics:** Monolithic ~190–233 turn W1 builds caused 4–5 Oracle rounds (whereas W2 passed in 1–2 rounds); consider checkpointing `eventsalsa-spec-workflow` Phase B into 2–3 incremental passes. Document `grok-bridge` sandbox lacking `/var/run/docker.sock` (host runs `testcontainers-go`).
