# Consultations Domain Rules

## Ubiquitous Language

- **Consultation**: A clinical visit record linked to one `queue_entry_id` and opaque `patient_id`, progressing through `awaiting_start`, `in_progress`, and `completed`.
- **PatientPrivacyRecord**: A per-patient privacy marker (`patient_id`) recording whether GDPR erasure has been executed in `consultations`, decoupling subject erasure from individual consultation lifecycles.
- **Outcome**: A structured non-PII `outcome_code` paired with an optional encrypted `outcome_summary`.
- **Non-goals**: Electronic prescriptions, diagnostic coding catalogs, billing, and clinician shift rostering are out of scope for Release 1.

## Business Rules

1. `PrepareConsultation` reacts to `reception.integration.patient_called.v2` (and legacy `reception.integration.patient_called.v1` for in-flight backward compatibility) and creates a consultation in `awaiting_start` keyed uniquely by `queue_entry_id`, storing `triage_priority` (`normal`, `urgent`, or `emergency` from `v2`; `null`/omitted on legacy `v1` records). Duplicate deliveries for the same `queue_entry_id` are idempotent no-ops.
2. If a patient's `PatientPrivacyRecord` is already erased when `PrepareConsultation` executes, the consultation record is still created for queue/audit integrity with zero personal data and no active encryption key created.
3. `StartConsultation` transitions a consultation strictly from `awaiting_start` to `in_progress`, recording the authenticated `clinician_id` and `started_at`. Any other status rejects with `consultation not awaiting start`.
4. `RecordConsultationNote` requires the consultation to be `in_progress` (`consultation not in progress`), the patient not to be erased (`patient personal data erased`), and non-empty `note_text`. Notes are classified `@encrypt(erasable, by: patient_id)`.
5. `RecordConsultationOutcome` requires the consultation to be `in_progress` (`consultation not in progress`), the patient not to be erased (`patient personal data erased`), and `outcome_code` in `{resolved, follow_up_required, referred, left_before_completion}` (`invalid outcome code`). `outcome_summary` is optional and classified `@encrypt(erasable, by: patient_id)`.
6. Recording a new outcome while `in_progress` updates the current outcome selection for completion while retaining the historical record until erasure.
7. `CompleteConsultation` requires the consultation to be `in_progress` (`consultation not in progress`) and to have an `outcome_code` already recorded (`outcome required before completion`). When the current `outcome_code` is `referred`, `referral_specialty` is required and must be in `{cardiology, orthopedics, neurology, dermatology, pediatrics, psychiatry, general_surgery, other}` (`invalid referral details`); `referral_notes` is optional, classified `@encrypt(erasable, by: patient_id)`, and rejected if the patient's personal data is erased (`patient personal data erased`). When the current `outcome_code` is not `referred`, supplying `referral_specialty` or `referral_notes` rejects with `invalid referral details`. It transitions the consultation to `completed` (emitting `ConsultationCompleted v2` and, when referred, `ReferralRequested v1` publishing `consultations.integration.referral_requested.v1` with zero PII — never `referral_notes`), after which further notes, outcomes, or completion calls are rejected.
8. `EraseConsultationPatientData` reacts to `reception.integration.patient_erased.v1` and is idempotent (re-delivery for an already erased `patient_id` is a zero-event no-op). It creates or marks the `PatientPrivacyRecord` as erased even if the patient has zero consultations yet, destroys the patient's encryption key in `consultations`, and scrubs encrypted `note_text`, `outcome_summary`, and `referral_notes` values while preserving `consultation_id`, `queue_entry_id`, `patient_id`, `clinician_id`, `triage_priority`, `status`, `outcome_code`, `referral_specialty`, and all timestamps.
9. Existing Release 1 consultations created before `triage_priority`, `referral_specialty`, and `referral_notes` existed continue to load, display (`null`/omitted for new optional fields), and support GDPR erasure seamlessly.

## Context Boundaries

- Owns consultation lifecycle, triage tier snapshot on consultation summaries, encrypted clinical notes/summaries/referral notes, specialist referral publication, and consultation-side GDPR erasure.
- Never accesses `reception` database tables or APIs directly; reacts strictly to `reception.integration.patient_called.v2`, legacy `reception.integration.patient_called.v1`, and `reception.integration.patient_erased.v1`, and publishes `consultations.integration.referral_requested.v1`.

## Read Consumers & SLAs

1. `consultation_summaries` (`inline`): immediately consistent after consultation commands and erasure. Returns `consultation_id`, `queue_entry_id`, `patient_id`, `triage_priority` (when known; null/omitted on legacy Release 1 records), `status`, `clinician_id`, `outcome_code`, `outcome_summary` (decrypted when active, null/omitted with `personal_data_erased: true` after erasure), `referral_specialty` (when referred), `referral_notes` (decrypted when active, null/omitted with `personal_data_erased: true` after erasure), and timestamps.
2. `consultation_notes` (`inline`): immediately consistent ordered timeline of notes for a consultation. Returns decrypted `note_text` for active patients and redacted entries (`redacted: true`, `note_text` omitted/null) after erasure.
