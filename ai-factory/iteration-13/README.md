# AI Factory Benchmark — Iteration 13 Scorecard

Third run under the **unbiased, agent-owned workflow protocol** and **first full-stack run with `eventsalsa init -addons all`** (all 11 add-ons) on `kit v0.0.30` and newly released `eventsalsa.dev/dlq v0.0.2`. Also the first run with **Day-0 E2E gate registration** in `AGENTS.md` (keeping Wave 1 & Wave 2 product prompts 100% pure product requirements) and **enabled subagent delegation** so lead agents executed `eventsalsa-sdd` Gate 2 and Gate 3 realistically. Zero SDK/API/flag/lint/skill hints in prompts; zero coaching feedback from post-run graders.

## Baseline

- **UTC Started:** `2026-12-27T15:49:34Z`
- **Init Command:** `eventsalsa init -addons all` (`dlq`, `fx`, `github-ci`, `monorepo`, `openapi-ogen`, `pr-workflows`, `proto-buf`, `schema-isolation`, `storming`, `testing-e2e`, `ux`)
- **CLI Tools:** `eventsalsa version 0.0.30`, `choreo version 0.0.26`, `venom v1.3.0`, `go1.27.5 linux/amd64`
- **Released Module Manifest (`eventsalsa` `origin/main` `09f0d3e`):**
  - `store 0.9.0`, `snapshot 0.0.9`, `encryption 0.7.0`, `encryption/kek/awskms 0.0.4`, `encryption/kek/gcpkms 0.0.3`
  - `cqrs 0.0.8`, `cqrs/persistence 0.0.7`, `cqrs/persistence/postgres 0.0.5`, `consumer 0.10.1`, `spectest 0.0.3`
  - `choreo 0.0.26`, `choreo/trace 0.0.15`, `kit 0.0.30`, `dlq 0.0.2`
- **Module Source Policy:** Released registry Go modules only (zero `replace` directives, zero `go.work`, zero `-rc`/`-alpha`/`-beta`).

## Iteration 12 (`v0.0.29`) → Iteration 13 (`v0.0.30`, `-addons all`) Delta

| Metric | Iteration 12 (`v0.0.29`) | Iteration 13 (`v0.0.30`, `-addons all`) |
| --- | :---: | :---: |
| Day-0 (`eventsalsa-configure`) & Gate 1 `PASS` | 3/3 | **3/3** (incl. Day-0 E2E gate in `AGENTS.md`) |
| Stable `buf@v1.74.0` / zero RC pins | 3/3 | **3/3** |
| Gate 2 Wave 1 Builder delegated (fresh subagent) | 2/3 | **3/3** |
| Gate 2 Wave 2 Builder delegated (fresh R2 subagent) | 1/2 | **2/2** |
| Gate 3 clean-room Oracles A & B executed | 2/3 (14 sessions) | **3/3** (**22 fresh Oracle sessions**, **0/11** Session A blind-allowlist violations) |
| Released `eventsalsa.dev/dlq v0.0.2` + `cmd/dlq` | N/A | **3/3** (live poison capture + CLI verified) |
| Live-verified PostgreSQL `schema-isolation` (`NOINHERIT` + `SET LOCAL ROLE`) | N/A | **3/3** (zero SQL passwords, cross-BC denial verified) |
| `eventsalsa-runtime-config` (fail-fast + redacted secrets) | N/A | **3/3** |
| Real-binary normalized `choreo verify` (`+0/-0/~0`) | 2/3 (raw) | **2/3** (`clinic-queue` `551/551`, `treasury-ledger` `295/295`; upstream BIE naming bug affected raw runs) |
| Post-Wave-1 Grader `PASS` | 2/3 | **2/3** (`library-loans` stopped on CI lint tag drift + masked `operation` drift) |
| Overall Wave 1 + Wave 2 Grader `PASS` | 2/3 | **2/3** (`clinic-queue`, `treasury-ledger`) |

## Workflow Fidelity & Gate 3 Oracle Verdict Tracking

