# GDPR Erasure Journey

Cross-context erasure flow preserving queue and consultation audit history while crypto-shredding personal data.

1. `DataProtectionOfficer` dispatches `reception.ErasePatientData`.
2. Inside the same transaction, `reception` destroys the subject DEK (`infrastructure.encryption_keys` + tombstone), deletes patient and queue snapshots, clears `email_bidx`, and scrubs live PII columns; caching keyring invalidation executes strictly post-commit.
3. `reception` publishes PII-free `reception.integration.patient_erased.v1` to NATS JetStream.
4. `consultations` asynchronously erases every consultation for that `patient_id`: deletes consultation snapshots containing encrypted notes and scrubs live notes columns in `consultations.consultations_summary`.
5. Subsequent writes referencing the erased patient (e.g., check-in, kiosk credential issuance/verification, consultation notes) are permanently rejected.
6. Queue and consultation lifecycle history rows remain queryable with redacted empty PII fields.
