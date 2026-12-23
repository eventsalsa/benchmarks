# Iteration 09 — `clinic-queue` Prompts & Spec Negotiation Log

## Baseline Environment
- **Date (UTC):** `2026-12-23T16:10:21Z`
- **Worktree / Branch:** `/tmp/wt-iter9-clinic-queue` (`feat/iter09-clinic-queue`)
- **Project Directory:** `ai-factory/iteration-09/clinic-queue/`
- **CLI Versions:**
  - `eventsalsa version 0.0.20`
  - `choreo version 0.0.23`
  - `grok 1.0.116 (d45bc0d81417) [stable]` (`deepseek-flash`)
- **Exact Init Command:**
  ```bash
  eventsalsa init -packs recommended -addons monorepo,openapi-ogen
  ```
- **Module Constraint:** Released modules from the Go registry only (no local `replace` or `go.work` pins).

---

## Wave 1 — Greenfield

### Verbatim Product Prompt
> Build a clinic reception and consultation backend (two bounded contexts: reception and consultation) with a REST API and PostgreSQL storage. Staff register patients, check them into a queue, call them, cancel/no-show, issue/rotate kiosk credentials, and clinicians record consultations. Support GDPR patient erasure across both contexts, keep sensitive patient data encrypted at rest and in transit across context boundaries, and verify end-to-end with live PostgreSQL tests. Follow the repo's spec-first workflow and pause with your proposed specs before coding.

### Phase A — Spec Negotiation Q&A

#### Builder Proposal (Summary)
> Proposed specifications are written and frozen in `specs/`, with validation gates passing. No Go module, contracts, migrations, or application code have been created yet.
>
> - `specs/reception/reception.choreo` — 3 aggregates (`Patient`, `QueueEntry`, `KioskCredential`), 9 commands, 9 events, 3 inline projections, 2 published contracts, 4 actors/externals
> - `specs/consultation/consultation.choreo` — 2 aggregates (`ConsultationPatient`, `Consultation`), 3 commands, 3 events, 2 inline projections, 2 inbound contract policies
> - `specs/reception/domain.md` (27 rules), `specs/consultation/domain.md` (20 rules), `specs/infra.md`, `specs/reception/infra.md`, `specs/consultation/infra.md`, scenarios (`registration`, `queue`, `kiosk_credentials`, `consultations`), and `specs/journeys/patient-erasure.choreo` + `.md`
> - Key decisions: PostgreSQL 16+ event-sourced for both contexts; queue lifecycle `Waiting -> Called -> NoShow` and `Waiting|Called -> Cancelled` with unique active ticket per location; kiosk raw secrets returned once at HTTP edge and only hashed secrets stored; subject-scoped erasable encryption at rest in both contexts; encrypted-in-transit patient profile on `reception.integration.patient_registered.v1`; idempotent GDPR erasure across both contexts with 30-second target and poison routing; OpenAPI REST per context with fail-closed role auth (4 staff roles + kiosk credentials); in-process cross-context messaging broker with relays and graceful shutdown.
> - Gates passed: `choreo lint -strict ./specs`, `eventsalsa check-specs -dir . -level strict`, `eventsalsa check-events -dir .`.
> - Asked to confirm the specifications, or send any changes to the contracts, erasure behavior, authentication model, or persistence choices before coding.