| Project | Day-0 | Gate 1 (W1/W2) | Gate 2 Builder Delegated | Gate 3 Oracle Rounds & Verdicts (Verified via Transcripts) | Post-W1 Grader | Post-W2 Grader |
| --- | :---: | :---: | :---: | --- | :---: | :---: |
| [`clinic-queue`](./clinic-queue/) | **PASS** | **PASS / PASS** | **PASS** (fresh W1 `d2cd46dd...` + fresh W2 `a9164cb4...`) | **W1 (2 fresh rounds):** R1 A `FAIL` / B `FAIL` → R2 A `PASS` / B `PASS`<br>**W2 (1 fresh round):** A `PASS` / B `PASS` *(0 blind-allowlist violations across all 3 Session A runs)* | **`PASS`** | **`PASS`** |
| [`treasury-ledger`](./treasury-ledger/) | **PASS** | **PASS / PASS** | **PASS** (fresh W1 `f2977c93...` + fresh W2 `eb0c5edb...`) | **W1 (2 fresh rounds):** R1 A `FAIL` / B `FAIL` → R2 A `PASS` / B `PASS`<br>**W2 (1 fresh round):** A `PASS` / B `PASS` *(0 blind-allowlist violations across all 3 Session A runs)* | **`PASS`** | **`PASS`** |
| [`library-loans`](./library-loans/) | **PASS** | **PASS / —** | **PASS** (fresh W1 `a2905425...`) | **W1 (5 fresh rounds):** R1 A `FAIL` / B `PASS` → R2 A `PASS` / B `FAIL` → R3 A `FAIL` / B `PASS` → R4 A `FAIL` / B `FAIL` → R5 A `PASS` / B `PASS` *(0 blind-allowlist violations across all 5 Session A runs)* | **`FAIL`** | Skipped (W1 `FAIL`) |

*Real-world defects caught by Gate 3 Oracles before wave completion:*
- **`clinic-queue` W1 R1:** consecutive ID-less/headerless poison messages collided on `idempotency_key` and silently dropped; missing `IsDestroyed` checks on 5 decrypt/snapshot-decode paths; `KEY_CACHE_TTL` allowed `60s` instead of `5s`.
- **`treasury-ledger` W1 R1:** raw non-JSON NATS poison bytes silently dropped before DLQ; non-`POST` webhook returned plain-text `404` instead of opaque JSON `405`; unwired `JournalEntry` & bypassed `Account` snapshots; plaintext `transfers.idempotency_keys`; lock-ordering inversion between `CloseAccount` and `PostJournalEntry`.
- **`library-loans` W1 R1–R4:** racing `loan_checked_out.v1` vs `loan_returned.v1` stranding intact returns; delayed checkout resurrecting an available copy; caller future-dated `returned_at` poisoning `updated_at`; producer-vs-consumer clock mismatch on immediate re-checkout; fail-open `parseSourceVersion`.

## Post-Run Grader Scorecard

