# Consultation Domain

Rules 1-29 are pure aggregate invariants verified 1:1 by `spectest` cases in the consultation domain package. Rules 30-35 are persistence and adapter invariants verified by persistence, query, and integration tests.

## Consultation Lifecycle

1. Opening a consultation requires non-empty trimmed consultation, entry, patient, and room identifiers.
2. Opening an already opened consultation is an idempotent no-op that emits no events.
3. Opening emits ConsultationOpened with trimmed identifiers.
4. Starting a consultation requires a known consultation and non-empty trimmed clinician identifier and billing reference; missing details are rejected with ErrInvalidBillingReference.
5. Starting an already started consultation is an idempotent no-op that emits no events.
6. Starting a completed consultation is rejected with ErrConsultationCompleted.
7. Starting a redacted consultation is rejected with ErrConsultationRedacted.
8. Starting a consultation emits ConsultationStarted with trimmed clinician identifier and billing reference.
9. Recording a clinical note requires a known consultation and non-empty trimmed note identifier and note text.
10. Recording a clinical note for an erased or redacted patient is rejected with ErrPatientErased.
11. Recording a note whose note identifier was already recorded on the consultation is an idempotent no-op that emits no events.
12. Recording a clinical note emits ClinicalNoteRecorded with trimmed note fields.
13. Completing a consultation requires a known consultation and a non-empty trimmed outcome.
14. Completing an already completed consultation is an idempotent no-op that emits no events.
15. Completing a redacted consultation is rejected with ErrConsultationRedacted.
16. Completing a consultation emits ConsultationCompleted with a trimmed outcome.
17. Redacting a consultation for an erased patient emits a PII-free ConsultationPatientErased event and flags the state as redacted with the erasure timestamp.
18. Redacting an already redacted consultation is an idempotent no-op that emits no events.
19. Redacting an unknown consultation is rejected with ErrUnknownConsultation.
20. Replaying consultation history after patient erasure yields zero-redacted note text while rotatable billing references remain decryptable by their recorded key version.

## Follow-Up Scheduling

21. Scheduling a follow-up requires non-empty trimmed follow-up, consultation, patient, and instructions fields and a scheduled_for time after scheduled_at; otherwise it is rejected with ErrInvalidFollowUpSchedule.
22. Scheduling an already scheduled follow-up with matching consultation, patient, scheduled_for, and instructions is an idempotent no-op that emits no events.
23. Scheduling an already scheduled follow-up with mismatched fields is rejected with ErrFollowUpAlreadyScheduled.
24. Scheduling a cancelled follow-up is rejected with ErrFollowUpCancelled.
25. Scheduling a follow-up emits FollowUpScheduled with trimmed fields.
26. Cancelling an unknown follow-up is rejected with ErrUnknownFollowUp.
27. Cancelling an already cancelled follow-up is an idempotent no-op that emits no events.
28. Cancelling a follow-up requires a non-empty trimmed reason code; otherwise it is rejected with ErrInvalidFollowUpCancellation.
29. Cancelling a follow-up emits FollowUpCancelled with the follow-up patient, trimmed reason code, and cancellation timestamp.

## Persistence and Adapter Invariants

30. Opening a consultation creates the rotatable consultation data encryption key; starting encrypts the billing reference under the active rotatable consultation key; rotation uses RotateKey and keeps historical ciphertext decryptable.
31. Recording a clinical note uses GetActiveKey only on the shared patient data encryption key and surfaces key destruction as HTTP 410 Gone for erased patients.
32. Redacting a consultation purges the consultation snapshot, flags the consultation summary as redacted, invalidates the caching keyring after commit, and keeps redaction terminal so later updates cannot overwrite the redacted status or repopulate billing_ref_ciphertext.
33. Consultation summary queries read and decrypt the billing reference inside an explicit read transaction and skip decryption for redacted summaries.
34. Scheduling a follow-up encrypts instructions with the shared patient data encryption key via GetActiveKey only and never CreateKey; an erased or tombstoned patient surfaces encryption.ErrKeyDestroyed as HTTP 410 Gone while an unknown patient surfaces encryption.ErrKeyNotFound as HTTP 404 Not Found, emitting zero events and zero follow-up schedule rows on failure.
35. The follow-up schedule inline projection stores instructions ciphertext without decrypting and guards updates by version; FollowUp snapshots use a snapshot.Codec wire DTO that preserves non-PII metadata and zero-redacts instructions after patient erasure, and GetFollowUp decrypts instructions inside an explicit read transaction with a stack-scoped session cache, zero-redacting instructions and flagging patient_erased when the patient key is missing or destroyed.
