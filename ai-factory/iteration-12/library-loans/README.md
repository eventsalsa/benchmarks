# `library-loans` — AI Factory Iteration 12

Library lending backend built with `eventsalsa v0.0.29` (`choreo v0.0.26`, `venom v1.3.0`) under the unbiased, agent-owned Iteration 12 benchmark protocol.

- **Architecture:** State-Based PostgreSQL 17 CQRS (`eventsalsa.dev/cqrs/persistence`) across 5 bounded contexts (`patrons`, `catalog`, `lending`, `fines`, `audit`) + shared `infrastructure` schema, split `cmd/server` + `cmd/worker`, Protobuf `public/` contracts (`buf@v1.74.0` + `protoc-gen-go@v1.36.12`), OpenAPI + `ogen` REST API with distinct `Librarian` vs `Manager` bearer auth, `watermill-sql/v4` `BYTEA` transactional outbox -> NATS JetStream with durable `infrastructure.poison_messages` sink, repository-layer envelope encryption + crypto-shredding + HMAC blind index, and Wave 2 `$10.00` unpaid-fine auto-suspension + manager-only lift/override.
- **Grading Verdicts:**
  - **Wave 1:** **`PASS`** (dedicated Builder + **2 fresh rounds** of isolated clean-room Gate 3 Oracles A & B catching a fast checkout→return-damaged JetStream race; `choreo verify` 5 contexts / 173 trace nodes, `choreo diff` `+0 / -0 / ~0`, `8/8` Venom E2E, `11/11` canary checks, `10×` concurrency, `4/4` poison/DLQ probes, `0` lint/`gosec`/`govulncheck` issues).
  - **Wave 2:** **`PASS`** (**1 fresh round** of isolated Gate 3 Oracles A & B; `choreo verify` 5 contexts / 231 trace nodes, `choreo diff` `+0 / -0 / ~0`, `9/9` Venom E2E, `6/6` independent `$9`/`$10` threshold & `Librarian`/`Manager` probes, `0` canary leaks, `0` poison).
  - **Overall (W1 + W2):** **`PASS`**.
- **Codebase Metrics:** 84 non-generated Go files, 6,037 LOC (77 prod / 4,601 LOC, 7 test / 1,436 LOC).
- **Prompt & Verdict Log:** See [`PROMPTS.md`](./PROMPTS.md).
