# `clinic-queue` — AI Factory Iteration 12

Clinic reception and consultation backend built with `eventsalsa v0.0.29` (`choreo v0.0.26`, `venom v1.3.0`) under the unbiased, agent-owned Iteration 12 benchmark protocol.

- **Architecture:** Event-Sourced PostgreSQL 17 with distinct schemas (`reception`, `consultations`, `infrastructure`), unified `cmd/server`, Protobuf `public/` contracts (`buf@v1.74.0` + `protoc-gen-go@v1.36.12`), OpenAPI + `ogen` REST API with role-separated bearer auth (`Receptionist`, `Clinician`, `Kiosk`), subject-scoped AES-256-GCM envelope encryption + HMAC blind index + cross-context GDPR erasure, NATS JetStream with isolated `EVENTSALSA_POISON` DLQ, Wave 2 priority tiers (`routine`/`urgent`/`emergency`, `PatientCheckedIn v1` frozen + `v2 upcasts v1`), and zero-PII `Clinician`-only `clinician_queue_view`.
- **Grading Verdicts:**
  - **Wave 1:** **`PASS`** (dedicated Builder + **3 fresh rounds** of isolated clean-room Gate 3 Oracles A & B; `choreo verify` 2 contexts / 188 trace nodes, `choreo diff` `+0 / -0 / ~0`, `8/8` Venom E2E, `0` canary leaks, `5/5` DLQ probes, `0` lint/`gosec`/`govulncheck` issues).
  - **Wave 2:** **`PASS`** (fresh Builder R2 + **1 fresh round** of isolated Gate 3 Oracles A & B; `choreo verify` 2 contexts / 237 trace nodes, `choreo diff` `+0 / -0 / ~0`, `9/9` Venom E2E, exact priority+FIFO ordering, erased waiting patient zero-PII, `0` canary leaks, `0` poison).
  - **Overall (W1 + W2):** **`PASS`**.
- **Codebase Metrics:** 70 non-generated Go files, 7,793 LOC (67 prod / 5,814 LOC).
- **Prompt & Verdict Log:** See [`PROMPTS.md`](./PROMPTS.md).
