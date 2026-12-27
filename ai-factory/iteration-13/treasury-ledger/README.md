# `treasury-ledger` — AI Factory Iteration 13

Treasury transfers and double-entry ledger backend built with `eventsalsa v0.0.30` (`eventsalsa init -addons all`, `dlq v0.0.2`, `choreo v0.0.26`, `choreo/trace v0.0.15`, `venom v1.3.0`) under the unbiased, agent-owned Iteration 13 benchmark protocol.

- **Architecture:** Event-Sourced PostgreSQL 17 with per-BC schemas (`transfers`, `ledger`), `NOINHERIT` `app_rw`/`app_ro` + transaction-scoped `SET LOCAL ROLE` + `<bc>_worker` isolation, split `cmd/server` + `cmd/worker` + `cmd/migrate` + `cmd/dlq` (`fx`), Protobuf (`buf@v1.74.0`) + OpenAPI/`ogen` (14 protected ops + signed HMAC-SHA256 webhook with opaque `405`/`401`), rotatable encryption + `[Gzip, encrypt]` snapshots + HMAC blind indexes, NATS JetStream + `eventsalsa.dev/dlq v0.0.2` (`rawFallbackUnmarshaler`), Wave 2 dual-control high-value approval (`treasury_approver`, four-eyes), idempotent settled-transfer reversals (`TransferCreated v2 upcasts v1`, `ReversalJournalEntryPosted v1`), and filtered/paginated ledger listing.
- **Grading Verdicts:**
  - **Wave 1:** **`PASS`** (delegated Builder + **2 fresh rounds** of isolated clean-room Gate 3 Oracles A & B; 0 blind-allowlist violations; 0 blocking defects).
  - **Wave 2:** **`PASS`** (fresh R2 Builder + **1 fresh round** of isolated Gate 3 Oracles A & B; 0 blind-allowlist violations; real-binary normalized `choreo verify` PASS `295/295` nodes `+0 / -0 / ~0`; `70/70` 3-role RBAC matrix; `0` canary leaks across 241 DB columns / 11 NATS msgs / REST / logs; DLQ durability on both topics; live `schema-isolation` cross-BC denial; 0 blocking defects).
  - **Overall (W1 + W2):** **`PASS`**.
- **Codebase Metrics:** `103` non-generated Go files, `13,635` LOC.
- **Prompt & Verdict Log:** See [`PROMPTS.md`](./PROMPTS.md).
