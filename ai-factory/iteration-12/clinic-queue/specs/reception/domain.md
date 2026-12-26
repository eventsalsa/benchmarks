# Reception Bounded Context (`reception`)

Owns patient registration, daily FIFO clinic check-in queues, kiosk credential lifecycle, and GDPR patient erasure initiation.

## Business Rules

### Patients & GDPR Erasure

1. `RegisterPatient` creates a new `Patient` aggregate with a non-empty `full_name`, optional `email`, optional `phone`, and `registered_at`. Empty or whitespace-only `full_name` is rejected.
2. When `email` is provided, it must be unique across active (non-erased) patients, enforced atomically via a canonicalized nullable blind index (`email_bidx`). Duplicate active emails are rejected.
3. `RegisterPatient` creates the patient's erasable DEK (`scope: patient_pii`, `scope_id: patient_id`) inside the same write transaction. Re-registering an erased patient ID is rejected.
4. `full_name`, `email`, and `phone` are sensitive personal data encrypted at rest with the patient's erasable DEK and never logged in plaintext or emitted on cross-context contracts.
5. `ErasePatientPersonalData` is rejected when the patient does not exist. Repeating erasure on an already-erased patient is an idempotent no-op.
6. `ErasePatientPersonalData` emits `PatientPersonalDataErased` (containing only `patient_id` and `erased_at`), destroys the patient's `patient_pii` DEK (`DestroyKeys`), deletes the patient's encrypted snapshot, scrubs `full_name`/`email`/`phone` ciphertext and `email_bidx` to `NULL` in `patient_profiles`, and marks `erased = true` — all within the same database transaction.
7. Reading an erased patient returns redacted zero values for `full_name`, `email`, and `phone` with `erased = true`, keeping historical streams and projections replayable.

### Daily Clinic Queue

8. `ClinicQueue` aggregates are partitioned by `queue_date` (`YYYY-MM-DD`) and assign monotonically increasing `sequence_number` values starting at `1`.
9. `CheckInPatient` requires an existing, non-erased patient (verified inside the write transaction against `patient_profiles`). Unknown patients are rejected with "patient not found"; erased patients are rejected with "patient erased".
10. `CheckInPatient` accepts a `priority` tier of `routine`, `urgent`, or `emergency` (defaulting to `routine` when omitted on legacy `PatientCheckedIn v1` events upcasted to `v2`). Any other value is rejected with "invalid priority".
11. A patient may have at most one active (`waiting` or `called`) ticket on a given `queue_date`. Checking in a patient who already has an active ticket on that date is rejected.
12. `CallNextPatient` transitions the highest-priority `waiting` ticket (`emergency` before `urgent` before `routine`), breaking ties by lowest `sequence_number` (FIFO within each tier), to `called` and emits `PatientCalled`. Calling when no `waiting` ticket exists is rejected with "queue empty".
13. `CancelTicket` transitions a `waiting` or `called` ticket to `cancelled` and emits `TicketCancelled` with a non-empty `reason`. Unknown tickets are rejected with "ticket not found"; already-`cancelled` or `no_show` tickets are rejected with "ticket not cancellable".
14. `RecordNoShow` transitions a `called` ticket to `no_show` and emits `TicketNoShowRecorded`. Unknown tickets are rejected with "ticket not found"; tickets not in `called` state are rejected with "ticket not called".
15. `ClinicQueue` events, `queue_board`, and `clinician_queue_view` projections contain zero patient personal data (only opaque IDs, `sequence_number`, `priority`, status, reason, and timestamps), so GDPR erasure preserves complete queue history integrity.
16. `clinician_queue_view` exposes only currently `waiting` entries ordered by priority tier (`emergency`, `urgent`, `routine`) and ascending `sequence_number`, containing zero personal data (safe for active and erased patients alike).

### Kiosk Credentials

17. `IssueKioskCredential` requires an existing, non-erased patient and an `expires_at` timestamp strictly after `issued_at`. Only a cryptographic hash (`token_hash`) of the generated opaque token is persisted; the plaintext token is returned exactly once to the caller and never persisted or logged.
18. `VerifyKioskCredential` validates the presented token hash against `token_hash` using constant-time comparison and checks that the credential exists, is not revoked, and `verified_at < expires_at`. Failures are rejected with explicit sentinels ("credential not found", "credential invalid", "credential expired", "credential revoked").
19. `RevokeKioskCredential` transitions an active credential to `revoked`. Repeating revocation on an already-revoked credential is an idempotent no-op.
20. When `PatientPersonalDataErased` is emitted, `KioskErasurePolicy` dispatches `RevokeKioskCredential` for each active kiosk credential belonging to that patient.

### Read Freshness

21. `patient_profiles`, `queue_board`, `clinician_queue_view`, and `kiosk_credentials` are inline projections updated in the same database transaction as the originating write command (strong read-your-writes consistency).

### Published Integration Contracts

22. `PatientCalled` publishes `reception.integration.patient_called.v1` containing only `queue_date`, `ticket_id`, `patient_id`, and `called_at`.
23. `PatientPersonalDataErased` publishes `reception.integration.patient_erased.v1` containing only `patient_id` and `erased_at`.
