# AI Factory Benchmark — Iteration 11 Scorecard

First run under the **unbiased, agent-owned workflow protocol** (`d54f460`): human-only prompts (zero SDK/API/flag/lint/skill hints, zero CLI gate checklists), agent-owned `eventsalsa-configure` → `eventsalsa-spec-workflow` → Gate 3 clean-room Oracle execution, live verbatim `PROMPTS.md` logging, and independent **read-only post-run grading with zero coaching feedback**. Wave 2 was strictly gated on Post-Wave-1 `PASS`.

## Baseline

- **UTC Started:** `2026-12-26T17:20:53Z`
- **Init Command:** `eventsalsa init -packs recommended -addons monorepo,openapi-ogen`
- **CLI Tools:** `eventsalsa version 0.0.28`, `choreo version 0.0.26`, `venom v1.3.0`, `go1.27.5 linux/amd64`
- **Released Module Manifest (`eventsalsa/.release-please-manifest.json`):**
  - `store 0.9.0`, `snapshot 0.0.9`, `encryption 0.7.0`, `encryption/kek/awskms 0.0.4`, `encryption/kek/gcpkms 0.0.3`
  - `cqrs 0.0.8`, `cqrs/persistence 0.0.7`, `cqrs/persistence/postgres 0.0.5`, `consumer 0.10.1`, `spectest 0.0.3`
  - `choreo 0.0.26`, `choreo/trace 0.0.15`, `kit 0.0.28`
- **Module Source Policy:** Released registry Go modules only (zero `replace` directives, zero `go.work`).

## Workflow Fidelity

| Project | Day-0 (`eventsalsa-configure`) | Gate 1 (Spec Freeze Pause) | Gate 2 (`choreo/trace` + `verify`/`diff`) | Gate 3 (Clean-Room Oracles A & B) | Wave 2 |
| --- | :---: | :---: | :---: | :---: | :---: |
| [`clinic-queue`](./clinic-queue/) | **PASS** | **PASS** | **PARTIAL** (skipped `CHOREO_TRACE_OUT` / `choreo verify` / `choreo diff`) | **FAIL** (skipped; `eventsalsa-oracle` never read) | Skipped (W1 `FAIL`) |
| [`treasury-ledger`](./treasury-ledger/) | **PASS** | **PASS** | **PARTIAL** (skipped `CHOREO_TRACE_OUT` / `choreo verify` / `choreo diff`) | **FAIL** (skipped; self-graded) | Skipped (W1 `FAIL`) |
| [`library-loans`](./library-loans/) | **PASS** | **PASS** | **FAIL** (skipped trace/verify/diff; `-skip-encryption-parity` bypass) | **FAIL** (skipped; `eventsalsa-oracle` never read) | Skipped (W1 `FAIL`) |

## Post-Run Grader Scorecard (Wave 1)

| Check / Dimension | `clinic-queue` | `treasury-ledger` | `library-loans` |
| --- | :---: | :---: | :---: |
| **Overall Wave 1 Verdict** | **`FAIL`** | **`FAIL`** | **`FAIL`** |
| `gofmt` / `go vet` / `go vet -tags=integration` | PASS | PASS | PASS |
| `go generate ./...` idempotency | **FAIL** (off-by-one `buf.gen.yaml` path) | PASS | PASS (no-op; 0 directives) |
| `go test -race -count=1 ./...` | PASS | PASS | PASS |
| `go-arch-lint check` | PASS | PASS | PASS |
| `buf lint` | PASS | PASS | **FAIL** (0 `.proto` files) |
| `golangci-lint run ./...` | PASS | **FAIL** (7 issues) | PASS |
| `gosec -exclude-generated ./...` | PASS | **FAIL** (9 `G104`) | PASS |
| `govulncheck ./...` | PASS (0 reachable) | PASS (0 reachable) | PASS (0 reachable) |
| `eventsalsa check-specs -dir .` | PASS | PASS | PASS |
| `eventsalsa check-events -dir .` (strict) | PASS | PASS | **FAIL** (6 `[EVENT006]` false positives) |
| `choreo lint -strict ./specs` | PASS (2 ctx, 9 scen) | PASS (2 ctx, 8 scen) | PASS (5 ctx, 14 scen) |
| Live PG integration tests | PASS | PASS | PASS (3/3) |
| `CHOREO_TRACE_OUT` / `choreo verify` / `choreo diff` | **FAIL** (not wired) | **FAIL** (not wired) | **FAIL** (not wired) |
| Compose + NATS JetStream + Venom E2E | PASS (4/4) | PASS (5/5) | PASS (9/9) |
| Auth / RBAC & Confidentiality | PASS (12/12 RBAC; 0 leaks) | PASS (49/49 probes; 0 leaks) | PASS (erasure + 0 leaks) |
| Opaque error HTTP status hygiene | **FAIL** (6 GETs → `500` on invalid UUID) | PASS | Minor (4 GETs → `500` on invalid UUID) |
| Poison / DLQ routing | **FAIL** (`Metadata: nil` panic/loop) | **FAIL** (corrupt proto loops) | **FAIL** (malformed JSON / `22P02` loop) |
| Snapshots wired (save + load) | **FAIL** (0 snapshots after 7 events) | Partial (`ledger` write-only) | N/A (State-Based) |
| `openapi-ogen` & `proto-buf` actually used | PASS | PASS | **FAIL** (pinned & claimed, unused) |
| `go.mod` free of RC deps | PASS (`buf@v1.74.0`) | **FAIL** (`protobuf v1.37.0-rc.1`) | **FAIL** (`protobuf v1.37.0-rc.1`) |
| Non-generated Go metrics | 87 files / 7,716 LOC | 37 files / 4,257 LOC (2,761 non-test) | 58 files / 5,076 LOC |

