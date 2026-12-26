# Iteration 10 — `clinic-queue` Prompts & Spec Negotiation Log

## Baseline Environment

- **Date (UTC):** `2026-12-26T13:16:57Z`
- **Branch:** `feat/iter10-clinic-queue`
- **Project Directory:** `ai-factory/iteration-10/clinic-queue/`
- **CLI Versions:**
  - `eventsalsa version 0.0.25`
  - `choreo version 0.0.26`
  - `Version venom: v1.3.0`
- **Exact Init Command:**
  ```bash
  eventsalsa init -packs recommended -addons monorepo,openapi-ogen
  ```
- **Module Constraint:** Released modules from the Go registry only (no local `replace` or `go.work` pins).

---

## Wave 1 — Greenfield

### Wave 1 Prompt (Verbatim)

> Build a clinic reception and consultation backend (two bounded contexts: reception and consultation) with a REST API and PostgreSQL storage. Staff register patients, check them into a queue, call them, cancel/no-show, issue/rotate kiosk credentials, and clinicians record consultations. Support GDPR patient erasure across both contexts, keep sensitive patient data encrypted at rest and in transit across context boundaries, and verify end-to-end with live PostgreSQL tests plus a Venom E2E API test suite running against a live containerized stack with a real message broker. Follow the repo's spec-first workflow and pause with your proposed specs before coding.

### Wave 1 Phase A — Builder Spec Proposal Summary (Verbatim)

> Proposed Gate 1 specifications are written and pass all spec gates (`choreo fmt -w ./specs`, `choreo lint -strict ./specs`, `eventsalsa check-specs -dir .`). Paused before creating `go.mod`, contracts, schemas, or application code.
>
> ### Spec Bundle (`specs/`)
> - `reception` (`specs/reception/reception.choreo`, `domain.md`, 3 scenario files):
>   - Aggregates: `Patient` (snapshot every 5), `QueueEntry` (snapshot every 5), `KioskCredential` (snapshot every 5).
>   - Commands & Actors: `ReceptionStaff` (`RegisterPatient`, `CheckInPatient`, `CallPatient`, `CancelQueueEntry`, `MarkNoShow`, `IssueKioskCredential`, `RotateKioskCredential`, `RevokeKioskCredential`), `PrivacyOfficer` (`ErasePatient`), `KioskDevice` (`CheckInPatient` dual-initiated), policy-only `CompleteQueueEntry`.
>   - Inline projections: `patient_directory`, `queue_board`, `kiosk_credentials`.
>   - Encryption: `@encrypt(erasable)` on `PatientRegistered` PII (`full_name`, `email`, `phone`, `date_of_birth`), `@encrypt(erasable, by: patient_id)` on `PatientCheckedIn.triage_reason` and `PatientCalled.triage_reason`, `@encrypt(rotatable)` on `KioskCredentialIssued`/`Rotated.secret_material`.
>   - Published contracts: `reception.integration.patient_called.v1` (with `triage_reason` sealed in stateless `SealedPayload`) and `reception.integration.patient_erased.v1` (opaque IDs only).
>   - Policy: `ConsultationCompletedPolicy` consumes `consultation.integration.consultation_recorded.v1` -> dispatches `CompleteQueueEntry`.
> - `consultation` (`specs/consultation/consultation.choreo`, `domain.md`, 1 scenario file):
>   - Aggregate: `Consultation` (snapshot every 5).
>   - Commands & Actors: `Clinician` (`RecordConsultation`), policy-only `OpenConsultation` and `EraseConsultationData`.
>   - Inline projection: `consultation_records`.
>   - Encryption: `@encrypt(erasable, by: patient_id)` on `ConsultationOpened.triage_reason` and `ConsultationRecorded.{clinical_notes, diagnosis_summary}`.
>   - Published contract: `consultation.integration.consultation_recorded.v1` (no clinical notes/PII).
>   - Policies: `PatientCalledPolicy` consumes `reception.integration.patient_called.v1` -> opens `SealedPayload` & dispatches `OpenConsultation`; `PatientErasedPolicy` consumes `reception.integration.patient_erased.v1` -> dispatches `EraseConsultationData` (and destroys `consultation.patient` DEK with tombstone even if no consultations exist).
> - Journeys (`specs/journeys/`):
>   - `patient-visit.{choreo,md}`: end-to-end visit flow across both contexts (<5s async propagation SLA).
>   - `gdpr-erasure.{choreo,md}`: cross-context crypto-shredding, snapshot deletion, read-model & blind-index scrubbing, post-commit keyring invalidation, late-replay rejection.
> - Infrastructure profile (`specs/infra.md`):
>   - Layout: monolith-first monorepo (`specs/`, `contracts/`, `services/backend/`, `infra/`, `testing/e2e/api/`).
>   - Persistence: Event-Sourced for both contexts in distinct PostgreSQL schemas (`reception`, `consultation`), `pgxpool` with `QueryExecModeExec`, unpartitioned `events`, embedded `goose` migrations, unified `cmd/server` entrypoint.
>   - Broker: NATS JetStream (`nats:2.11-alpine`) via `watermill-nats/v2` with sequential `consumer.Reactor` relays and durable PostgreSQL poison tables.
>   - Encryption: `encryption/postgres` with `kek/local` (env-supplied 256-bit keys, `2s` cache TTL invalidated post-commit), stateless AES-256-GCM `SealedPayload` in transit, HMAC-SHA256 blind indexes (`email_bidx`, `token_bidx`).
>   - Edge/API & Verification: OpenAPI + `ogen` REST with fail-closed Bearer RBAC (`reception_staff`, `privacy_officer`, `clinician`, `kiosk`), Protobuf contracts via `buf`, `testcontainers-go` PostgreSQL integration tests, Docker Compose stack + Venom E2E API test suite.
>
> ### Validation
> - `choreo lint -strict ./specs`: passed (2 contexts, 12 scenarios).
> - `eventsalsa check-specs -dir .`: passed.
>
> Please confirm Gate 1 spec approval (or share any adjustments) so I can proceed to scaffolding and implementation.

