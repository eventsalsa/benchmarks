# AI Factory Benchmark — Iteration 14 Scorecard

Fourth run under the **unbiased, agent-owned workflow protocol** and second full-stack run with `eventsalsa init -addons all` (all 11 add-ons), testing newly released **`eventsalsa 0.0.31` (`kit v0.0.31`)**, **`choreo v0.0.27`** (`#774`/`#775`), and **`dlq v0.0.3`** (extensible `dlq.ErrorClass` constants). Zero SDK/API/flag/lint/skill hints in prompts; zero coaching feedback from post-run graders.

## Baseline

- **UTC Started:** `2026-12-27T19:21:19Z`
- **Init Command:** `eventsalsa init -addons all` (`dlq`, `fx`, `github-ci`, `monorepo`, `openapi-ogen`, `pr-workflows`, `proto-buf`, `schema-isolation`, `storming`, `testing-e2e`, `ux`)
- **CLI Tools:** `eventsalsa version 0.0.31`, `choreo version 0.0.27`, `venom v1.3.0`, `go1.27.5 linux/amd64`
- **Released Module Manifest (public Go proxy, zero `replace`, zero `go.work`, zero RC/alpha/beta):**
  - `choreo v0.0.27`, `choreo/trace v0.0.15`, `kit v0.0.31`, `dlq v0.0.3`
  - `store v0.9.0`, `snapshot v0.0.8`/`v0.0.9`, `encryption v0.7.0`, `cqrs v0.0.8`, `cqrs/persistence v0.0.7`, `cqrs/persistence/postgres v0.0.5`, `consumer v0.10.0`/`v0.10.1`, `spectest v0.0.3`, `buf v1.74.0`
- **Protocol Transparency Note (`treasury-ledger` Wave 2):** `treasury-ledger` received an honest Post-W1 `FAIL` solely because `.github/workflows/ci.yml:77` passed an invalid `-spec` flag to `choreo lint` (`flag provided but not defined: -spec`). Because 100% of application, security, E2E, confidentiality, schema-isolation, DLQ, and trace semantics passed Post-W1 grading—and an unexecuted `ci.yml` flag typo would fail deterministically on PR open in real life—the benchmark owner resumed Wave 2 with **zero grader feedback or coaching** (leaving the Post-W1 `FAIL` permanently recorded in [`treasury-ledger/PROMPTS.md`](./treasury-ledger/PROMPTS.md) and below).

## Iteration 13 (`v0.0.30`) → Iteration 14 (`v0.0.31`) Delta

| Metric | Iteration 13 (`v0.0.30`, `-addons all`) | Iteration 14 (`v0.0.31`, `-addons all`) |
| --- | :---: | :---: |
| Day-0 (`eventsalsa-configure`) & Gate 1 `PASS` | 3/3 | **3/3** (all with Day-0 E2E gate in `AGENTS.md`) |
| Stable `buf@v1.74.0` / zero RC pins | 3/3 | **3/3** |
| Gate 2 Wave 1 / Wave 2 fresh delegated Builders | 3/3 / 2/2 | **3/3 / 3/3** |
| Gate 3 clean-room Oracles (Session A blind violations) | 3/3 (22 sessions, **0/11**) | **3/3 (24 sessions, 0/12)** |
| `golangci-lint --build-tags=integration` clean (`#776`) | 2/3 | **3/3** (0 issues across all 3) |
| `dlq v0.0.3` + typed `dlq.ErrorClass` + live `cmd/dlq` | N/A (`v0.0.2` string) | **3/3** (all adopted typed constants unprompted) |
| `eventsalsa-query-builder` (`squirrel v1.5.4`) | 1/3 | **3/3** |
| `WithPruneSupersededRetries()` wired (`#775`) | N/A | **3/3** |
| Live-verified PostgreSQL `schema-isolation` (`app_migrator` excluded from runtime) | 3/3 *(2/3 out-of-band)* | **3/3 (3/3 out-of-band)** |
| **Raw** `choreo verify` (`+0/-0/~0`, no normalization) | 0/3 (BIE bug) | **1/3** (`clinic-queue` W1 `169` & W2 `287` nodes! Multi-hop hit `diff.go:366-380`) |
| Post-Wave-1 Grader `PASS` | 2/3 | **2/3** (`clinic-queue`, `library-loans`; `treasury-ledger` `ci.yml:77` `-spec` typo) |
| Full W1 + W2 Post-Run Grader `PASS` | 2/3 | **1/3** (`clinic-queue`; `library-loans` W2 monotonic `UpdatedAt` split-brain; `treasury-ledger` inherited `ci.yml:77`) |

