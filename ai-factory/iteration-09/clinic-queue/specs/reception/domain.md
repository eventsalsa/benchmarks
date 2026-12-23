# Reception Domain

Reception owns patient registration, the clinic queue, and kiosk credentials. Infrastructure choices are described in [infra.md](infra.md) and the shared [infrastructure specification](../infra.md).

## Patient registration

1. `RegisterPatient` creates a `Patient` aggregate for a non-empty `patient_id` and emits `PatientRegistered` carrying `patient_id`, `full_name`, `date_of_birth`, `email`, `phone`, and `registered_at`.
2. `RegisterPatient` is refused with `ErrPatientAlreadyExists` when the patient already has a `PatientRegistered` or `PatientErased` fact.
3. `RegisterPatient` is refused with `ErrInvalidPatientProfile` when `patient_id`, `full_name`, `email`, or `phone` is empty after trimming whitespace, when `email` does not contain a local part, `@`, and a domain part, when `email` contains whitespace, or when `date_of_birth` is not a valid `YYYY-MM-DD` date on or before the `registered_at` date.
4. `RegisterPatient` is refused with `ErrDuplicatePatientEmail` when another non-erased patient has the same canonical email, where canonicalization trims surrounding whitespace and lowercases the address.
5. The personal fields `full_name`, `date_of_birth`, `email`, and `phone` are subject-scoped erasable-encrypted fields bound to the patient subject; plaintext exists only inside domain values and is never persisted in read models.
6. `ErasePatient` is refused with `ErrPatientNotFound` when the patient has no recorded facts.
7. `ErasePatient` on an already-erased patient is an idempotent no-op that emits no event and publishes no contract.
8. `ErasePatient` on an active patient emits `PatientErased`, transitions the patient to erased state, destroys the patient encryption subject key in the same transaction, and clears the email blind index; subsequent reads return redacted zero values for personal fields.
9. A patient's `registered_at` and `erased_at` are caller-supplied timestamps; `ErasePatient` is refused with `ErrInvalidEraseTimestamp` when `erased_at` is zero and accepts any non-zero timestamp.

## Queue entries

10. `CheckInPatient` creates a `QueueEntry` in `Waiting` state and emits `PatientCheckedIn` carrying `queue_entry_id`, `patient_id`, `location_id`, `ticket_number`, and `checked_in_at`.
11. `CheckInPatient` is refused with `ErrQueueEntryAlreadyExists` when that queue entry already has recorded facts.
12. `CheckInPatient` is refused with `ErrInvalidQueueEntry` when `queue_entry_id`, `patient_id`, or `location_id` is empty after trimming, or when `ticket_number` is not positive.
13. `CheckInPatient` is refused with `ErrPatientUnavailable` when the patient has no recorded facts or is erased.
14. `CheckInPatient` is refused with `ErrDuplicateActiveTicket` when another non-terminal queue entry in the same location already holds the same `ticket_number`.
15. `CallPatient` on a missing queue entry is refused with `ErrQueueEntryNotFound`; on an entry not in `Waiting` state it is refused with `ErrQueueEntryNotWaiting`; on a `Waiting` entry it emits `PatientCalled` v2 carrying `queue_entry_id`, `patient_id`, `called_at`, and canonical `priority`, and moves the entry to `Called` state recording that priority. Priority is either omitted or trimmed and lowercased to one of `routine`, `urgent`, or `emergency`; an omitted or empty priority defaults to `routine`, and any other value is refused with `ErrInvalidQueuePriority`.
16. `CancelQueueEntry` on a missing queue entry is refused with `ErrQueueEntryNotFound`; on a terminal (`Cancelled` or `NoShow`) entry it is refused with `ErrQueueEntryTerminal`; on a `Waiting` or `Called` entry it emits `QueueEntryCancelled` and moves the entry to terminal `Cancelled` state.
17. `MarkQueueEntryNoShow` on a missing queue entry is refused with `ErrQueueEntryNotFound`; on an entry not in `Called` state it is refused with `ErrQueueEntryNotCalled`; on a `Called` entry it emits `QueueEntryMarkedNoShow` and moves the entry to terminal `NoShow` state.
18. A queue entry is active while in `Waiting` or `Called` state and terminal once `Cancelled` or `NoShow`; terminal entries never transition again.

## Kiosk credentials

19. `IssueKioskCredential` creates a `KioskCredential` with `credential_id`, `kiosk_id`, `location_id`, a one-way `secret_hash`, `key_version` equal to `1`, and `issued_at`, and emits `KioskCredentialIssued`.
20. `IssueKioskCredential` is refused with `ErrKioskCredentialAlreadyExists` when the credential already has recorded facts, and with `ErrInvalidKioskCredential` when `credential_id`, `kiosk_id`, `location_id`, or `secret_hash` is empty after trimming or when `key_version` is not `1`.
21. `RotateKioskCredential` is refused with `ErrKioskCredentialNotFound` when the credential has no recorded facts.
22. `RotateKioskCredential` is refused with `ErrInvalidKioskCredential` when `secret_hash` is empty after trimming.
23. `RotateKioskCredential` on an existing credential replaces `secret_hash`, increments `key_version` by one, and emits `KioskCredentialRotated`; the previous secret no longer authenticates after the rotation commits.
24. Raw kiosk secrets never enter the domain, events, or persisted storage; only the one-way `secret_hash` is stored and emitted.

## Visibility and erasure projections

25. `patient_directory` is updated inline in the same transaction as `PatientRegistered` and `PatientErased`; it retains only `patient_id`, patient status, and a nullable email blind index that is cleared on erasure.
26. `queue_board` is updated inline in the same transaction as each queue entry event and contains only opaque identifiers, location, ticket number, status, called priority, and timestamps; the priority defaults to `routine` for entries that have not been called.
27. `kiosk_credentials` is updated inline in the same transaction as each credential event and exposes metadata plus `secret_hash` for edge authentication only.
28. All write-triggered read model updates are visible immediately after commit; there is no asynchronous read model lag for reception queries.

## Event evolution

29. Committed `PatientCalled` v1 events remain immutable and readable; decoding upcasts every stored v1 event to v2 with priority `routine`, so historical queue entries load, project, and list with sensible priority data while all new calls emit v2.