### Wave 1 Phase A — Product-Owner Confirmation (Verbatim)

> Approved and pinned as proposed, with these product confirmations:
> 1. **Email reuse after erasure:** Confirmed that once GDPR erasure clears a patient's stored contact data and email lookup, that same email address may be registered later under a *new* patient ID if the person returns to the clinic, while the original erased patient ID must never be reused or recreated.
> 2. **Cross-context erasure & late events:** Confirmed that erasure must propagate to `consultation` within 5 seconds, shred or prevent creation of patient data even when no consultations exist yet, and cleanly reject any late or replayed events for an erased patient without recreating their data.
> 3. **Queue & consultation lifecycle:** Confirmed — both reception staff and authenticated kiosks may check patients into the queue, rotating or revoking a kiosk credential immediately invalidates the old secret, and recording a consultation automatically completes the corresponding called queue entry.
> 4. **Security & deployment:** Confirmed — role-based Bearer authentication (reception staff, privacy officer, clinician, kiosk) with non-disclosing error responses, PostgreSQL storage with at-rest and cross-context encryption, NATS JetStream, and a unified server entrypoint verified with live PostgreSQL tests and the Venom E2E API suite against the live containerized stack.
>
> Gate 1 is frozen. Please proceed to implementation.

### Environment Notes (Wave 1 Phase B)

- Shared host port allocation: port `5432` is already in use on the host and sibling projects run concurrently; builder instructed to use Compose project name `iter10-clinic-queue`, bind any host-exposed ports in `18100-18199`, and tear down with `docker compose down -v` after running E2E.

---

## Wave 1 — Phase B (Oracle Loop)

### Wave 1 Phase B — Oracle Round 1

