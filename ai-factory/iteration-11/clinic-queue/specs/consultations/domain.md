# Consultations Domain Rules

The `consultations` bounded context owns clinical consultation lifecycle management, encrypted clinical notes, outcomes, and downstream GDPR erasure of consultation personal data.

## Consultation Preparation & Start

1. When `reception` publishes `reception.integration.patient_called.v1`, `PatientCalledPolicy` dispatches `PrepareConsultation` to create a `Consultation` in status `prepared` linked to `entry_id`, `patient_id`, and `room`.
2. Duplicate `PrepareConsultation` calls for the same `entry_id` are idempotent no-ops.
3. A `Clinician` starts a `prepared` consultation via `StartConsultation` with a non-empty `clinician_id`, transitioning it to `in_progress`.
4. Starting a consultation that is not `prepared` is rejected.

## Clinical Notes & Outcomes

5. A `Clinician` records consultation notes and an optional outcome on an `in_progress` consultation via `RecordConsultationNotes`.
6. Consultation `notes` are encrypted at rest under the patient's shared subject-scoped erasable DEK (`by: patient_id`).
7. Recording notes on a consultation whose status is not `in_progress` is rejected.
8. Recording notes for a patient whose DEK has been destroyed (GDPR erased) is permanently rejected.

## Completion

9. A `Clinician` completes an `in_progress` consultation via `CompleteConsultation` with a non-empty `outcome`, transitioning it to `completed`.
10. Completing a consultation without an outcome or when not `in_progress` is rejected.
11. Completing a consultation publishes the PII-free `consultations.integration.consultation_completed.v1` contract so `reception` completes the linked queue entry.

## GDPR Erasure

12. When `reception` publishes `reception.integration.patient_erased.v1`, `PatientErasedPolicy` resolves every consultation belonging to `patient_id` via `patient_consultation_index` and dispatches `EraseConsultationPatientData` for each one.
13. Erasing an already erased consultation is an idempotent no-op.
14. In the same database transaction as `ConsultationPatientDataErased`, `consultations` deletes the consultation snapshot containing encrypted notes and scrubs live notes columns in `consultations.consultations_summary`.
15. Consultation history integrity is preserved after erasure: `consultation_id`, `entry_id`, `patient_id`, `room`, `clinician_id`, `outcome`, status, and lifecycle timestamps remain readable while encrypted `notes` decode to empty redacted strings.

## Read Freshness

16. `consultations_summary` and `patient_consultation_index` projections are updated inline in the write transaction, guaranteeing read-your-writes consistency immediately after command commit.
