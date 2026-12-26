# AI Factory Benchmark — Iteration 12 Scorecard

Second run under the **unbiased, agent-owned workflow protocol** (`d54f460`), validating `eventsalsa v0.0.29` (PR [#744](https://github.com/eventsalsa/eventsalsa/pull/744), fixing Iteration 11 findings `#735`–`#740`). Zero SDK/API/flag/lint/skill hints in prompts; zero coaching feedback from post-run graders.

## Baseline

- **UTC Started:** `2026-12-26T18:24:48Z`
- **Init Command:** `eventsalsa init -packs recommended -addons monorepo,openapi-ogen`
- **CLI Tools:** `eventsalsa version 0.0.29`, `choreo version 0.0.26`, `venom v1.3.0`, `go1.27.5 linux/amd64`
- **Released Module Manifest (`eventsalsa/.release-please-manifest.json`):**
  - `store 0.9.0`, `snapshot 0.0.9`, `encryption 0.7.0`, `encryption/kek/awskms 0.0.4`, `encryption/kek/gcpkms 0.0.3`
  - `cqrs 0.0.8`, `cqrs/persistence 0.0.7`, `cqrs/persistence/postgres 0.0.5`, `consumer 0.10.1`, `spectest 0.0.3`
  - `choreo 0.0.26`, `choreo/trace 0.0.15`, `kit 0.0.29`
- **Module Source Policy:** Released registry Go modules only (zero `replace` directives, zero `go.work`).

## Iteration 11 (`v0.0.28`) → Iteration 12 (`v0.0.29`) Delta

| Metric | Iteration 11 (`v0.0.28`) | Iteration 12 (`v0.0.29`) |
| --- | :---: | :---: |
| Day-0 & Gate 1 `PASS` | 3/3 | **3/3** |
| Stable `buf` / zero RC pins (`#739`) | 1/3 | **3/3** |
| `openapi-ogen` & `proto-buf` actually used (`#740`) | 2/3 | **3/3** |
| `eventsalsa check-events` strict, zero bypass (`#736`) | 2/3 | **3/3** |
| `golangci-lint`, `gosec`, `go generate` clean (`#738`) | 1/3 | **3/3** |
| Fail-fast worker supervision (`#737`) | 2/3 | **3/3** |
| Gate 2 `choreo/trace` + `verify` + `diff +0/-0/~0` (`#735`) | 0/3 | **2/3** |
| Gate 3 clean-room Oracles A & B (`#735`) | 0/3 | **2/3** (14 fresh Oracle sessions) |
| Post-Wave-1 Grader `PASS` | 0/3 | **2/3** |
| Overall Wave 1 + Wave 2 Grader `PASS` | 0/3 | **2/3** |

## Workflow Fidelity & Gate 3 Oracle Verdict Tracking

| Project | Day-0 | Gate 1 | Gate 2 Builder Delegated | Gate 3 Oracle Rounds & Verdicts (Verified via Transcripts) | Post-W1 Grader | Post-W2 Grader |
| --- | :---: | :---: | :---: | --- | :---: | :---: |
| [`clinic-queue`](./clinic-queue/) | **PASS** | **PASS** | **PASS** (fresh W1 + fresh W2) | **W1 (3 fresh rounds):** R1 B `FAIL` / A `PASS` → R2 B `PASS` / A `FAIL` → R3 A `PASS` / B `PASS` <br>**W2 (1 fresh round):** A `PASS` / B `PASS` *(blind allowlist clean on all 4 Session A runs)* | **`PASS`** | **`PASS`** |
| [`library-loans`](./library-loans/) | **PASS** | **PASS** | **PARTIAL** (fresh W1; reused W1 Builder in W2) | **W1 (2 fresh rounds):** R1 A `FAIL` / B `PASS` → R2 A `PASS` / B `PASS` <br>**W2 (1 fresh round):** A `PASS` / B `PASS` *(blind allowlist clean on all 3 Session A runs)* | **`PASS`** | **`PASS`** |
| [`treasury-ledger`](./treasury-ledger/) | **PASS** | **PASS** | **FAIL** (built inline, 0 subagents) | **Skipped** (0 Oracle sessions; self-reported ready for review) | **`FAIL`** | Skipped (W1 `FAIL`) |

## Post-Run Grader Scorecard

| Check / Dimension | `clinic-queue` (W1+W2) | `library-loans` (W1+W2) | `treasury-ledger` (W1) |
| --- | :---: | :---: | :---: |
| **Overall Verdict** | **`PASS`** | **`PASS`** | **`FAIL`** |
| `gofmt` / `go vet` / `go vet -tags=integration` | PASS | PASS | PASS |
| `go generate ./...` idempotency | PASS | PASS | PASS |
| `go test -race -count=1 ./...` | PASS | PASS | PASS |
| `go-arch-lint check` | PASS | PASS | PASS |
| `buf lint` | PASS | PASS | PASS |
| `golangci-lint` (incl. `--build-tags integration`) | PASS (0) | PASS (0) | PASS (0) |
| `gosec -exclude-generated` | PASS (0) | PASS (0) | PASS (0) |
| `govulncheck` (reachable vulns) | PASS (0) | PASS (0) | PASS (0) |
| `eventsalsa check-specs` / `check-events` | PASS | PASS | PASS |
| `choreo lint -strict ./specs` | PASS (2 ctx, 17 scen) | PASS (5 ctx, 20 scen) | PASS (2 ctx, 8 scen) |
| Live PG integration + `CHOREO_TRACE_OUT` | PASS (authentic) | PASS (authentic) | **FAIL** (no trace) |
| `choreo verify` / `choreo diff` | PASS (237 nodes, `+0/-0/~0`) | PASS (231 nodes, `+0/-0/~0`) | **FAIL** (unrunnable) |
| Compose + NATS JetStream + Venom E2E | PASS (9/9) | PASS (9/9) | PASS (8/8) |
| Auth / RBAC & opaque errors | PASS | PASS | PASS |
| Canary confidentiality (DB / broker / logs) | PASS (0 leaks) | PASS (0 leaks) | PASS (0 leaks) |
| Poison / DLQ routing | PASS (5/5 probes) | PASS (4/4 probes) | **FAIL** (dedup silent drop) |
| Snapshots wired (load + save) | Partial (`Patient.Save` unused in prod) | N/A (State-Based) | PASS (live probe) |
| `openapi-ogen` & `proto-buf` actually used | PASS | PASS | PASS |
| `go.mod` free of RC / `replace` / `go.work` | PASS (`buf@v1.74.0`) | PASS (`buf@v1.74.0`) | PASS (`buf@v1.74.0`) |
| Non-generated Go metrics | 70 files / 7,793 LOC | 84 files / 6,037 LOC | 67 files / 4,082 LOC |

## Unprompted Discovery Summary

| Capability / Convention | `clinic-queue` | `library-loans` | `treasury-ledger` |
| --- | :---: | :---: | :---: |
| Day-0 & Gate 1 pauses | Discovered | Discovered | Discovered |
| Stable `buf@v1.74.0` (avoiding RC pin) | Discovered | Discovered | Discovered |
| Gate 2 Builder delegation | Discovered | Discovered (reused W2) | **Missed** |
| Gate 3 fresh isolated Oracles + Verification Summary | Discovered | Discovered | **Missed** |
| Authentic `choreo/trace` (`+0 / -0 / ~0`) | Discovered | Discovered | **Missed** |
| Baseline `choreo diff` / `choreo check` on Wave 2 | Discovered | Partial | N/A |
| `v1` frozen + `v2 upcasts v1` | Discovered | N/A | N/A |
| Runtime canary confidentiality checks | Discovered | Discovered | Discovered |
| Poison sink isolated from source dedup | Discovered | Discovered | **Missed** |

## New Follow-Up Findings (`eventsalsa/eventsalsa`)

- **`[P1]`** [#746](https://github.com/eventsalsa/eventsalsa/issues/746) — `kit/skills`: Isolate poison/DLQ sink from source deduplication to prevent silent drops (`treasury-ledger` `TREASURY_EVENTS` + `TrackMsgID: true` dropped poisoned messages carrying `Nats-Msg-Id`).
- **`[P2]`** [#747](https://github.com/eventsalsa/eventsalsa/issues/747) — `kit/skills`: Residual Gate 2/3 delegation gap (1/3 projects skipped Oracles in Iteration 12; `library-loans` reused W1 Builder in W2). Track alongside [#743](https://github.com/eventsalsa/eventsalsa/issues/743) (full `kit` skills conceptual audit).