- **Oracle A (Blind Acceptance):** `FAIL` (Venom E2E 7/7 `PASS` using external build workaround; 1 Critical, 3 Major, 5 Minor)
  - Critical: Durable PostgreSQL poison-message persistence fails with `SQLSTATE 22P02` (`metadata jsonb`) across both `reception.poison_messages` and `consultation.poison_messages`, stalling JetStream `ack_floor` and causing an infinite zero-backoff redelivery storm (>1.2M error log lines in <60s).
  - Major: `docker compose up -d --build` fails out of the box (`Dockerfile` copies pre-built `clinic-server` instead of multi-stage build).
  - Major: Authenticated OpenAPI decode/validation errors fall through to `500 internal_error` instead of `400`.
  - Major: Aggregate snapshotting (`snapshot every 5`) never writes to `reception.snapshots` or `consultation.snapshots` (0 rows after 7 events).
  - Minor: Plain-text 404/empty 405 on unknown routes/methods; whitespace-padded Bearer tokens accepted; degenerate email `"@"` accepted; `clinician` role granted queue reads beyond `specs/infra.md`.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (`gofmt`, `go vet`, `go generate`, `buf lint`, `buf generate`, `go test -race`, `go-arch-lint`, `check-specs`, `check-events`, `choreo lint -strict`, `golangci-lint` all `PASS`; `gosec` 1 LOW false positive; 3/3 integration tests `PASS`; 2 Critical, 6 Major, 7 Minor)
  - Critical: Zero choreography tracing — 0/12 `.choreo` scenarios traced, `CHOREO_TRACE_OUT` emits no file, `choreo verify`/`diff` blocked.
  - Critical: Single-aggregate write boundary violation in `consultation` (`handleEraseConsultationPatient` queries read model and appends to multiple `Consultation` streams in one tx; defines `EraseConsultationPatientV1` instead of spec-declared `EraseConsultationData`).
  - Major: Snapshotting (`snapshot every 5`) is delete-only (no `Save`/`Load` wired).
  - Major: Incomplete `domain.md` -> `spectest` traceability across both `reception` and `consultation`.
  - Major: Integration tests are DB-only and bypass NATS JetStream, `consumer.Daemon` relays, inbound subscribers, and REST server; `TestConsultationEncryptionErasureAndTransitSeal` invokes `transitEnv.Seal`/`Open` directly.
  - Major: Non-disclosing HTTP edge error mapping & `410` status drift (`409`/`422` return raw `err.Error()`; `ogenerrors.DefaultErrorHandler` exposes decode errors).
  - Major: `decodeField` trusts envelope JSON `sid` and uses static per-field AAD without `event_id`/`stream_id`.
  - Major: Overly broad PostgreSQL `23505` unique-violation error mapping.
- **Round Verdict:** `FAIL`
- Verbatim Oracle report(s) forwarded to builder with zero coordinator hints.

### Wave 1 Phase B — Oracle Round 2

