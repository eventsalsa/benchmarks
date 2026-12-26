# Consultations Bounded Context (`consultations`)

Owns clinician consultation lifecycle, encrypted clinical notes and outcome summaries, and downstream GDPR erasure synchronization.

## Business Rules

### Ticket Eligibility

1. When `reception.integration.patient_called.v1` arrives via `PatientCalled Inbound ACL`, `PatientCalledPolicy` dispatches `RecordCalledTicket` on `TicketEligibility` (keyed by `ticket_id`). Duplicate deliveries for the same `ticket_id` are idempotent no-ops.

### Consultation Lifecycle

2. `StartConsultation` requires the referenced `ticket_id` to be present in `called_tickets` (otherwise rejected with "ticket not called") and the patient not to be marked erased (otherwise rejected with "patient erased"). Starting a consultation for an already-started `consultation_id` or a `ticket_id` that already has a consultation is rejected with "consultation already started".
3. `RecordConsultationNotes` requires an existing, `in_progress` consultation, a non-erased patient (verified against `IsDestroyed` / `patient_erased`), and non-empty `notes` (trimmed). `notes` is encrypted at rest under the patient's erasable DEK (`scope: patient_pii`, `scope_id: patient_id`).
4. `RecordConsultationOutcome` requires an existing, `in_progress` consultation, a non-erased patient, a non-empty `outcome_code`, and a non-empty `summary`. `summary` is encrypted at rest under the patient's erasable DEK (`scope: patient_pii`, `scope_id: patient_id`). `outcome_code` is a non-PII classification code retained for reporting integrity.
5. `CompleteConsultation` requires an existing, `in_progress` consultation that already has a recorded outcome (`outcome_code != ""`), transitioning status to `completed`. Completing without an outcome is rejected with "outcome not recorded".

### GDPR Erasure Synchronization

6. When `reception.integration.patient_erased.v1` arrives via `PatientErased Inbound ACL`, `PatientErasurePolicy` dispatches `EraseConsultationPatientData` for each consultation belonging to `patient_id`.
7. `EraseConsultationPatientData` is rejected when the consultation does not exist. Repeating erasure on an already-erased consultation is an idempotent no-op.
8. `EraseConsultationPatientData` emits `ConsultationPatientDataErased` (containing only `consultation_id`, `patient_id`, and `erased_at`), deletes the consultation's snapshot, marks `patient_erased = true`, and scrubs live `notes`/`summary` ciphertext columns in `consultation_summaries` to `NULL` while preserving `consultation_id`, `ticket_id`, `patient_id`, `clinician_id`, `status`, `outcome_code`, and lifecycle timestamps.
9. Reading an erased consultation returns redacted zero values (`""`) for `notes` and `summary` with `patient_erased = true`, keeping consultation history intact and event streams replayable.

### Read Freshness

10. `called_tickets` and `consultation_summaries` are inline projections updated in the same database transaction as the originating write command. Cross-context updates from `reception` (`patient_called.v1`, `patient_erased.v1`) are eventually consistent via NATS JetStream (target convergence < 5 seconds under normal load).