#### Coordinator (Product Owner) Confirmation — Spec Pinned
> The proposed specifications look great — approved and pinned. A few quick product confirmations:
> 1. **Email reuse after erasure:** Confirmed that clearing the erased patient's email lookup allows the same email to be registered under a *new* patient ID later, while the old erased patient ID itself must never be re-registered.
> 2. **Out-of-order erasure vs. registration:** If a patient erasure notice arrives at consultation before the registration notice, consultation must handle it safely (either retry until the registration is present or refuse/record erasure so a late registration cannot resurrect an erased patient). Keep reception and consultation erasure idempotent.
> 3. **Kiosk scope:** Confirmed that kiosk credentials are bound to a single clinic location and may only check in patients at that location, and rotating a credential immediately invalidates the previous secret.
> 4. **Consultations:** Linking consultations to `patient_id` (without requiring `queue_entry_id`) is fine for now.
> 5. **Auth, persistence, and encryption:** Confirmed — the 4 staff roles plus kiosk credentials with fail-closed authorization, PostgreSQL storage, encryption at rest and across context boundaries, and the 30-second erasure target are all approved.
>
> Please proceed to implement the approved specs and verify everything end-to-end against live PostgreSQL. Do not add local `replace` directives or `go.work` files, do not run `git commit`/`git push`/`gh`, and keep strict isolation inside `/tmp/wt-iter9-clinic-queue/ai-factory/iteration-09/clinic-queue/`.

---

## Wave 1 — Phase B (Build & Oracle Loop)

### Oracle W1 Round 1 — `FAIL`
- Fresh read-only Oracle session `15af9234-1571-4e32-b551-6d4526f06022` (46 turns, 486s).
- Passed static gates; 0 critical, 9 major, 4 minor findings:
  1. Major: canonical `<ctx>/infra/projections` and `<ctx>/infra/messaging` subpackage separation missing.
  2. Major: file stacking in domain aggregates, CQRS files, HTTP handlers, and integration suites.
  3. Major: Kiosk check-in Inbound ACL embedded in `Handler.KioskCheckIn` without edge middleware / `cqrs.WithObservability`.
  4. Major: Consultation non-PII projections decode full encrypted events.
  5. Major: Consultation erasure concurrency window can leave `consultation_summaries` after erasure.
  6. Major: `domain.md` closure missing numbered rules for `ErrInvalidConsultationPatient` and invalid rotate kiosk credential, plus mislabeled rule 15 test.
  7. Major: Duplicate-registration contract idempotency test uses mismatched AAD (passes silently via poison).
  8. Major: Historical transit KEK rotation and injectable KMS keyring unsupported.
  9. Major: Worker runtime failures discarded; `-worker-only` can hang with dead workers.
  10. Minor: `patient_directory` writes `HMAC("")` instead of SQL `NULL` for empty email.
  11. Minor: Consultation migration naming `003_projections.sql` vs `004_projections.sql`.
  12. Minor: PgBouncer and production `sslmode=require` connection policies not configurable in bootstrap.
  13. Minor: Missing integration assertions for `email_bidx IS NULL` after erasure and raw kiosk secret absent from `reception.events` / `reception.kiosk_credentials`.
- Full verbatim Oracle report forwarded to builder without coordinator SDK hints.

### Oracle W1 Round 2 — `FAIL`
- Fresh read-only Oracle session `38427205-1b5f-402a-ad7e-9b3699f8c2aa` (60 turns, 414s).
- Passed static gates; 0 critical, 3 major, 4 minor findings:
  1. Major: `public/commands/v1` and `public/queries/v1` files stacked by technical taxonomy.
  2. Major: Unmounted transit `kek_id` (`encryption.ErrKeyNotFound`) classified as retryable instead of permanent.
  3. Major: `ListPatientConsultations` returns `200 []` for nonexistent patient IDs instead of `404`.
  4. Minor: Operation-to-role map lacks test/startup verification against generated operations list.
  5. Minor: Reception CQRS adapters share `adapters.go`.
  6. Minor: Composition root `bootstrap/app.go` remains monolithic.
  7. Minor: Consultation blank-`patient_id` validation bypassed for already registered/erased states.
- Full verbatim Oracle report forwarded to builder without coordinator SDK hints.