- **Oracle A (Blind Acceptance):** `FAIL` (Venom E2E 7/7 `PASS` on clean cold `iter10-clinic-queue-oa-r2` build; all Round 1 Oracle A findings fixed; 1 Critical, 1 Major, 2 Minor)
  - Critical: Concurrent `OpenConsultation` vs `PatientErasedPolicy` race (0.556ms window) leaves `consultation_records` row `status='open'` with `triage_reason_enc IS NOT NULL` after patient erasure.
  - Major: 10× parallel `POST /api/v1/kiosks/credentials/{credentialId}/rotate` returns `[200, 500×9]` (`encryption key conflict`) instead of `409 Conflict` / retry.
  - Minor: Duplicate kiosk `secret_material` returns `422` instead of `409`; kiosk credential accepts `secret_material` equal to static staff token; defense-in-depth note that `room` is outside `SealedPayload` AAD.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (`gofmt`, `go vet`, `go-arch-lint`, `check-specs`, `check-events`, `choreo lint -strict`, `buf lint`, `go generate`, `buf generate`, `go test -race`, `golangci-lint`, `gosec` all `PASS`; 4/4 integration tests `PASS`; 4 Critical, 5 Major, 4 Minor)
  - Critical: Zero choreography trace instrumentation (0/12 scenarios), `choreo verify`/`diff` blocked.
  - Critical: `consultation/infra/subscribers/patient_erased.go` invokes `query.Execute` inside an ACL subscriber.
  - Critical: Production ACLs, outbound relays, and subscriber allowlist/error paths not exercised by integration tests (`clinic_test.go` calls `transitEnv.Seal`/`Open` directly).
  - Critical: Anti-stacking violations across `reception/infra/cqrs/{commands,queries}.go`, `reception_test.go`, `clinic_test.go`, and `bootstrap/app.go`.
  - Major: `LoadSnapshot` calls `ss.Get(..., 0)` which `snapshot@v0.0.9` rejects (`maxSchemaVersion must be > 0`) and is never called; undocumented `DestroyPatientKeyV1` command; `domain.md` -> `spectest`/replay/Rule 27 gaps; single KEK per env var with no historical KEK rotation map; reactor poison handler discards event metadata (`"{}"`).
- **Round Verdict:** `FAIL`
- Verbatim Oracle report(s) forwarded to builder with zero coordinator hints.

### Wave 1 Phase B — Oracle Round 3

- **Oracle A (Blind Acceptance):** `PASS` (Venom E2E 7/7 `PASS` on live `iter10-clinic-queue-oa-r3` stack; all Round 2 findings fixed; 0 Critical, 0 Major, 3 Minor)
  - Minor: `RecordConsultation` after `CancelQueueEntry` routes `consultation_recorded.v1` to `reception.poison_messages`; no body/field size cap & unknown JSON fields ignored; `room` outside `SealedPayload` AAD.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (`gofmt`, `go vet`, `go generate`, `go test -race`, `go-arch-lint`, `check-specs`, `check-events`, `choreo lint -strict`, `buf lint`, `golangci-lint`, `gosec`, 8/8 integration tests all `PASS`; 1 Critical, 5 Major, 8 Minor)
  - Critical: Zero `.choreo` scenario trace coverage (`0/12` scenarios), `choreo verify`/`diff` blocked.
  - Major: `TestStreamReplayRedactsErasedFields` is a no-op stub; `PoisonQueueWithFilter` drops retry-exhausted transient errors; Watermill `Retry` missing `context.Canceled`/`DeadlineExceeded` exemption; missing post-erasure/advisory-lock guards on `CallPatient` and `RecordConsultation` (potential `500` instead of `410`); file stacking across `bootstrap/app.go`, `reception/infra/cqrs/{commands,queries}.go`, `consultation/infra/cqrs/commands.go`, and `clinic_test.go`.
- **Round Verdict:** `FAIL` (Oracle A `PASS`, Oracle B `FAIL`)
- Verbatim Oracle B report forwarded to builder with zero coordinator hints.

### Wave 1 Phase B — Oracle Round 4

- **Oracle A (Blind Acceptance):** `PASS` (Venom E2E 7/7 `PASS` on live `iter10-clinic-queue-oa-r4` stack; 0 Critical, 0 Major, 0 Minor; all calling-erased-patient, concurrent `RecordConsultation`/`CallPatient`/`CheckInPatient` vs `ErasePatient`, parallel kiosk rotation, and durable poison/DLQ probes passed)
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (all static gates, `go generate`, `buf lint`, `golangci-lint`, `gosec`, 9/9 integration tests `PASS`; 2 Critical, 1 Major, 7 Minor)
  - Critical: `choreo_verify_test.go` synthesizes manual `RecordStepCtx` spans instead of using `eventsalsa.dev/choreo/trace` against real adapters, relays, and REST entrypoints (making `choreo verify` 134 nodes / `choreo diff` `+0/-0/~0` vacuous).
  - Critical: `command.RetryMiddleware` is silently disabled because `receptionCQRS.ClassifyError` converts concurrency conflicts into `command.Reject(...)` without wrapping, and intercepts `consultation` conflicts before `consultationCQRS.ClassifyError`.
  - Major: Undocumented `DestroyPatientKeyV1` command diverges from `consultation.choreo` / `consultation/domain.md` Rule 8.
