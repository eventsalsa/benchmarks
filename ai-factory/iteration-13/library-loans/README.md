# `library-loans` — AI Factory Iteration 13

Library lending backend built with `eventsalsa v0.0.30` (`eventsalsa init -addons all`, `dlq v0.0.2`, `choreo v0.0.26`, `choreo/trace v0.0.15`, `venom v1.3.0`) under the unbiased, agent-owned Iteration 13 benchmark protocol.

- **Architecture:** State-Based PostgreSQL 17 (`patrons`, `catalog`, `lending`, `billing`, `audit`) with `NOINHERIT` `app_rw`/`app_ro` + transaction-scoped `SET LOCAL ROLE` + 5 `<bc>_worker` login roles, split `cmd/api` + `cmd/worker` + `cmd/dlq` (`RoleScopedPool`), Watermill SQL transactional outbox + NATS JetStream + `eventsalsa.dev/dlq v0.0.2`, `squirrel v1.5.4` query builder across all 5 BCs, Protobuf (`buf@v1.74.0`) + OpenAPI/`ogen` (3-role JWT RBAC), erasable PII encryption + cross-BC GDPR erasure, and 4-path return-copy fan-out with out-of-order loan fencing & monotonic `source_version` headers.
- **Grading Verdicts:**
  - **Wave 1:** **`FAIL`** (delegated Builder + **5 fresh rounds** of isolated clean-room Gate 3 Oracles A & B; 0 blind-allowlist violations; all runtime/security/E2E/RBAC/GDPR/DLQ/`schema-isolation` checks passed live, stopped honestly on 2 objective gate failures: `golangci-lint run --build-tags=integration ./...` exit `1` on 2 `integration_test` issues missed by `Makefile`, and `+0 / -0 / ~6` normalized spec-vs-trace drift on `audit.return_audit_log` `operation: "upsert"` vs `"insert"` masked by the upstream `choreo@v0.0.26` vs `choreo/trace@v0.0.15` BIE naming bug).
  - **Wave 2:** Skipped per wave gating (Wave 1 `FAIL`).
  - **Overall:** **`FAIL`**.
- **Codebase Metrics:** `111` non-generated Go files, `11,259` LOC (`102` prod / `8,990` LOC; `9` test / `2,269` LOC).
- **Prompt & Verdict Log:** See [`PROMPTS.md`](./PROMPTS.md).
