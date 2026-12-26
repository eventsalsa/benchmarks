# Reception Domain Rules

The `reception` bounded context owns patient registration, kiosk self-service credentials, the clinic waiting queue, and authoritative patient GDPR erasure.

## Patient Registration

1. A `Receptionist` registers a patient with a non-empty full name, valid email address, non-empty phone number, and date of birth in `YYYY-MM-DD` format.
2. Email addresses are canonicalized (`trim` + `lowercase`) and enforced as unique across active (non-erased) patients via a nullable `UNIQUE` blind index.
3. Sensitive patient personal fields (`full_name`, `email`, `phone`, `date_of_birth`) are stored encrypted under a subject-scoped erasable DEK owned by `patient_id`.
4. Re-submitting registration with an already registered active email is rejected.

## Kiosk Credentials

5. A `Receptionist` issues a kiosk credential for an active, non-erased patient with a positive expiration window (default 24 hours).
6. Only a SHA-256 hash of the opaque kiosk credential token is persisted; the plaintext secret is returned once at issuance and never logged or stored.
7. A `Kiosk` verifies a credential by matching the token hash against an active, non-revoked, unexpired credential belonging to a non-erased patient.
8. A `Receptionist` can revoke an issued credential; revoking an already revoked credential is an idempotent no-op.
9. Issuing or verifying a kiosk credential for an erased patient is rejected.

## Queue Management

10. A `Receptionist` or authenticated `Kiosk` checks an active, non-erased patient into the waiting queue with an optional `reason_for_visit` (encrypted under the patient's erasable DEK) and assigns a monotonically increasing `ticket_number`.
11. A patient may have at most one active queue entry (status `waiting` or `called`) at any time.
12. A `Receptionist` calls a `waiting` queue entry into a non-empty `room`, transitioning it to `called` and publishing the PII-free `reception.integration.patient_called.v1` contract.
13. Calling a queue entry that is not `waiting` is rejected.
14. A `Receptionist` cancels a `waiting` or `called` queue entry with a reason code/note (non-PII), transitioning it to `cancelled`.
15. A `Receptionist` marks a `called` queue entry as `no_show`. Marking a `waiting`, `cancelled`, or `completed` entry as `no_show` is rejected.
16. When `consultations` publishes `consultations.integration.consultation_completed.v1`, `ConsultationCompletedPolicy` dispatches `CompleteQueueEntry`, transitioning the `called` entry to `completed`. Completing an already completed entry is an idempotent no-op.

## GDPR Erasure

17. A `DataProtectionOfficer` erases a patient's personal data via `ErasePatientData` with a non-empty reason.
18. Erasing a non-existent patient is rejected; erasing an already erased patient is an idempotent no-op.
19. In the same database transaction as `PatientErased`, `reception` permanently destroys the patient's erasable DEK (writing an erasure tombstone), deletes patient and queue snapshots that contain encrypted state, sets `email_bidx = NULL`, and scrubs live PII columns in `reception.patients` and `reception.queue_entries` to redacted values (`""` / `NULL`).
20. Erasure invalidates the caching keyring strictly post-commit and publishes the PII-free `reception.integration.patient_erased.v1` contract so downstream bounded contexts erase their patient-scoped data.
21. Queue history integrity is preserved after erasure: `entry_id`, `patient_id`, `ticket_number`, status, room, and lifecycle timestamps remain readable while encrypted fields decode to empty redacted strings.
22. Writes referencing an erased patient's key (registering, checking in, issuing/verifying credentials) are rejected permanently and never recreate the destroyed DEK.

## Read Freshness

23. `patients`, `queue_entries`, and `kiosk_credentials` projections are updated inline in the write transaction, guaranteeing read-your-writes consistency immediately after command commit.