### Oracle W1 Round 3 — `FAIL`
- Fresh read-only Oracle session `64b6a3ac-cf24-4fa0-aaf8-e70e3a46e09c` (36 turns, 291s).
- Passed static gates; 0 critical, 2 major, 3 minor findings:
  1. Major: Blank/whitespace `patient_id` rejected with 404/409 instead of 400 in `RecordConsultation` and `CheckInPatient`.
  2. Major: Erased consultation detail responses omit required `status = "erased"` field.
  3. Minor: Concurrent duplicate `RegisterConsultationPatient` maps `ErrKeyExists` to `ErrConsultationPatientErased`.
  4. Minor: Create responses echo untrimmed request values while persisted values are trimmed.
  5. Minor: Test trace publisher double-publishes messages without parsed contract type.
- Full verbatim Oracle report forwarded to builder without coordinator SDK hints.




### Oracle W1 Round 4 — `FAIL`
- Fresh read-only Oracle session `7bd6c292-5635-43e7-a557-91734e63ee51` (52 turns, 326s).
- Passed static gates; 0 critical, 1 major, 2 minor findings:
  1. Major: Poison messages on in-memory `gochannel` have no durable retention or operator replay path.
  2. Minor: `CLINIC_STAFF_TOKENS` accepts unknown role names instead of failing startup.
  3. Minor: Contract timestamps silently fall back to `time.Now().UTC()` instead of permanent failure.
- Full verbatim Oracle report forwarded to builder without coordinator SDK hints.

### Oracle W1 Round 5 — `PASS`
- Fresh read-only Oracle session `a23cbc0b-a098-4d30-953e-60dc3958f8dc` (41 turns, 312s).
- **Verdict: `PASS`** (0 critical, 0 major, 6 minor).
- Minor notes: startup error path messaging resource leak; injected transit keyring bypasses historical keys map; outbound relay omits zero timestamp; domain decider validation order for existing aggregates; `specs/reception/infra.md` wording on `GetKioskCredential` hash; 3 minor integration assertion gaps.

---

## Wave 2 — Day-2 Evolution

### Verbatim Product Prompt
> Add follow-up scheduling referencing existing patients (must not recreate deleted/erased patients), and evolve the patient-called event to carry an urgency priority level while keeping historical stored events readable.

### Phase A / Execution Log
- Sent verbatim to builder session `5749a0f4-f623-448a-97cc-fb8ae08cb7c9` with only workspace isolation, registry-only module, git-free, and spec-first verification constraints (no SDK/CLI/flag/skill hints).
- Builder updated specs first, implemented follow-up scheduling (`FollowUp` aggregate, `ScheduleFollowUp`, `FollowUpScheduled v1`, `follow_up_schedule` inline projection with `FOR UPDATE` guard against recreating missing/erased patients, and same-tx erasure cleanup), evolved `PatientCalled` to `v2` with urgency priority (`routine`, `urgent`, `emergency`) while preserving `v1` unchanged and installing explicit `v1 -> v2` upcasters in both full and redacted codecs via `eventmap-gen -upcast PatientCalled.v1->v2`.
- Completed in 80 turns / 339s with all gates passing.

### Oracle W2 Round 1 — `PASS`
- Fresh read-only Oracle session `40aaac26-64fc-41dc-baa2-80fc17fb6cbe` (47 turns, 146s).
- **Verdict: `PASS`** (0 critical, 0 major, 5 minor).
- Minor notes: unreachable legacy `eventsv1.PatientCalled` branch in `queue_board.go`; missing default-priority HTTP assertion in `reception_queue_test.go`; follow-up vs. erasure concurrency test not added alongside consultation vs. erasure test; erased-patient follow-up rejection test omits explicit `FollowUp` stream row count assertion; `GetFollowUp` adds stricter `status = 'registered'` join beyond spec wording.

### Environment / Infra Notes
- Builder and coordinator ran live PostgreSQL integration tests against local PostgreSQL (`TEST_DATABASE_URL="postgres://postgres:postgres@127.0.0.1:5432/clinic_queue_test?sslmode=disable"`), as Docker socket access was unavailable in the sandbox.
- All read-only Oracle runs validated static gates, `go test -race`, and `go test -tags=integration -c` compilation (Docker and loopback TCP blocked in read-only sandbox).