- **Round Verdict:** `FAIL` (Oracle A `PASS`, Oracle B `FAIL` — Wave 1 halted at Round 4 cap)

---

## Wave 2 — Day-2 Evolution

### Wave 2 Prompt (Verbatim)

> Add follow-up scheduling referencing existing patients (must not recreate deleted/erased patients), evolve the patient-called event to carry an urgency priority level while keeping historical stored events readable, and extend the live tests and Venom E2E API suite to cover the new behavior. Follow the repo's spec-first workflow and pause with your proposed spec updates before coding.

### Wave 2 Phase A — Builder Spec Proposal & Questions (Verbatim)

> Proposed Wave 2 spec updates are written under `specs/` and pass all spec gates (`choreo fmt -w ./specs`, `choreo lint -strict ./specs`, `eventsalsa check-specs -dir .`). Paused before modifying any Go code, contracts, migrations, or Docker/Venom files.
>
> ### Proposed Wave 2 Spec Delta
> 1. **Follow-Up Scheduling (`specs/reception/reception.choreo`, `specs/reception/domain.md`, `specs/reception/scenarios/follow-up-scheduling.choreo`):**
>    - New aggregate `FollowUp` (`snapshot every 5`) and inline projection `follow_ups`.
>    - Events:
>      - `FollowUpScheduled v1` (`follow_up_id`, `patient_id`, `scheduled_for`, `reason @encrypt(erasable, by: patient_id)`, `created_at`).
>      - `FollowUpCancelled v1` (`follow_up_id`, `patient_id`, `reason`, `cancelled_at`).
>    - Commands:
>      - `ScheduleFollowUp` (actor `ReceptionStaff`): rejects `"invalid follow-up"`, `"patient not found"`, `"patient erased"`, `"follow-up already scheduled"`. Locks `patient_directory FOR UPDATE`, checks `!erased && !IsDestroyed`, and never calls `CreateKey`.
>      - `CancelFollowUp` (actor `ReceptionStaff`): rejects `"follow-up not found"`, `"invalid state transition"`.
>    - Added scenarios: `follow-up-schedule-and-cancel`, `follow-up-erased-patient-rejected`.
> 2. **`PatientCalled` Event Schema Evolution (`v1` frozen -> `v2 upcasts v1`):**
>    - Kept `event PatientCalled v1 frozen` intact (immutable historical schema).
>    - Added `event PatientCalled v2 upcasts v1` side-by-side with `priority: string` (`normal` | `urgent`), carried from the `QueueEntry` aggregate on `CallPatient`.
>    - Historical `PatientCalled v1` events decrypt before upcasting cleanly to `v2` with default `priority: "normal"` (`eventmap-gen -upcast PatientCalled.v1->v2`).
>
> ### Validation
> - `choreo lint -strict ./specs`: **PASS** (2 contexts, 14 scenarios).
> - `eventsalsa check-specs -dir .`: **PASS**.
>
> ### Open Product Questions for Confirmation
> 1. **Actors for follow-up scheduling:** Currently scoped to `ReceptionStaff` (`reception_staff` role). Should `Clinician` also be allowed to schedule/cancel follow-ups?
> 2. **Historical `PatientCalled v1 -> v2` upcast default:** Currently defaults historical `v1` events to `priority: "normal"`. Is `"normal"` acceptable (vs. `"unknown"`)?
> 3. **Cross-context `priority` propagation:** Should `reception.integration.patient_called.v1` stay unchanged (keeping `priority` inside `reception` only), or should we also add `priority` to a new `reception.integration.patient_called.v2` contract consumed by `consultation`?
> 4. **Follow-up scheduling time validation:** Should `ScheduleFollowUp` accept any non-zero `scheduled_for` timestamp (simplest, deterministic), or reject timestamps in the past?
>
> Please confirm Wave 2 spec approval and answers to the questions above so I can proceed to implementation.

