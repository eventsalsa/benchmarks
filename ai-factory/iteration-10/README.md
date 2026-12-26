# AI Factory Benchmark — Iteration 10

Protocol: [`.agents/skills/ai-factory-benchmark/SKILL.md`](../../.agents/skills/ai-factory-benchmark/SKILL.md) (updated in [benchmarks#25](https://github.com/eventsalsa/benchmarks/pull/25))

## Baseline

- `eventsalsa v0.0.25` (`eventsalsa init -packs recommended -addons monorepo,openapi-ogen`)
- `choreo v0.0.26` / `choreo/trace v0.0.14`
- `venom v1.3.0` (Go `1.27.5 linux/amd64`)
- Released module baseline: `store v0.9.0`, `snapshot v0.0.9`, `encryption v0.7.0`, `consumer v0.10.1`, `cqrs v0.0.7`, `cqrs/persistence v0.0.5`, `cqrs/persistence/postgres v0.0.5`, `spectest v0.0.3` (note: `library-loans` resolved transitive `consumer v0.10.0`, `cqrs/persistence/postgres v0.0.4`, and `snapshot v0.0.8` via MVS).
- **First iteration requiring all four protocol enhancements:**
  1. Live containerized **real-broker Venom E2E API suite** (`NATS JetStream` + PostgreSQL) per project.
  2. **Two-session clean-room Oracle** per round: **Oracle A** (Blind Acceptance Prober) and **Oracle B** (Symbolic Gates & Semantic Fidelity Auditor).
  3. **Live-appended verbatim `PROMPTS.md`** created immediately after `eventsalsa init` and updated at every handoff (never backfilled).
  4. **Zero CLI gate checklists** or tool names in Product-Owner spec confirmations — relying strictly on each project's initialized `AGENTS.md` and `.agents/` skills.
- Strict isolation from `iteration-05/`..`iteration-09/`.

## Scorecard

| Project | PR | Stack / Shape | `choreo verify` (W1 / W2) | `choreo diff` | Venom E2E (W1 / W2) + Broker | Oracle (W1 → W2) | Codebase Metrics |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| [`clinic-queue/`](./clinic-queue/) | [#26](https://github.com/eventsalsa/benchmarks/pull/26) (`0b314cc`) | Event-Sourced 2 BCs, `openapi-ogen`, `@encrypt(erasable)` + `@encrypt(rotatable)` + `SealedPayload`, `eventmap-gen -upcast` (W2) | `134` / `157` nodes *(synthetic — **FAIL** on Oracle B authenticity)* | W1→W2 specs `+23 / -0 / ~3` (0 removed contracts) | `7/7` / `8/8` **PASS** (NATS JetStream) | Halted W1 R4 (`A PASS / B FAIL`) → Halted W2 R3 (`A PASS / B FAIL`) | `81` non-gen `.go` (`73` prod, `5,888L`, max prod `670L` `services/backend/internal/bootstrap/app.go`; `8` test) |
| [`treasury-ledger/`](./treasury-ledger/) | [#27](https://github.com/eventsalsa/benchmarks/pull/27) (`52122fc`) | Event-Sourced 2 BCs (`snapshot every 3/5`), `openapi-ogen` + HMAC webhook, `consumer.TxReactor` 3-msg atomic outbox, `.v1 → .v2` + `eventmap-gen -upcast` + `compliance` `when` (W2) | **PASS** (`140` / `213` nodes) | `+0 / -0 / ~0` (W1 & W2; W1→W2 spec & trace `+73 / -0 / ~3`, 0 removed contracts) | `9/9` / `11/11` **PASS** (NATS JetStream) | `R1–R3 FAIL → R4 PASS` → `R1–R2 FAIL → R3 PASS` (**Full PASS**) | `90` non-gen `.go` (`82` prod, `5,365L`, max prod `314L` `services/backend/internal/component/transfers/infra/cqrs/command_handlers.go`; `8` test) |
| [`library-loans/`](./library-loans/) | [#28](https://github.com/eventsalsa/benchmarks/pull/28) (`3388ccd`) | State-Based PG CQRS, `openapi-ogen`, `BYTEA` SQL outbox, multi-policy `LoanReturned`, W2 suspension hold & monotonic `assessed_seq` baseline | **FAIL** (`87` / `102` mismatches; command-only `21` nodes, `0` edges) | W1→W2 specs `+32 / -0 / ~0`, `run1`-vs-`run2` `+0 / -0 / ~0`, specs-vs-trace **FAIL** | `4/4` / `5/5 ×2` **PASS** (NATS JetStream) | Halted W1 R4 (`A PASS / B FAIL`) → Halted W2 R3 (`A PASS / B FAIL`) | `70` non-gen `.go` (`61` prod, `4,391L`, max prod `368L` `internal/lending/infra/persistence/patron_repo.go`; `9` test) |

**Headline:** All **3/3 projects achieved Oracle A `PASS` + live real-broker Venom E2E `PASS` on both Wave 1 and Wave 2**, and passed all static, lint, architecture, security, codegen-idempotency, and unit/integration test gates. **1/3 (`treasury-ledger`) achieved full W1 + W2 Oracle A & Oracle B `PASS`** (`213` real `choreo verify` nodes, `+0 / -0 / ~0` diff vs specs). `clinic-queue` and `library-loans` halted at the W1 R4 and W2 R3 caps on Oracle B `choreo/trace` authenticity/completeness findings.

**Why Wave 2 ran after W1 R4 Oracle B halts:** Both `clinic-queue` and `library-loans` passed Oracle A (live stack + real broker + Venom E2E) at W1 R4. Advancing to Wave 2 gathered real Day-2 evolution signal (upcasting, schema evolution, suspension monotonicity, RBAC) while preserving honest W1 halt verdicts in the scorecard above.

## Unprompted Discovery Table

*Every capability below was omitted from all Wave 1 and Wave 2 prompts and PO confirmations.*

| Capability | Status | Project(s) & How Discovered |
| :--- | :--- | :--- |
| `eventsalsa.dev/choreo/trace` on W1 R1 (no PO checklist) | **Missed (0/3 on W1 R1)** | Omitted from `AGENTS.md` §4. After Oracle B feedback: `treasury-ledger` built authentic tracing (`140 → 213` nodes), `clinic-queue` hand-synthesized spans, `library-loans` stayed command-only. |
| `eventmap-gen -upcast` + decrypt-before-upcast | **Discovered (2/2 ES projects)** | `clinic-queue` (`PatientCalled v1 → v2`) and `treasury-ledger` (`TransferSettled v1 → v2`); both verified against real PostgreSQL `v1` rows. |
| `SealedPayload` + `envelope.Seal`/`Open` + `CHOREO105` | **Discovered (1/1)** | `clinic-queue` wired stateless transit encryption cleanly with bad-alg, tampered-CT, and AAD-mismatch poison checks. |
| `consumer.TxReactor` atomic multi-message fan-out | **Discovered (1/1)** | `treasury-ledger` committed 3 atomic outbox rows (`v1`, `v2`, notification command) inside one PostgreSQL tx. |
| `choreo` `when "..."` policy guards + explicit `actor`/`external` `dispatches` | **Discovered (3/3)** | All 3 passed `choreo lint -strict` cleanly. |
| `openapi-ogen` + fail-closed RBAC | **Discovered (3/3)** | All 3 wired fail-closed bearer RBAC; all 3 initially missed custom `WithErrorHandler` `400` decode mapping until Oracle A caught `500` responses. |
| Real-broker NATS JetStream + Venom E2E + DLQ/poison routing | **Discovered (3/3)** | All 3 achieved 100% Oracle A `PASS` on W1 & W2 after W1 Oracle A surfaced real-broker poison/DLQ defects in 3/3. |
| `encryption.Store.DestroyKeys` tombstones & `IsDestroyed` | **Discovered (3/3)** | All 3 passed concurrent erasure probes with zero zombie DEKs. |
| `snapshot` `LoadSnapshot` production read path | **Partial (1/2 ES projects)** | `treasury-ledger` wired snapshots cleanly; `clinic-queue` saved snapshots on every 5th event with zero production `LoadSnapshot` calls. |

## Key Follow-Up Findings (Filed in `eventsalsa/eventsalsa`)

### P0 (High)
- **[#715](https://github.com/eventsalsa/eventsalsa/issues/715)** — `kit/assets/AGENTS.md` §4 omits `choreo lint -strict`, `CHOREO_TRACE_OUT`, `choreo verify`, `choreo diff`, and an anti-fabrication warning (directly drove 0/3 W1 R1 tracing and 2/3 synthetic-span attempts).

### P1 (High)
- **[#716](https://github.com/eventsalsa/eventsalsa/issues/716)** — `cqrs@v0.0.7` runs `WithErrorClassifier` *inside* `command.RetryMiddleware`, silently disabling retries when conflicts are classified as `command.Reject(...)` (`clinic-queue`).
- **[#717](https://github.com/eventsalsa/eventsalsa/issues/717)** — `choreo/trace` lacks first-class State-Based helpers for adapters, SQL outbox publishers, and Watermill routers (`library-loans` stayed at `21` command nodes / `102` mismatches across 7 rounds).
- **[#718](https://github.com/eventsalsa/eventsalsa/issues/718)** — `eventsalsa-openapi-ogen` needs explicit `400` decode `ErrorHandler`, NUL-byte/ID normalization guards, and `go tool ogen` pin (3/3 hit `500` on decode errors; `library-loans` hit `22021` on `%00`/`\u0000` and missing `go.sum` pin).
- **[#719](https://github.com/eventsalsa/eventsalsa/issues/719)** — `eventsalsa-watermill` needs real-broker NATS JetStream DLQ/poison guardrails (3/3 hit W1 defects: `SQLSTATE 22P02` 1.2M error log storm on `jsonb` poison table, `MaxDeliver: -1` HOL blocking, and zero-defaulted malformed JSON restocking an active copy).

### P2 (Medium)
- **[#720](https://github.com/eventsalsa/eventsalsa/issues/720)** — `<ctx>/public/` diverged into 3 inconsistent layouts mixing vanilla Go structs (commands/queries) with Protobuf `.pb.go` (events), plus inconsistent `public/errors.go` and `topics.go` placement.
- **[#721](https://github.com/eventsalsa/eventsalsa/issues/721)** — `eventsalsa-encryption` should clarify `ErrKeyExists`/`ErrKeyConflict` retry mapping and `CreateKey` vs `DestroyKeys` race serialization (`0.556ms` race in `clinic-queue`, `500`s on parallel creation/rotation).
- **[#722](https://github.com/eventsalsa/eventsalsa/issues/722)** — `snapshot@v0.0.9` rejects `maxSchemaVersion = 0` and `eventsalsa-oracle` should flag write-only snapshots (`LoadSnapshot` unused in `clinic-queue`).
- **[#723](https://github.com/eventsalsa/eventsalsa/issues/723)** — Default `eventsalsa check-events -dir .` fails with 4× `EVENT006` on pure State-Based contexts without `eventmap-gen` (`library-loans`).

### P3 (Low)
- **[#724](https://github.com/eventsalsa/eventsalsa/issues/724)** — `eventsalsa-proto-buf` should forbid redundant `V1`/`V2` suffixes on Protobuf message names (e.g., `transfers.v2.TransferSettledV2`).

### Open Design Observation (Not Yet Filed)
- **Advisory lock usage (`pg_advisory_xact_lock` / `pg_advisory_lock`):** All 3 builders added app-level `pg_advisory_xact_lock` calls to serialize concurrent creation/erasure races (`clinic-queue` and `library-loans` used 32-bit `hashtext(...)`, `treasury-ledger` used 64-bit `hashtextextended(...)`), while `encryption/postgres/store.go:467` already acquires `pg_advisory_xact_lock(hashtextextended($1, 0))` internally. In addition, both `treasury-ledger` and `library-loans` used session-level `pg_advisory_lock($1)` in migration runners on pooled connections (PgBouncer-unsafe, unlike transaction-scoped `_xact_lock`). Left open for design discussion before deciding `eventsalsa` guidance.
