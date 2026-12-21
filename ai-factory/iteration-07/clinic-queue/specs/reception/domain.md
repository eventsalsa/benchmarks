# Reception Domain

Rules 1-25 are pure aggregate invariants verified 1:1 by `spectest` cases in the reception domain package. Rules 26-31 are persistence and adapter invariants verified by projection, persistence, and integration tests.

## Patient Registration

1. Registering a patient requires a non-empty trimmed patient identifier and a non-empty trimmed full name; patient identifier, full name, and contact phone are trimmed, and an empty contact phone is valid and persisted as SQL NULL in phone_bidx.
2. Registering an already active patient with identical full name and trimmed contact phone is an idempotent no-op that emits no events.
3. Registering an already active patient with different details is rejected as a duplicate registration.
4. Registering a patient whose privacy erasure was already recorded is rejected.
5. Updating a patient's contact phone requires a known active patient and a non-empty contact phone; the trimmed phone is emitted in PatientContactUpdated and replaces the stored contact phone.
6. Repeating the current contact phone is an idempotent no-op that emits no events.
7. Updating the contact phone of an unknown patient is rejected.
8. Updating the contact phone of an erased patient is rejected and surfaces key destruction for the patient scope.
9. Erasing a patient requires a known patient stream.
10. Erasing an already erased patient is an idempotent no-op that emits no events.
11. Erasing a patient emits a PII-free erasure event and clears PII from the in-memory patient state while preserving the erased flag.
12. Replaying patient history after erasure yields zero-redacted name and phone fields and an erased state.

## Queue Entry Lifecycle

13. Checking in requires non-empty entry_id and patient_id values; empty identifiers are rejected with ErrInvalidQueueEntry.
14. Checking in requires a priority of standard or urgent; valid priorities emit PatientCheckedIn with a trimmed visit reason.
15. Checking in an already checked-in entry with the same patient, priority, and visit reason is an idempotent no-op that emits no events.
16. Checking in an already checked-in entry with a different patient, priority, or visit reason is rejected as already checked in.
17. Calling the next patient requires a known queue entry and a non-empty trimmed room; an empty room is rejected with ErrInvalidRoom.
18. Calling an already called queue entry is an idempotent no-op that emits no events.
19. Calling a cancelled or no-show queue entry is rejected.
20. Cancelling a queue entry requires a known queue entry and a non-empty trimmed reason code; an empty reason code is rejected with ErrInvalidCancelReason.
21. Cancelling an already cancelled queue entry is an idempotent no-op that emits no events.
22. Cancelling a called or no-show queue entry is rejected.
23. Marking a queue entry no-show requires a known queue entry.
24. Marking an already no-show queue entry is an idempotent no-op that emits no events.
25. Marking a cancelled or called queue entry no-show is rejected.

## Persistence and Adapter Invariants

26. Contact phone numbers are unique among active patients through the phone_bidx HMAC blind index; registering or updating to a phone already used by another active patient is rejected with ErrPhoneAlreadyInUse and mapped to HTTP 409 Conflict without retrying, while an empty phone stores SQL NULL.
27. Checking in requires a known non-erased patient; key lookup uses GetActiveKey only and surfaces encryption key destruction for erased patients as HTTP 410 Gone, distinguishable from unknown patients returning HTTP 404 Not Found.
28. Erasing a patient destroys patient-scoped encryption keys with a tombstone, deletes the patient snapshot, scrubs patient_directory PII, sets phone_bidx to SQL NULL, publishes reception.integration.patient_erased.v1, and invalidates the caching keyring after commit.
29. Replaying persisted patient events through the patient_directory projection after erasure yields zero-redacted name and phone fields and a NULL phone_bidx, releasing the phone number for reuse.
30. A kiosk intake token uses the reusable non-tombstoned kiosk_token key scope and can be issued, rotated, revoked, and re-issued under the same kiosk identifier.
31. Revoking a kiosk token deletes its key rows without creating an erasure tombstone and removes its stored token row.
