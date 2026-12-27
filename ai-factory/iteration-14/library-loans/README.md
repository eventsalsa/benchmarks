# `library-loans` — AI Factory Iteration 14

Backend-only monorepo for library lending (`patrons`, `catalog`, `loans`, `fines`, and `audit` bounded contexts), built with **state-based PostgreSQL 17**, transactional `BYTEA` outboxes, AES-256-GCM envelope encryption, NATS JetStream + Watermill, `eventsalsa.dev/dlq v0.0.3` (typed `dlq.ErrorClass` + `cmd/dlq`), PostgreSQL `schema-isolation` (`NOINHERIT` + `SET LOCAL ROLE`), and containerized Venom E2E verification.

## Baseline

- **Init:** `eventsalsa init -addons all` (11 add-ons)
- **CLI Tools:** `eventsalsa version 0.0.31`, `choreo version 0.0.27`, `venom v1.3.0`, `go1.27.5 linux/amd64`
- **Key Released Modules:** `choreo v0.0.27`, `choreo/trace v0.0.15`, `dlq v0.0.3`, `cqrs v0.0.8`, `cqrs/persistence v0.0.7`, `cqrs/persistence/postgres v0.0.5`, `encryption v0.7.0`, `spectest v0.0.3`, `store v0.9.0`, `buf v1.74.0`
- **Compose / Ports:** `iter14-library-loans` (`19300-19302`), E2E overlay `iter14-library-loans-e2e` (`19310-19313`)
- **Metrics (Wave 2):** `88` non-generated Go files / `10,505` LOC (`79` prod / `7,917` LOC; `9` test / `2,588` LOC); `33` generated Go files / `35,940` LOC

## Grading Summary

| Wave | Lead Oracle Rounds | Post-Run Grader | Notes |
| --- | --- | :---: | --- |
| Wave 1 (Greenfield) | 2 rounds (4 fresh isolated subagents; R2 A `PASS`, R2 B repo `PASS`) | **`PASS`** | Zero real project defects (`golangci-lint --build-tags=integration` clean, `gosec` 0/0, `govulncheck` 0 reachable, `5/5` Venom E2E, `29`-table canary sweep `0` leaks, `dlq v0.0.3` + `cmd/dlq` verified, `schema-isolation` verified, `squirrel` in 4/5 BCs, valid `ci.yml`). Minor note: fatal startup errors logged to `stdout` instead of `stderr`. Raw `choreo verify`/`diff` (`+25/-25/~0`) confirmed as upstream `choreo@v0.0.27/diff/diff.go:366-380`. |
| Wave 2 (Day-2 Evolution) | 1 round (2 fresh isolated subagents; A `PASS`, B repo `PASS`) | **`FAIL`** | Live black-box testing reproduced a **real project defect**: `OverrideSuspension` / `ReinstatePatron` / `SuspendPatron` / `ErasePatronData` fail to clamp `UpdatedAt` monotonically after a forward-dated overdue return (`patrons/infra/cqrs/handlers.go`), causing `loans.DecideSyncPatronEligibility` to drop `PatronReinstated` as stale and leaving `patrons` `active` vs `loans` `suspended` (`409`). All static/security/E2E (`6/6` Venom)/RBAC/canary (`37` tables, `29` JetStream msgs)/DLQ/`schema-isolation` checks passed. Raw `choreo verify`/`diff` (`+44/-44/~0`) confirmed as `0` unmatched nodes/edges after non-mutating normalization. |

See [`PROMPTS.md`](./PROMPTS.md) for the verbatim chronological handoff log.
