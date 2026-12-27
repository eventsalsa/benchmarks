# `clinic-queue` — AI Factory Iteration 13

Clinic reception and consultation backend built with `eventsalsa v0.0.30` (`eventsalsa init -addons all`, `dlq v0.0.2`, `choreo v0.0.26`, `choreo/trace v0.0.15`, `venom v1.3.0`) under the unbiased, agent-owned Iteration 13 benchmark protocol.

- **Architecture:** Event-Sourced PostgreSQL 17 with per-BC schemas (`reception`, `consultations`), `NOINHERIT` `app_rw`/`app_ro` + transaction-scoped `SET LOCAL ROLE` + `<bc>_worker` isolation, unified `cmd/server` (`fx`) + `cmd/dlq`, Protobuf (`buf@v1.74.0`) + OpenAPI/`ogen` (20 ops, Ed25519 JWT RBAC), erasable AES-256-GCM encryption + stateless `SealedPayload` + HMAC blind index + cross-BC GDPR erasure with `IsDestroyed` tombstone checks, NATS JetStream + `eventsalsa.dev/dlq v0.0.2` (`:anon:<uuid>` poison durability), Wave 2 emergency triage/escalation + encrypted specialist referrals (`v1` frozen + `v2 upcasts v1` + side-by-side `.v1`/`.v2` contracts).
- **Grading Verdicts:**
  - **Wave 1:** **`PASS`** (delegated Builder + **2 fresh rounds** of isolated clean-room Gate 3 Oracles A & B; 0 blind-allowlist violations; 0 blocking defects; normalized `choreo diff` `+0 / -0 / ~0`).
  - **Wave 2:** **`PASS`** (fresh R2 Builder + **1 fresh round** of isolated Gate 3 Oracles A & B; 0 blind-allowlist violations; real-binary normalized `choreo verify` PASS `551/551` nodes `+0 / -0 / ~0`; `20/20` RBAC matrix; `0` canary leaks across 29 PG tables / 71 NATS msgs / logs; live `schema-isolation` cross-BC denial; 0 blocking defects).
  - **Overall (W1 + W2):** **`PASS`**.
- **Codebase Metrics:** `146` non-generated Go files, `16,631` LOC (`127` prod / `10,887` LOC; `19` test / `5,744` LOC).
- **Prompt & Verdict Log:** See [`PROMPTS.md`](./PROMPTS.md).