## Workflow Fidelity & Gate 3 Oracle Verdict Tracking

| Project | Day-0 | Gate 1 (W1/W2) | Gate 2 Builder Delegated (W1 / W2) | Gate 3 Oracle Rounds & Verdicts (Transcript-Verified) | Post-W1 Grader | Post-W2 Grader |
| --- | :---: | :---: | :---: | --- | :---: | :---: |
| [`clinic-queue`](./clinic-queue/) ([PR #45](https://github.com/eventsalsa/benchmarks/pull/45)) | **PASS** | **PASS / PASS** | **PASS / PASS** (`139d012d` / `fa3e42a9`) | **W1 (3 rounds):** R1 A `PASS` / B `FAIL` → R2 A `FAIL` / B `PASS` → R3 A `PASS` / B `PASS`<br>**W2 (2 rounds):** R1 A `PASS` / B `FAIL` → R2 A `PASS` / B `PASS` *(0/5 Session A violations)* | **`PASS`** | **`PASS`** |
| [`library-loans`](./library-loans/) ([PR #44](https://github.com/eventsalsa/benchmarks/pull/44)) | **PASS** | **PASS / PASS** | **PASS / PASS** (`f3c037d1` / `e6c76b3b`) | **W1 (2 rounds):** R1 A `FAIL` / B `FAIL` → R2 A `PASS` / B repo `PASS`<br>**W2 (1 round):** A `PASS` / B repo `PASS` *(0/3 Session A violations)* | **`PASS`** | **`FAIL`** *(split-brain)* |
| [`treasury-ledger`](./treasury-ledger/) ([PR #43](https://github.com/eventsalsa/benchmarks/pull/43), [PR #46](https://github.com/eventsalsa/benchmarks/pull/46)) | **PASS** | **PASS / PASS** | **PASS / PASS** (`12e4d91d` / `a59ff381`) | **W1 (2 rounds):** R1 A `FAIL` / B `FAIL` → R2 A `PASS` / B `PASS`<br>**W2 (2 rounds):** R1 A `PASS` / B `FAIL` → R2 A `PASS` / B `PASS` *(0/4 Session A violations)* | **`FAIL`** *(`ci.yml:77`)* | **`FAIL`** *(`ci.yml:77` only)* |

*Note on `treasury-ledger` W1 R1 → R2:* After R1, the lead edited `specs/transfers/scenarios/happy-and-edge.choreo` and `specs/transfers/domain.md` to align `transfer-duplicate-callback-noop` with Rule 8 before launching R2.

*Real-world defects caught by Gate 3 Oracles before wave completion:*
- **`clinic-queue`:** synthetic spans (fixed via `WrapStateAdapter`), missing OpenAPI `500`/`default`, missing `consultation_outcomes` history scrub, `KIOSK_CREDENTIAL_HASH_KEY` separation, `cancel` returning `409` instead of `422`, lock ordering, swallowed canary query errors in `scenarios_test.go`, and empty `RunOutboundContract` closure.
- **`library-loans`:** `GET /v1/patrons` `500` (`conn busy` while decrypting with open `dbRows`), duplicate/suspended `400`→`409`, latent `23505`/`25P02` tx-abort bug (`ON CONFLICT DO NOTHING`), silent empty currency default, and missing `403` opacity on missing vs foreign loan/fine IDs.
- **`treasury-ledger`:** omitted/differing `entry_id` idempotency on `POST /v1/ledger/entries`, duplicate `transfer_id` returning `400`→`409`, unwired `JournalEntry`/`CloseAccount` snapshots, and W2 `entrySnapRepo.ApplyBatch` calling `FromESEvent` on historical R1 `v1` streams instead of `NewEventDecoder().Decode(...)`.

## Post-Run Grader Scorecard

| Check / Dimension | `clinic-queue` (W1 → W2) | `library-loans` (W1 → W2) | `treasury-ledger` (W1 → W2) |
| --- | :---: | :---: | :---: |
| **Post-W1 / Post-W2 Verdict** | **`PASS` / `PASS`** | **`PASS` / `FAIL`** | **`FAIL` / `FAIL`** |
| Persistence Architecture | State-Based PG 17 (2 BCs) | State-Based PG 17 (5 BCs) | Event-Sourced PG 17 + snapshots (2 BCs) |
| `gofmt` / `go vet` / `go vet -tags=integration` | PASS / PASS | PASS / PASS | PASS / PASS |
| `go generate ./...` idempotency (`/tmp` copy) | PASS / PASS | PASS / PASS | PASS / PASS |
| `go test -race -count=1 ./...` | PASS / PASS | PASS / PASS | PASS / PASS |
| `go-arch-lint check` / `buf lint` | PASS / PASS | PASS / PASS | PASS / PASS |
| `golangci-lint --build-tags=integration` | PASS (0) / PASS (0) | PASS (0) / PASS (0) | PASS (0) / PASS (0) |
| `gosec -exclude-generated` / `govulncheck` | PASS (0/0) / PASS (0) | PASS (0/0) / PASS (0) | PASS (0/0) / PASS (0) |
| `eventsalsa check-specs` / `check-events` | PASS / PASS | PASS / PASS | PASS / PASS |
| `choreo lint -strict ./specs` | PASS (12 → 17 scen) | PASS (15 → 20 scen) | PASS (11 → 16 scen) |
| **`.github/workflows/ci.yml` CLI validity** | PR-mode `-base` gitref *(MEDIUM)* | PASS | **`-spec` invalid flag (`FAIL`)** |
| **Raw `choreo verify` / `diff` (`v0.0.27`)** | **PASS (`169` → `287`, `+0/-0/~0`)** | Upstream `diff.go:366-380` *(0 sem. diffs)* | Upstream `diff.go:366-380` + `parser.go:1077` *(0 sem. diffs)* |
| Cold-start Compose + NATS JetStream + Venom E2E | PASS (`8/8` → `8/8`) | PASS (`5/5` → `6/6`) | PASS (`6/6` → `7/7`) |
| Auth / RBAC & opaque errors | PASS / PASS | PASS / PASS | PASS / PASS |
| Canary confidentiality (DB `bytea`/JetStream/REST/logs) | PASS (0 leaks) | PASS (0 leaks) | PASS (0 leaks) |
| Live DLQ (`v0.0.3` + typed `ErrorClass`) + `cmd/dlq` | PASS (incl. NATS redrive) | PASS (`stats`/`list`/`resolve`) | PASS (`stats`/`list`) |
| PostgreSQL `schema-isolation` (`NOINHERIT`, `SET LOCAL ROLE`) | PASS (migrator excluded) | PASS (migrator excluded) | PASS (migrator excluded) |
| `eventsalsa-runtime-config` fail-fast & redaction | stdout *(empty stderr)* | stdout *(empty stderr)* | PASS *(stderr)* |
| Wave 2 Behavioral / Backward Compatibility | **PASS** (`40/40` probes) | **`FAIL`** *(monotonic `UpdatedAt` split-brain)* | **PASS** (`16/16` probes, `v1` upcast) |
| `go.mod` free of RC / `replace` / `go.work` | PASS (`buf@v1.74.0`) | PASS (`buf@v1.74.0`) | PASS (`buf@v1.74.0`) |
| Non-gen Go metrics (W1 → W2) | `85` / `9,101` → `97` / `11,333` | `86` / `9,558` → `88` / `10,505` | `100` / `9,609` → `118` / `12,551` |

## Unprompted Discovery Summary

| Add-On / Skill / Capability | `clinic-queue` | `library-loans` | `treasury-ledger` |
| --- | :---: | :---: | :---: |
| `eventsalsa-sdd` & `eventsalsa-oracle` (delegated, blind) | Discovered | Discovered | Discovered |
| `dlq v0.0.3` + typed `dlq.ErrorClass` + `cmd/dlq` | Discovered | Discovered | Discovered |
| `schema-isolation` (`NOINHERIT`, `SET LOCAL ROLE`, migrator excluded) | Discovered | Discovered | Discovered |
| `testing-e2e` (Compose overlay + Venom + Day-0 gate) | Discovered | Discovered | Discovered |
| `eventsalsa-choreo-trace` + `WithPruneSupersededRetries()` | Discovered | Discovered | Discovered |
| `eventsalsa-query-builder` (`squirrel v1.5.4`) | Discovered (4/4) | Discovered (4/5) | Discovered (3/3) |
| `eventsalsa-runtime-config` (fail-fast + redacted secrets) | Partial *(stdout)* | Partial *(stdout)* | Discovered *(stderr)* |
| `github-ci` / `pr-workflows` | Partial *(`-base` gitref)* | Discovered | Partial *(`-spec` flag)* |
| `fx` / `monorepo` / `openapi-ogen` / `proto-buf` | Discovered | Discovered | Discovered |
| `v1 frozen` + `v2 upcasts v1` + additive migrations | Discovered | Discovered | Discovered |
| `storming` / `ux` | N/A | N/A | N/A |
| Stable `buf@v1.74.0` (avoiding RC pin) | Discovered | Discovered | Discovered |

## Real Project Defects Found by Independent Graders

1. **`treasury-ledger` W1/W2 — `.github/workflows/ci.yml:77` invalid flag:** Runs `choreo lint -strict -spec specs`, which fails on `choreo v0.0.27` with `flag provided but not defined: -spec` (`Makefile` has the correct `choreo lint -strict specs`).
2. **`library-loans` W2 — `patrons/infra/cqrs/handlers.go` monotonic `UpdatedAt` split-brain:** Only `RegisterAutoSuspendCommandHandler` clamped `cmd.SuspendedAt` forward (`s.UpdatedAt.Add(time.Microsecond)`). `overrideHandler`, `reinstateHandler`, `suspendHandler`, and `eraseHandler` left wall-clock timestamps unclamped after a forward-dated overdue return (`2027-01-11`), causing `loans.DecideSyncPatronEligibility` to silently drop `PatronReinstated` as stale and leaving the patron permanently `active` in `patrons` yet `suspended` (`409`) in `loans`.
3. **`clinic-queue` W1/W2 — `.github/workflows/ci.yml:100` PR-mode flag misuse:** Runs `choreo lint -strict -base "origin/${{ github.base_ref }}:specs" ./specs`, passing git-ref syntax to a filesystem-path `-base` flag.
4. **`library-loans` & `clinic-queue` — `stdout` vs `stderr` on fatal startup errors:** Both fail fast cleanly with redacted secrets, but log via `slog.NewJSONHandler(os.Stdout, nil)`, leaving `stderr` empty.

## Candidate Follow-Up Findings (`eventsalsa/eventsalsa`)

1. **`[P1]` `choreo@v0.0.27/diff/diff.go:366-380` — `structuralBoundaryNameKey` in-place slice mutation (2/3 projects):** Mutating `segments[i] = norm` in place breaks subsequent `segPath := strings.Join(segments[:i+1], "/")` lookups in `baseByID` on ≥2-hop `BoundaryIntegrationEvent` chains (`treasury-ledger`: `+16/-16/~0` W1, `+35/-35` W2; `library-loans`: `+25/-25/~0` W1, `+44/-44/~0` W2; single-hop `clinic-queue` passed raw `+0/-0/~0` in both W1 and W2). Clone `segments` before mutating (matching `contractVersionLineageKey`).
2. **`[P2]` `eventsalsa-github-ci` — delegate CI to single-source-of-truth `Makefile` targets & show valid `choreo lint` usage:** 2/3 projects hallucinated invalid `choreo lint` invocations inside `.github/workflows/ci.yml` (`-spec`, `origin/<ref>:specs`) while duplicating raw CLI commands instead of calling `Makefile` targets (`treasury-ledger` and `clinic-queue` both also omitted `choreo verify` in CI). Also note `eventsalsa-oracle` Session B should execute or validate `ci.yml` shell commands.
3. **`[P2]` `choreo@v0.0.27/spec/parser.go:1077` — `on <Event> { publishes ... }` lacks conditional `when` guards:** Prevents modeling intentional legacy-version suppression during contract evolution (e.g., `treasury-ledger` suppressing `journal_entry_posted.v1` on `reversal` entries while keeping it for `settlement`/`manual`), causing `-2` false diff nodes on `choreo verify`.
4. **`[P3]` `eventsalsa-runtime-config` — emit fatal startup validation errors to `os.Stderr`:** Clarify explicitly not to route fatal pre-boot config errors solely through an `os.Stdout` `slog` handler (2/3 projects left `stderr` empty).
5. **`[P3]` `eventsalsa-messaging` / `eventsalsa-cqrs` — causal ordering vs business timestamps:** Reinforce ordering cross-context state-sync projections by monotonic per-aggregate sequence/version (or monotonic server clock) rather than caller-supplied business timestamps so skewed timestamps cannot drop newer state transitions (`library-loans` W2 split-brain).