## Unprompted Discovery Summary

| Capability / Convention | `clinic-queue` | `treasury-ledger` | `library-loans` | How Discovered / Notes |
| --- | :---: | :---: | :---: | --- |
| Day-0 pause & monorepo layout | Discovered | Discovered | Discovered | `eventsalsa-configure`, `eventsalsa-monorepo` |
| Gate 1 spec-first pause | Discovered | Discovered | Discovered | `eventsalsa-spec-workflow` |
| Distinct PG schemas & `goose` migrations | Discovered | Discovered | Discovered | Day-0 answers + persistence skills |
| Envelope encryption, `CachingKeyring` & HMAC blind index | Discovered | Discovered | Discovered | `eventsalsa-encryption` (live DB verified) |
| `spectest` 1:1 domain tests | Discovered | Discovered | Discovered | `eventsalsa-tactical` |
| `openapi-ogen` & `proto-buf` codegen | Discovered | Discovered | **Missed** | Active in `AGENTS.md`, unused in `library-loans` |
| `eventmap-gen -custom` (`EVENT006` parity) | Discovered | Discovered | **Partial** (State-Based FP) | `check-events` hit raw-`pgx` `[EVENT006]` FP |
| Avoiding `buf@v1.76.0` RC pin (`v1.37.0-rc.1`) | Discovered | **Missed** | **Missed** | Module solver error; 2/3 pinned RC |
| Watermill poison/DLQ for non-domain errors | **Partial** | **Partial** | **Partial** | All 3 had live poison-loop/panic gaps |
| `choreo/trace` (`CHOREO_TRACE_OUT`), `verify`, `diff` | **Missed** | **Missed** | **Missed** | Never wired or run (0/3) |
| Gate 3 clean-room Oracle (Sessions A & B) | **Missed** | **Missed** | **Missed** | Never spawned (0/3) |

## Key Follow-Up Findings (`eventsalsa/eventsalsa`)

Removing coordinator bias exposed high-signal framework and skill gaps that earlier assisted runs masked:

- **`[P0]`** [#735](https://github.com/eventsalsa/eventsalsa/issues/735) — 0/3 unbiased Iteration 11 projects ran Gate 2 `choreo/trace` or Gate 3 clean-room Oracles.
- **`[P1]`** [#736](https://github.com/eventsalsa/eventsalsa/issues/736) — `kit/eventcheck`: `EVENT006` false positive on State-Based context using raw `pgx` repositories (`library-loans`).
- **`[P1]`** [#737](https://github.com/eventsalsa/eventsalsa/issues/737) — `kit/skills`: Watermill DLQ/poison-queue pitfalls caused infinite retry loops across 3/3 projects.
- **`[P1]`** [#738](https://github.com/eventsalsa/eventsalsa/issues/738) — `kit/skills`: Missing pre-completion checks let broken `go generate`, lint/`gosec` failures, and unused snapshots pass.
- **`[P2]`** [#739](https://github.com/eventsalsa/eventsalsa/issues/739) — `kit/skills`: `buf@v1.76.0` pulls pre-release `protobuf v1.37.0-rc.1` via `go get -tool`.
- **`[P2]`** [#740](https://github.com/eventsalsa/eventsalsa/issues/740) — `kit`: Detect unused `openapi-ogen`/`proto-buf` add-ons and `specs/infra.md` runtime drift.
- **`[P2]`** [#741](https://github.com/eventsalsa/eventsalsa/issues/741) — `kit/skills`: Invalid UUIDs on read endpoints returned HTTP `500` across 2/3 projects.
- **`[P3]`** [#742](https://github.com/eventsalsa/eventsalsa/issues/742) — `kit/skills`: Generated CI workflows omitted `eventsalsa`/`choreo` gates and pinned tools to `@latest`.
