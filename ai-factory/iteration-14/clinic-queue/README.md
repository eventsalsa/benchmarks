# `clinic-queue` — AI Factory Iteration 14

Backend-only monorepo for clinic reception and consultations (`reception` and `consultations` bounded contexts), built with **state-based PostgreSQL 17**, transactional outboxes, AES-256-GCM envelope encryption, NATS JetStream + Watermill, `eventsalsa.dev/dlq v0.0.3` (typed `dlq.ErrorClass` + `cmd/dlq` with live NATS redriver), PostgreSQL `schema-isolation` (`NOINHERIT` + `SET LOCAL ROLE`), and containerized Venom E2E verification.

## Baseline

- **Init:** `eventsalsa init -addons all` (11 add-ons)
- **CLI Tools:** `eventsalsa version 0.0.31`, `choreo version 0.0.27`, `venom v1.3.0`, `go1.27.5 linux/amd64`
- **Key Released Modules:** `choreo v0.0.27`, `choreo/trace v0.0.15`, `dlq v0.0.3`, `consumer v0.10.0`, `cqrs v0.0.8`, `cqrs/persistence v0.0.7`, `cqrs/persistence/postgres v0.0.5`, `encryption v0.7.0`, `snapshot v0.0.8`, `spectest v0.0.3`, `store v0.9.0`, `buf v1.74.0`
- **Compose / Ports:** `iter14-clinic-queue` (`19100-19102`, API `19110`), E2E overlay `iter14-clinic-queue-e2e` (`19120-19130`)
- **Metrics (Wave 2):** `97` non-generated Go files / `11,333` LOC (`88` prod / `8,340` LOC; `9` test / `2,993` LOC); `26` generated Go files / `33,227` LOC

## Grading Summary

| Wave | Lead Oracle Rounds | Post-Run Grader | Notes |
| --- | --- | :---: | --- |
| Wave 1 (Greenfield) | 3 rounds (6 fresh isolated subagents; R3 A `PASS`, R3 B `PASS`) | **`PASS`** | **Raw `choreo verify` PASS (`169` nodes, `+0/-0/~0`)**, `0` `govulncheck` vulns, `0` `gosec`, `0` `golangci-lint`, `8/8` Venom E2E, full live `cmd/dlq` (incl. NATS redrive), `schema-isolation` (`app_migrator` excluded from runtime), `squirrel` in 4/4 query files, `0` canary leaks, `0` Session A blind violations. Non-blocking notes: PR-mode `ci.yml:100` `-base` gitref syntax; `cmd/server` logs fail-fast errors to `stdout`. |
| Wave 2 (Day-2 Evolution) | 2 rounds (4 fresh isolated subagents; R2 A `PASS`, R2 B `PASS`) | **`PASS`** | **Raw `choreo verify` PASS (`287` nodes, `+0/-0/~0`)**, `0` `govulncheck` vulns, `8/8` Venom E2E, `40/40` effective live probes (emergency/urgent/normal/standard FIFO, kiosk `403`, escalation RBAC, dual-publish `v1`/`v2`, referral tracking + `referral_notes` encryption/erasure, legacy R1 rows, `0` canary leaks across both schemas & both JetStream streams, DLQ in both BCs + `cmd/dlq`), `0` Session A blind violations. |

See [`PROMPTS.md`](./PROMPTS.md) for the verbatim chronological handoff log.
