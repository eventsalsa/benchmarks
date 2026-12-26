# Patient GDPR Erasure Journey

Coordinates GDPR right-to-erasure across `reception` and `consultations` without breaking queue or consultation history integrity.

## Cross-Context Notes

1. `reception.ErasePatientPersonalData` atomically destroys the patient's `patient_pii` DEK, scrubs `patient_profiles` PII and `email_bidx`, and emits `PatientPersonalDataErased`.
2. Within `reception`, `KioskErasurePolicy` revokes any active kiosk credentials for the patient.
3. Across contexts, `reception.integration.patient_erased.v1` (zero PII) is delivered via NATS JetStream to `consultations`, where `PatientErasurePolicy` dispatches `EraseConsultationPatientData` for each consultation belonging to the patient (target convergence < 5s).
4. Queue history (`queue_board`) and non-PII consultation metadata (`consultation_summaries`: status, `outcome_code`, timestamps, opaque IDs) remain intact. Reading erased personal data fields (`full_name`, `email`, `phone`, `notes`, `summary`) returns redacted zero values.