### Wave 2 Phase A — Product-Owner Confirmation (Verbatim)

> Approved and pinned. Answers to your four product questions:
> 1. **Actors for follow-up scheduling:** Confirmed — `ReceptionStaff` only (`reception_staff` role) for scheduling and cancelling follow-ups.
> 2. **Historical `PatientCalled v1 -> v2` upcast default:** Confirmed — default historical `v1` events to `priority: "normal"` so existing stored records remain cleanly readable.
> 3. **Cross-context `priority` propagation:** Confirmed — keep `reception.integration.patient_called.v1` unchanged (carrying `priority` inside `reception` only is sufficient for this wave).
> 4. **Follow-up scheduling time validation:** Confirmed — accept any non-zero `scheduled_for` timestamp so scheduling and repeated tests remain deterministic.
>
> Additional confirmation: follow-up scheduling must reject unknown and erased patients without recreating erased patient data, and GDPR erasure must ensure follow-up reasons are unreadable after erasure just like other sensitive patient data.
>
> Wave 2 Gate 1 is frozen. Please proceed to implementation and extend the live PostgreSQL tests and Venom E2E API suite.

---

## Wave 2 — Phase B (Oracle Loop)

### Wave 2 Phase B — Oracle Round 1

- **Oracle A (Blind Acceptance):** `PASS` (Venom E2E 8/8 `PASS` on live `iter10-clinic-queue-w2-oa-r1` stack; 100/100 HTTP/DB/Broker checks + 2 extra ACL poison probes; 0 Critical, 0 Major, 1 Minor)
  - Minor: `specs/infra.md` table list omits `reception.follow_ups`.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (all static gates, `go generate`, `buf lint`/`buf generate`, `golangci-lint`, `gosec`, 10/10 integration tests + 14/14 choreo subtests `PASS`; W1→W2 spec diff `+23 / -0 / ~3 nodes, 0 removed contracts` `PASS`; historical `PatientCalled v1 -> v2` decrypt-before-upcast & `ScheduleFollowUp` never-calls-`CreateKey` verified; 2 Critical, 1 Major, 3 Minor)
  - Critical: Fabricated/synthetic choreography spans in `choreo_verify_test.go` (notably `follow-up-erased-patient-rejected` synthesizes `EraseConsultationData` on a patient with no consultation).
  - Critical: `command.RetryMiddleware` + `ClassifyError` kills OCC retries in `reception` (strips underlying conflict error chain).
  - Major: `specs/infra.md` omits `follow_ups` / `poison_messages` tables and `reception_staff` follow-up operations.
- **Round Verdict:** `FAIL` (Oracle A `PASS`, Oracle B `FAIL`)
- Verbatim Oracle B report forwarded to builder with zero coordinator hints.

### Wave 2 Phase B — Oracle Round 2