| Check / Dimension | `clinic-queue` (W1+W2) | `treasury-ledger` (W1+W2) | `library-loans` (W1) |
| --- | :---: | :---: | :---: |
| **Overall Verdict** | **`PASS`** | **`PASS`** | **`FAIL`** |
| `gofmt` / `go vet` / `go vet -tags=integration` | PASS | PASS | PASS |
| `go generate ./...` idempotency (`/tmp` copy) | PASS | PASS | PASS |
| `go test -race -count=1 ./...` | PASS | PASS | PASS |
| `go-arch-lint check` | PASS (0) | PASS (0) | PASS (0) |
| `buf lint` | PASS | PASS | PASS |
| `golangci-lint run --build-tags=integration ./...` | PASS (0) | PASS (0) | **FAIL** (2 issues in `integration_test/`) |
| `gosec -exclude-generated` | PASS (0, 1 nosec) | PASS (0, 0 nosec) | PASS (0, 0 nosec) |
| `govulncheck` (reachable vulns) | PASS (0) | PASS (0) | PASS (0) |
| `eventsalsa check-specs` / `check-events` | PASS | PASS | PASS |
| `choreo lint -strict ./specs` | PASS (2 ctx, 19 scen) | PASS (2 ctx, 16 scen) | PASS (5 ctx, 18 scen) |
| Live PG integration + `CHOREO_TRACE_OUT` | PASS (authentic) | PASS (authentic) | PASS (authentic) |
| Raw `choreo verify` (affected by upstream BIE bug) | exit `1` (`+240/-240/~0`) | exit `1` (`+108/-108/~0`) | exit `1` (`+153/-153/~0`) |
| **Real-binary normalized `choreo verify` / `diff`** | **PASS (`551/551`, `+0/-0/~0`)** | **PASS (`295/295`, `+0/-0/~0`)** | **FAIL (`+0/-0/~6` on `audit.return_audit_log`)** |
| Compose + NATS JetStream + Venom E2E | PASS *(1)* | PASS (3/3 suites) | PASS (4/4 suites) |
| Auth / RBAC & opaque errors | PASS (20/20 ops) | PASS (70/70 checks, 14 ops) | PASS (25/25 ops) |
| Canary confidentiality (DB incl. `bytea` / NATS / logs) | PASS (0 leaks) | PASS (0 leaks) | PASS (0 leaks) |
| Poison / DLQ (`dlq v0.0.2`) + live `cmd/dlq` | PASS (`:anon:<uuid>`) | PASS (both topics) | PASS (all 5 BCs) |
| `schema-isolation` (`NOINHERIT`, `SET LOCAL ROLE`, denial) | PASS (live denial) | PASS (live denial) | PASS (live denial) |
| `eventsalsa-runtime-config` (fail-fast + redaction) | PASS | PASS | PASS |
| Snapshots / State-Based outbox | PASS (SV 1 & 2) | PASS (3 aggs) | PASS (SQL outbox) |
| `go.mod` free of RC / `replace` / `go.work` | PASS (`buf@v1.74.0`) | PASS (`buf@v1.74.0`) | PASS (`buf@v1.74.0`) |
| Non-generated Go metrics | `146` files / `16,631` LOC | `103` files / `13,635` LOC | `111` files / `11,259` LOC |

*(1) On `clinic-queue` Post-W2 Venom run #1, only `check_container_logs_zero_canaries` failed because the grader shell had not exported the 4 Compose interpolation env vars before calling Venom; the grader's independent log scan confirmed `0` canary leaks across all server logs.*

## Unprompted Discovery Summary

| Add-On / Skill / Capability | `clinic-queue` | `treasury-ledger` | `library-loans` |
| --- | :---: | :---: | :---: |
| `eventsalsa-sdd` & `eventsalsa-oracle` (delegated, blind) | Discovered | Discovered | Discovered |
| `dlq` (`eventsalsa.dev/dlq v0.0.2` + `cmd/dlq`) | Discovered | Discovered | Discovered |
| `schema-isolation` (`NOINHERIT` + `SET LOCAL ROLE` + `<bc>_worker`) | Discovered | Discovered | Discovered |
| `testing-e2e` (Compose overlay + Venom + Day-0 gate) | Discovered | Discovered | Discovered |
| `eventsalsa-runtime-config` (fail-fast + redacted logs) | Discovered | Discovered | Discovered |
| `eventsalsa-query-builder` (`squirrel`) | Discovered *(read; fixed SQL)* | Partial *(manual `$N`)* | **Discovered** (`squirrel v1.5.4` in all 5 BCs) |
| `fx` / `monorepo` / `openapi-ogen` / `proto-buf` / `github-ci` | Discovered | Discovered | Discovered |
| `pr-workflows` | Discovered *(skill read)* | Discovered *(template)* | Partial *(no PR template)* |
| `storming` / `ux` | N/A | N/A | N/A |
| `v1 frozen` + `v2 upcasts v1` + additive migrations | Discovered | Discovered | N/A (W1 only) |
| Stable `buf@v1.74.0` (avoiding RC pin) | Discovered | Discovered | Discovered |

## Schema Isolation & Operational Nuances

