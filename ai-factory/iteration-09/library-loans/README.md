# Iteration 9 — `library-loans`

State-based PostgreSQL CQRS library lending backend generated under the strict AI Factory benchmark protocol (product-only prompts, two-phase spec negotiation, zero backseat coaching, independent read-only Oracle loop).

## Baseline

- **Date:** 2026-12-23
- **Init command:** `eventsalsa init -packs recommended -addons monorepo,openapi-ogen`
- **CLI versions:** `eventsalsa 0.0.20`, `choreo 0.0.23`
- **Go toolchain:** `go 1.27.5` (no `replace` directives, no `go.work`)
- **Key released modules:** `eventsalsa.dev/choreo v0.0.23`, `eventsalsa.dev/choreo/trace v0.0.11`, `eventsalsa.dev/cqrs v0.0.5`, `eventsalsa.dev/cqrs/persistence v0.0.3`, `eventsalsa.dev/encryption v0.5.0`, `eventsalsa.dev/spectest v0.0.1`, `eventsalsa.dev/store v0.7.0`
- **Full prompt & Q&A archive:** [PROMPTS.md](PROMPTS.md)

## Domain & Architecture

- **Bounded context:** `lending` (`specs/lending/lending.choreo`, 45 numbered rules in `domain.md`, 18 scenarios across `patrons.choreo`, `loans.choreo`, `returns.choreo`, and `suspension.choreo`).
- **Aggregates:** `Patron`, `Copy`, `Loan`, `LateFee`, `AuditEntry`.
- **Return fan-out:** `ReturnAuditPolicy` (unconditional `RecordReturnAudit`), `CopyDispositionPolicy` (`RestockCopy` when intact, `QuarantineCopy` when damaged), `LateFeePolicy` (`AssessLateFee` when overdue — independent of damage).
- **Wave 2 suspension hold:** `PatronSuspensionPolicy` on `LateFeeAssessed` dispatches `SuspendPatron`, suspending patrons at >= 2 distinct late fees within a rolling 90-day inclusive window; `ClearPatronSuspension` (`DELETE /v1/patrons/{patronId}/suspension`) resets the counting baseline via `suspension_cleared_at`.
- **Privacy & encryption:** Patron `email` and `phone` use subject-scoped erasable DEKs (`eventsalsa.dev/encryption/postgres`), tombstone erasure with post-commit cache invalidation, redacted reads on destroyed keys, HMAC blind index lookup with a distinct key, and no PII in outbox/audit/contract payloads.
- **Messaging & REST:** Watermill `watermill-sql/v4` transactional outbox (`BYTEA` payload, JSON metadata adapter for `pgx.QueryExecModeExec`), forwarder + poison/retry/recoverer router, Protobuf integration contracts (`lending.integration.loan_returned.v1`, `lending.integration.late_fee_assessed.v1`), and `ogen` OpenAPI 3 server with fail-closed scoped bearer auth.

## Verification Summary

| Metric | Wave 1 | Wave 2 |
| --- | --- | --- |
| `choreo lint -strict` | 1 ctx, 14 scenarios | 1 ctx, 18 scenarios |
| `choreo verify` | 68 trace nodes | 100 trace nodes (run1 & run2) |
| `choreo diff` (spec → trace) | `+0 / -0 / ~0` | `+0 / -0 / ~0` |
| `choreo diff` (`run1` vs `run2`) | — | `+0 / -0 / ~0` |
| Oracle loop | R1 FAIL → R2 FAIL → R3 FAIL → R4 **PASS** | R1 FAIL → R2 **PASS** |
| Live PostgreSQL (`testcontainers-go` PG 16) | PASS (`8.76s`) | PASS (`14.84s`, `14.96s`) |

## Layout

- `specs/` — `.choreo` model, `domain.md`, `infra.md`, and 18 scenarios
- `contracts/` — OpenAPI 3 (`lending/v1/openapi.yaml`) and Protobuf integration contracts
- `services/backend/` — Go module (`130` non-gen prod files, `5,257` lines, max prod file `305` lines; `20` non-gen test files, `3,967` lines; `23` generated files)
- `.github/workflows/ci.yml` — SHA-pinned CI workflow with deterministic repeat-run trace diffing
