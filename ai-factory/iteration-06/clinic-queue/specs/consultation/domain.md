# Consultation Domain Specification

`consultation` opens patient consultations in response to called queue visits and records encrypted clinical notes linked to the patient's erasure scope.

## Consultation Opening Rules

1. `PatientCalledPolicy` translates incoming `reception.integration.patient_called.v1` contracts via `"PatientCalled Inbound ACL"` and dispatches `OpenConsultation` using `visit_id` as the deterministic `consultation_id`.
2. `OpenConsultation` emits `ConsultationOpened` when the consultation does not yet exist.
3. Re-delivering `OpenConsultation` for an already opened `consultation_id` is an idempotent no-op emitting zero events.

## Clinical Notes Rules

1. `RecordClinicalNotes` requires the consultation to have been opened previously; otherwise it refuses with `"consultation not found"`.
2. `RecordClinicalNotes` requires non-empty trimmed `notes`; otherwise it refuses with `"missing clinical notes"`.
3. `ClinicalNotesRecorded` encrypts `notes` as erasable PII keyed by `patient_id` (using the patient's existing DEK without creating keys in `consultation`).
4. Writing `RecordClinicalNotes` for a patient whose DEK has been destroyed refuses with `"patient key destroyed"` and never resurrects a DEK.
5. After patient erasure, historical event replays and consultation reads redact `notes` cleanly to `""` while preserving non-PII routing fields.
6. `consultation_summaries` updates synchronously within the command transaction so opened consultations and recorded clinical notes are immediately readable.

## Read Freshness SLAs

1. `consultation_summaries` is an inline projection and reflects committed writes immediately on subsequent reads.
2. Async propagation from `reception.CallNextPatient` to `consultation.ConsultationOpened` completes within the monolith broker delivery SLA (target < 5 seconds).
