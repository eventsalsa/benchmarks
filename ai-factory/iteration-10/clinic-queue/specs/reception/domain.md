# Reception Domain Specification

The `reception` bounded context owns patient registration, queue check-in and progression, kiosk credential lifecycle, and patient GDPR erasure initiation.

## Patient Rules

1. `RegisterPatient` requires a non-empty `full_name`, a valid `email` containing `@`, a non-empty `phone`, and a non-empty `date_of_birth`; otherwise it is rejected with an invalid patient details error.
2. `RegisterPatient` rejects duplicate registrations for the same `patient_id` and rejects duplicate canonicalized emails (trimmed and lowercased) via the `patient_directory` blind index constraint.
3. `RegisterPatient` rejects writes for a previously erased `patient_id` with a patient-erased error; destroyed patient encryption keys are never recreated.
4. `full_name`, `email`, `phone`, and `date_of_birth` are erasable sensitive patient fields encrypted under the patient's own subject DEK (`patient_id`).
5. `ErasePatient` rejects unknown patients that were never registered.
6. `ErasePatient` is an idempotent no-op when the patient has already been erased.
7. When `PatientErased` commits, the patient's subject DEK is permanently destroyed with an erasure tombstone, the `Patient` snapshot is deleted, and `patient_directory` scrubs all encrypted fields and the email blind index to `NULL` in the same transaction.
8. After erasure, historical reads and stream replays of erasable patient fields decode to empty strings without failing.
9. `PatientErased` publishes `reception.integration.patient_erased.v1` containing only opaque `patient_id`, `reason`, and `erased_at` with no PII.

## Queue Rules

10. `CheckInPatient` requires a non-empty `patient_id`, `queue_number`, and `triage_reason`, and a `priority` of either `normal` or `urgent`; otherwise it is rejected.
11. `CheckInPatient` rejects check-ins for an unknown or erased patient and serializes against concurrent `ErasePatient` on the patient record inside the write transaction.
12. `CheckInPatient` is rejected if the `entry_id` has already been checked in.
13. `triage_reason` is an erasable sensitive field encrypted under the referenced `patient_id` subject DEK.
14. Both `ReceptionStaff` and authenticated `KioskDevice` actors may dispatch `CheckInPatient`.
15. `CallPatient` requires a non-empty `room` and transitions a `QueueEntry` only from `waiting` to `called`; calling from any other state is rejected.
16. `PatientCalled` is evolved from frozen `v1` to `v2` by adding `priority` (`normal` | `urgent`) carried forward from the queue entry; historical `PatientCalled v1` events remain immutable and upcast deterministically to `v2` with default `priority: "normal"` after field decryption. `PatientCalled` is self-contained and carries `triage_reason` and `priority` so the outbound ACL can publish without querying read models.
17. `reception.integration.patient_called.v1` seals sensitive `triage_reason` inside a stateless transit `SealedPayload` while keeping `entry_id`, `patient_id`, `room`, and `called_at` readable for routing.
18. `CancelQueueEntry` transitions a `QueueEntry` from `waiting` or `called` to `cancelled`; cancelling a `cancelled`, `no_show`, or `completed` entry is rejected.
19. `MarkNoShow` transitions a `QueueEntry` only from `called` to `no_show`; marking no-show from any other state is rejected.
20. `CompleteQueueEntry` is a policy-only command triggered by `consultation.integration.consultation_recorded.v1`; it transitions a `QueueEntry` from `called` to `completed` and treats a repeat delivery with the same `consultation_id` as an idempotent no-op.
21. `queue_board` is an inline read model updated synchronously in the same transaction as each `QueueEntry` mutation; read freshness is immediate (read-your-writes).

## Kiosk Credential Rules

22. `IssueKioskCredential` requires a non-empty `kiosk_label` and non-empty `secret_material`; duplicate issuance for the same `credential_id` is rejected.
23. `secret_material` is a rotatable confidential field encrypted under a versioned DEK scoped to `credential_id`.
24. `RotateKioskCredential` requires an existing, non-revoked credential and non-empty `secret_material`; it atomically revokes the prior DEK version, activates the next `key_version`, and updates the blind index used to authenticate kiosk requests.
25. `RevokeKioskCredential` requires an existing credential and rejects already-revoked credentials; revoked credentials cannot authenticate `KioskDevice` check-ins.
26. `kiosk_credentials` is an inline read model updated synchronously in the same transaction as each credential mutation; read freshness is immediate (read-your-writes).
27. Missing or unreadable rotatable credential keys fail fast and are never redacted to empty strings.

## Follow-Up Scheduling Rules

28. `ScheduleFollowUp` requires a non-empty `follow_up_id`, `patient_id`, non-empty `reason`, and a non-zero `scheduled_for` timestamp; otherwise it is rejected with an invalid follow-up error.
29. `ScheduleFollowUp` rejects duplicate scheduling for the same `follow_up_id`.
30. `ScheduleFollowUp` locks `patient_directory FOR UPDATE`, rejects unknown patients (`patient not found`) and erased patients (`patient erased`), and never calls `CreateKey` — so erased or deleted patients can never be recreated or scheduled for follow-ups.
31. `FollowUpScheduled.reason` is an erasable sensitive field encrypted under the referenced `patient_id` subject DEK; after GDPR erasure, historical replays and reads decode `reason` to `""` without failing.
32. `CancelFollowUp` requires an existing `scheduled` follow-up and transitions it to `cancelled`; cancelling an unknown or already-cancelled follow-up is rejected.
33. `follow_ups` is an inline read model updated synchronously in the same transaction as each `FollowUp` mutation; read freshness is immediate (read-your-writes).
