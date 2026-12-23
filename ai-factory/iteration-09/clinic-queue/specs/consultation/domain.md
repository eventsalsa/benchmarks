# Consultation Domain

Consultation owns local patient profiles synchronized from reception and clinician consultation records. Infrastructure choices are described in [infra.md](infra.md) and the shared [infrastructure specification](../infra.md).

## Consultation patients

1. `RegisterConsultationPatient` creates a `ConsultationPatient` aggregate for a `patient_id` not previously seen and emits `ConsultationPatientRegistered` carrying `patient_id`, `full_name`, `date_of_birth`, `email`, `phone`, and `synced_at`.
2. `RegisterConsultationPatient` on an already registered consultation patient is an idempotent no-op that emits no event.
3. `RegisterConsultationPatient` is refused with `ErrConsultationPatientErased` when the patient has already been erased; a later registration contract never resurrects an erased profile.
4. `RegisterConsultationPatient` and `EraseConsultationPatient` are refused with `ErrInvalidConsultationPatient` when `patient_id` is empty after trimming.
5. The personal fields `full_name`, `date_of_birth`, `email`, and `phone` are subject-scoped erasable-encrypted fields bound to the consultation patient subject identified by `patient_id`.
6. `EraseConsultationPatient` on a patient with no recorded facts emits `ConsultationPatientErased` and records an erased tombstone without creating a profile, so an erasure notice that arrives before registration cannot be undone by a later registration.
7. `EraseConsultationPatient` on an already-erased consultation patient is an idempotent no-op that emits no event.
8. `EraseConsultationPatient` emits `ConsultationPatientErased`, transitions the profile to erased state (or records the erased tombstone for an unseen patient), destroys the consultation patient subject key in the same transaction while recording an encryption tombstone even when no key exists yet, crypto-shreds the encrypted profile and clinical ciphertext by making the subject key unrecoverable, and removes that patient's consultation summaries and follow-up schedule entries.
9. After erasure, consultation profile and consultation detail reads return redacted zero values for personal and clinical fields; consultation detail reads include `status = "erased"` and return `status = "recorded"` while the consultation patient is registered.

## Consultations

10. `RecordConsultation` creates a `Consultation` aggregate and emits `ConsultationRecorded` carrying `consultation_id`, `patient_id`, `clinician_id`, `notes`, `diagnosis`, and `recorded_at`.
11. `RecordConsultation` is refused with `ErrConsultationAlreadyExists` when that consultation already has recorded facts.
12. `RecordConsultation` is refused with `ErrInvalidConsultation` when `consultation_id`, `patient_id`, or `clinician_id` is empty after trimming, when `notes` or `diagnosis` is empty after trimming, or when `recorded_at` is zero.
13. `RecordConsultation` is refused with `ErrConsultationPatientNotFound` when the consultation patient has no recorded facts.
14. `RecordConsultation` is refused with `ErrConsultationPatientErased` when the consultation patient is erased.
15. The `notes` and `diagnosis` fields are subject-scoped erasable-encrypted fields whose encryption subject is the `patient_id` field, so all consultations of a patient share that patient's consultation key.
16. A failed write for an erased patient never creates a replacement encryption key; key destruction is permanent.

## Follow-up scheduling

17. `ScheduleFollowUp` creates a `FollowUp` aggregate for the supplied `follow_up_id` and emits `FollowUpScheduled` carrying `follow_up_id`, `patient_id`, `clinician_id`, `scheduled_for`, and `scheduled_at`.
18. `ScheduleFollowUp` is refused with `ErrInvalidFollowUp` when `follow_up_id`, `patient_id`, or `clinician_id` is empty after trimming, when `scheduled_at` is zero, or when `scheduled_for` is zero or not strictly after `scheduled_at`.
19. `ScheduleFollowUp` is refused with `ErrFollowUpAlreadyExists` when that follow-up already has recorded facts.
20. `ScheduleFollowUp` is refused with `ErrConsultationPatientNotFound` when the consultation patient directory has no row for the patient, and with `ErrConsultationPatientErased` when the patient is erased; scheduling references the existing patient only and never creates or resurrects a `ConsultationPatient` aggregate, personal fields, encryption key, or directory row.

## Read models

21. `consultation_patient_directory` is updated inline in the same transaction as `ConsultationPatientRegistered` and `ConsultationPatientErased`, retains only `patient_id` and status, and is cleared of personal data on erasure.
22. `consultation_summaries` is updated inline in the same transaction as `ConsultationRecorded` and contains only `consultation_id`, `patient_id`, `clinician_id`, and `recorded_at`; `ConsultationPatientErased` deletes all summaries for that patient in the same transaction.
23. `follow_up_schedule` is updated inline in the same transaction as `FollowUpScheduled` and contains only `follow_up_id`, `patient_id`, `clinician_id`, `scheduled_for`, and `scheduled_at`; `ConsultationPatientErased` deletes all follow-up entries for that patient in the same transaction.
24. All write-triggered read model updates are visible immediately after commit; there is no asynchronous read model lag for consultation queries.

## Contract translation

25. `RegisterConsultationPatient` receives personal fields only from the decrypted `PatientProfile` sealed payload of `reception.integration.patient_registered.v1`; the outer contract carries only `patient_id`, the sealed payload, and `registered_at`.
26. `EraseConsultationPatient` is triggered by `reception.integration.patient_erased.v1`, which carries only `patient_id` and `erased_at`.