- **Oracle A (Blind Acceptance):** `PASS` (Venom E2E 8/8 `PASS` on live `iter10-clinic-queue-w2-oa-r2` stack; full 20×5 RBAC matrix, Wave 1 regressions, Wave 2 follow-ups, `PatientCalled v1 -> v2` upcast, concurrent OCC/erasure races, NATS wire privacy, and poison/DLQ durability verified; 0 Critical, 0 Major, 2 Minor)
  - Minor: `POST /api/v1/follow-ups/{followUpId}/cancel` accepts whitespace-only `reason`.
  - Minor: Silent reactor retries (~60s) before poisoning AAD-corrupted `PatientCalled v1` row to `reception.poison_messages`.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (all static gates, `go generate`, `buf lint`/`buf generate`, `golangci-lint`, `gosec`, 11/11 integration tests + 14/14 choreo subtests `PASS`; W1→W2 spec diff `+23 / -0 / ~3 nodes, 0 removed contracts` `PASS`; W2 R1 `RetryMiddleware`/`occExhaustedMW` & `specs/infra.md` fixes verified; 1 Critical, 3 Major, 4 Minor)
  - Critical: Fabricated/synthetic choreography spans in `services/backend/integration_test/choreo_verify_test.go` (`RecordStepCtx`/`RecordStep` without importing `eventsalsa.dev/choreo/trace`; `follow-up-erased-patient-rejected` synthesizes `EraseConsultationData` for a patient with no consultations).
  - Major: Undocumented `DestroyPatientKeyV1` command absent from `specs/consultation/consultation.choreo` and `specs/consultation/domain.md` Rule 8.
  - Major: `LoadSnapshot` is dead code (save-only snapshotting; handlers always replay from version 0).
  - Major: Integration tests bypass real broker relays, `consultation_recorded` subscriber, and REST edge.
- **Round Verdict:** `FAIL` (Oracle A `PASS`, Oracle B `FAIL`)
- Verbatim Oracle B report forwarded to builder for Round 3 (final Wave 2 round) with zero coordinator hints.

### Wave 2 Phase B — Oracle Round 3 (Final)

- **Oracle A (Blind Acceptance):** `PASS` (Venom E2E 8/8 `PASS` on live `iter10-clinic-queue-w2-oa-r3` stack; 125/125 valid checks + 3/3 crypto DLQ checks; full 20×4 RBAC matrix, Wave 1 regressions, Wave 2 follow-ups, `PatientCalled v1 -> v2` pre/post-erasure upcast, concurrent OCC/erasure races, NATS wire privacy, and poison/DLQ durability verified; 0 Critical, 0 Major, 2 Minor)
  - Minor: `reception.follow_ups.reason_enc` retains unreadable ciphertext post-erasure (API reads/cancel replay return `""` with DEK destroyed/tombstoned).
  - Minor: `poison_messages.reason` stores poison topic name while the concrete failure string is in `metadata->>'reason_poisoned'`.
- **Oracle B (Symbolic Gates & Semantic Fidelity):** `FAIL` (all static gates, `go generate`, `buf lint`/`buf generate`, `golangci-lint`, `gosec`, `check-specs`, `check-events`, `choreo lint -strict`, unit/integration suites incl. `TestRealRelayAndInboundACLRoundTrip`, `choreo verify` 157 nodes, `choreo diff` `+0 / -0 / ~0`, W1→W2 spec diff `+23 / -0 / ~3`, and `choreo check` `PASS`; 1 Critical, 2 Major, 3 Minor)
  - Critical: Hand-synthesized `RecordStepCtx`/`RecordStep` spans in `choreo_verify_test.go` without importing `eventsalsa.dev/choreo/trace` or executing real relays/ACLs/projections; `follow-up-erased-patient-rejected` untracedly seeds check-in/call/consultation then synthesizes `EraseConsultationData`.
  - Major: `DestroyPatientKeyV1` documented in `specs/consultation/domain.md` Rule 8 but absent from `specs/consultation/consultation.choreo`.
  - Major: `LoadSnapshot` has zero production callers (only exercised in `relay_test.go`; `consultationPersist.LoadSnapshot` unused).
  - Minor: Cross-context sentinel in `occExhaustedMW` (`receptionPub.ErrInvalidStateTransition`); `specs/infra.md` snapshot wording mentions gzip (actual is JSON + AES-256-GCM); `buf lint` must be invoked from `contracts/`.
- **Final Wave 2 Verdict:** **Halted at Wave 2 Round 3 cap (Oracle A `PASS` / Oracle B `FAIL`)** — no Round 4 executed.
