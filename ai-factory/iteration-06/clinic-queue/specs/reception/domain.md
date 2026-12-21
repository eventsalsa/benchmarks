# Reception Domain Specification

`reception` owns patient registration, GDPR patient erasure, clinic waiting-queue intake, calling waiting patients forward to consultation rooms, and reusable check-in kiosk operational tokens.

## Patient Registration Rules

1. `RegisterPatient` requires non-empty `patient_id`, `full_name`, `email`, and `phone`; otherwise it refuses with `"missing patient details"`.
2. Each `patient_id` may be registered at most once; attempting to register an already registered `patient_id` refuses with `"patient already registered"`.
3. Canonicalized patient `email` and `phone` values are unique across active patients; registering a duplicate email or phone refuses with `"duplicate patient contact"` inside the write transaction.
4. `PatientRegistered` records `full_name`, `email`, and `phone` as erasable sensitive PII encrypted under the subject DEK scoped to `patient_id`.
5. `patient_directory` updates synchronously within the `RegisterPatient` transaction so registered patients are immediately searchable by exact canonicalized email or phone and visible to check-in guards.
6. Attempting to register a `patient_id` whose encryption key has been permanently destroyed refuses with `"patient key destroyed"` and never resurrects a DEK.

## Patient Erasure Rules

1. `ErasePatient` requires a valid registered `patient_id`; attempting to erase an unknown patient refuses with `"patient not found"`.
2. Re-submitting `ErasePatient` for an already erased patient is an idempotent no-op emitting zero events.
3. Accepted erasure emits `PatientErased` containing only `patient_id` and `erased_at` (zero patient PII).
4. Within the `ErasePatient` transaction, `patient_directory` destroys the patient DEK with an erasure tombstone, deletes the patient snapshot, scrubs encrypted PII columns to `NULL`, sets `email_bidx` and `phone_bidx` to `NULL`, and records `erased_at`; keyring cache invalidation runs strictly post-commit.
5. After erasure, historical event replays redact `PatientRegistered` erasable PII fields to `""`, exact-match email/phone lookups return not found, and previously used email/phone values may be registered under a brand-new `patient_id`.

## Queue Check-In Rules

1. `CheckInPatient` requires non-empty `clinic_id`, `visit_id`, and `patient_id`; otherwise it refuses with `"invalid check-in"`.
2. `CheckInPatient` requires `patient_id` to exist in the same-transaction `patient_directory` lookup table; otherwise it refuses with `"unknown patient"`.
3. `CheckInPatient` refuses with `"patient erased"` when the patient record in `patient_directory` has been erased.
4. Re-submitting `CheckInPatient` with a `visit_id` that is already waiting or already called in that clinic queue is an idempotent no-op emitting zero events.
5. Accepted check-ins append `PatientCheckedIn` to the clinic's FIFO waiting list and update `queue_board` inline within the same transaction.

## Calling Next Patient Rules

1. `CallNextPatient` requires non-empty `clinic_id` and non-empty `room`; otherwise it refuses with `"invalid room"`.
2. When no waiting visits exist in the clinic queue, `CallNextPatient` refuses with `"queue is empty"`.
3. When waiting visits exist, `CallNextPatient` pops the earliest waiting visit (FIFO order), emits `PatientCalled` containing only opaque identifiers and room metadata (zero patient PII), and updates `queue_board` inline.
4. Committed `PatientCalled` events publish `reception.integration.patient_called.v1` asynchronously via `"PatientCalled Outbound ACL"`.

## Kiosk Operational Token Rules

1. `IssueKioskToken` requires a valid `kiosk_id` and non-empty trimmed `token_secret`; otherwise it refuses with `"invalid kiosk token"`.
2. `KioskTokenIssued` encrypts `token_secret` as a rotatable operational secret keyed by `kiosk_id`. Issuing a token for a new or revoked kiosk creates a fresh DEK; re-issuing for an active kiosk rotates the DEK version.
3. `RevokeKioskToken` refuses with `"kiosk session not found"` when the kiosk has never issued a token.
4. Re-submitting `RevokeKioskToken` for an already revoked kiosk is an idempotent no-op emitting zero events.
5. `kiosk_sessions` deletes the kiosk's DEK rows without writing an erasure tombstone inside the `RevokeKioskToken` transaction and invalidates the keyring cache post-commit, allowing the same `kiosk_id` to be re-issued later with a fresh DEK.
6. Decoding `KioskTokenIssued.token_secret` after its DEK has been deleted fails fast rather than redacting to `""`.

## Read Freshness SLAs

1. `patient_directory`, `queue_board`, and `kiosk_sessions` are inline projections and reflect committed writes immediately on subsequent reads.
