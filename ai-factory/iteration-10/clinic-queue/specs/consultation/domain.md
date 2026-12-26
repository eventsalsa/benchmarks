# Consultation Domain Specification

The `consultation` bounded context owns clinical consultation records for called queue entries and enforces downstream GDPR erasure of patient clinical data.

## Consultation Rules

1. `OpenConsultation` is a policy-only command triggered by `reception.integration.patient_called.v1` after the Inbound ACL verifies the transit `SealedPayload` algorithm allowlist, recomputes AAD, and decrypts `triage_reason`.
2. `OpenConsultation` creates the patient's erasable subject DEK inside `consultation` if not already present, or rejects with a patient-erased error if the patient's erasure tombstone already exists.
3. `OpenConsultation` rejects invalid identifiers or an empty `room`, and treats duplicate delivery for an already-opened `consultation_id` as an idempotent no-op.
4. `triage_reason`, `clinical_notes`, and `diagnosis_summary` are erasable sensitive fields encrypted under the referenced `patient_id` subject DEK in `consultation`.
5. `RecordConsultation` requires an existing `open` consultation, a non-empty `clinician_id`, non-empty `clinical_notes`, and non-empty `diagnosis_summary`; otherwise it is rejected.
6. `RecordConsultation` rejects writes if the patient has been erased (tombstone present or consultation in `erased` state) or if the consultation has already been recorded.
7. `ConsultationRecorded` publishes `consultation.integration.consultation_recorded.v1` containing only `consultation_id`, `entry_id`, `patient_id`, `clinician_id`, and `recorded_at` with no clinical notes or patient PII.
8. `PatientErasedPolicy` consumes `reception.integration.patient_erased.v1`, first dispatches internal key destruction (`DestroyPatientKeyV1`) under a per-patient advisory lock so no concurrent `OpenConsultation` can commit afterward (and zero-consultation patients still receive a tombstone), and then dispatches `EraseConsultationData` independently for each remaining non-erased consultation belonging to the erased `patient_id`.
9. `EraseConsultationData` rejects unknown consultations and is an idempotent no-op when already erased.
10. When `ConsultationDataErased` commits, the patient's subject DEK in `consultation` is permanently destroyed with an erasure tombstone, the `Consultation` snapshot is deleted, and `consultation_records` scrubs all encrypted fields (`triage_reason`, `clinical_notes`, `diagnosis_summary`) to `NULL` in the same transaction.
11. After erasure, historical reads and stream replays of erasable consultation fields decode to empty strings without failing.
12. `consultation_records` is an inline read model updated synchronously in the same transaction as each `Consultation` mutation; read freshness is immediate (read-your-writes).