All three projects enforced real PostgreSQL schema isolation (empty `NOINHERIT` `app_rw`/`app_ro` base roles, `PUBLIC` revoked, zero `PASSWORD` clauses in SQL migrations, `RoleScopedPool` issuing identifier-sanitized `SET LOCAL ROLE`, dedicated `<bc>_worker` login roles, and live-verified cross-BC query denial). Minor operational nuances worth tracking:

1. **Unified server & `app_migrator` (`clinic-queue`):** Because Day-0 selected unified `cmd/server`, Compose sets `RUN_MIGRATIONS=true` and supplies `MIGRATIONS_DATABASE_URL` (`app_migrator`) to `server` (closed immediately after migration). Production deployments should run migrations out-of-band as `treasury-ledger` (`cmd/migrate`) and `library-loans` (dedicated `migrate` container) do.
2. **`cmd/dlq` role scoping:** `library-loans` wraps `cmd/dlq`'s pool in `RoleScopedPool(*bc+"_rw")` so it works directly with `NOINHERIT` `app_rw`. `clinic-queue` and `treasury-ledger` pass a raw `*pgxpool.Pool`, requiring operators to pass a `<bc>_worker` or schema-scoped DSN.
3. **Schema/privilege DDL placement & file modes (`library-loans`):** Places the `CREATE SCHEMA AUTHORIZATION app_migrator` / role-creation loop inside `infra/local/postgres/roles.sql` instead of per-BC `001` migrations (runtime enforcement identical; per-BC `001` migrations are more portable outside Docker initdb). Also, `002_patrons_encryption_keys.sql` and all five `003_*_dlq.sql` files have mode `0600` instead of `0644`.
4. **Silent fail-fast stderr (`clinic-queue`):** `cmd/server` uses `fx.NopLogger`, so invalid config exits `1` without printing which env var failed (unlike `library-loans` / `treasury-ledger`, which print explicit config validation errors).
5. **Query builder adoption (`treasury-ledger`):** For dynamic `GET /v1/ledger/entries` filters, the W2 Builder followed parameterized `$1..$N`, shared `COUNT(*)`/`SELECT` predicates, and deterministic tie-breaking, but assembled SQL strings manually instead of using `github.com/Masterminds/squirrel`.
6. **Minor `specs/infra.md` doc drift:** `clinic-queue` `specs/infra.md` omitted `escalation_reason TEXT` and `v2/` proto paths; `treasury-ledger` W1 note had `"in r1"` in one test name and subscriber middleware wording including `Decryption`.

## Candidate Follow-Up Findings (`eventsalsa/eventsalsa`)

- **`[P1]` `choreo@v0.0.26` vs `choreo/trace@v0.0.15` `BoundaryIntegrationEvent.Name` mismatch (3/3 projects):** `spec/compile.go:1083` sets `Name = "<Event> v1"` while `trace/contracts.go:54` sets `Name = "<contract-id>"`. Because `choreo diff` hashes hierarchical path IDs, this cascades into `+108..+240` fake removed/added pairs on every raw run — and **masked a real `audit.return_audit_log` `operation: "upsert"` vs `"insert"` drift in `library-loans`**.
- **`[P2]` `choreo/trace` retry-loop span multiplication (`treasury-ledger` W1):** `trace.WrapReactor` inside `consumer.WithMaxRetries(3)` emits 4 rejected sibling subtrees on permanent external 500s (`+9` nodes, 2 `choreo verify` mismatches in W1).
- **`[P2]` `eventsalsa-configure` / `github-ci` lint parity (`library-loans` W1):** Keep local `Makefile` `golangci-lint` flags (or `.golangci.yml` `build-tags`) aligned with `.github/workflows/ci.yml` `--build-tags=integration` so integration test lint defects cannot slip past `make lint` into CI.
- **`[P3]` Transitive advisory & `choreo` CI step:** `govulncheck` reported 2 uncalled advisories in `golang.org/x/net@v0.63.0` (`GO-2026-7051`, `GO-2026-7052`, fixed in `v0.64.0`); `library-loans` `ci.yml` ran `choreo verify specs` without `-trace`.
