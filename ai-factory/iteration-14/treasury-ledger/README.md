# `treasury-ledger` — AI Factory Iteration 14

Backend-only monorepo for treasury transfers and double-entry accounting (`transfers` and `ledger` bounded contexts), built with **event-sourced PostgreSQL 17**, periodic snapshots, AES-256-GCM envelope encryption, NATS JetStream + Watermill, `eventsalsa.dev/dlq v0.0.3` (typed `dlq.ErrorClass`), PostgreSQL `schema-isolation` (`NOINHERIT` + `SET LOCAL ROLE`), and containerized Venom E2E verification.

## Baseline

- **Init:** `eventsalsa init -addons all` (11 add-ons)
- **CLI Tools:** `eventsalsa version 0.0.31`, `choreo version 0.0.27`, `venom v1.3.0`, `go1.27.5 linux/amd64`
- **Key Released Modules:** `choreo v0.0.27`, `choreo/trace v0.0.15`, `dlq v0.0.3`, `consumer v0.10.1`, `cqrs v0.0.8`, `cqrs/persistence v0.0.7`, `cqrs/persistence/postgres v0.0.5`, `encryption v0.7.0`, `snapshot v0.0.9`, `spectest v0.0.3`, `store v0.9.0`, `buf v1.74.0`
- **Compose / Ports:** `iter14-treasury-ledger` (`19200-19203`), E2E overlay `iter14-treasury-ledger-e2e` (`19220-19224`)
- **Metrics:** `100` non-generated Go files / `9,609` LOC (`94` prod / `7,297` LOC; `6` test / `2,312` LOC)

## Grading Summary

| Wave | Lead Oracle Rounds | Post-Run Grader | Notes |
| --- | --- | :---: | --- |
| Wave 1 (Greenfield) | 2 rounds (4 fresh isolated subagents; R2 A `PASS`, R2 B `PASS`) | **`FAIL`** | Single real project defect: `.github/workflows/ci.yml:77` runs `choreo lint -strict -spec specs` (`flag provided but not defined: -spec` on `choreo v0.0.27`). All static, security, E2E (`6/6` Venom suites), RBAC/HMAC, canary (`221` DB columns, `0` leaks), `dlq v0.0.3` + `cmd/dlq`, `schema-isolation` (`6/6` live denials), `runtime-config` fail-fast stderr, and `squirrel` checks passed. Raw `choreo verify`/`diff` (`+16/-16/~0`) confirmed as upstream `eventsalsa.dev/choreo@v0.0.27/diff/diff.go:366-380` in-place slice mutation bug (0 semantic diffs). |
| Wave 2 (Day-2 Evolution) | Skipped | Skipped | Stopped honestly at Wave 1 per benchmark protocol. |

See [`PROMPTS.md`](./PROMPTS.md) for the verbatim chronological handoff log.
