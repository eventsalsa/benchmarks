# Patient Erasure Journey

This journey coordinates GDPR erasure owned by reception with the consultation copy of patient data and clinical records.

1. Reception erasure completes synchronously in PostgreSQL before any contract is published: the reception encryption key is destroyed, the patient directory is scrubbed, and the email blind index is cleared in the same transaction as `PatientErased`.
2. The `PatientErased` relay publishes `reception.integration.patient_erased.v1` to consultation; under normal operation consultation erasure completes within 30 seconds of the reception commit, with at-least-once delivery and at most 5 retries before poison routing.
3. Consultation erasure destroys the consultation encryption key, scrubs the local profile and clinical ciphertext, removes consultation summaries and follow-up schedule entries, and marks the consultation patient directory erased in one transaction; scheduling a follow-up against the erased patient is rejected without recreating the patient profile, key, or directory row.
4. Duplicate erasure contracts and duplicate registration contracts are acknowledged idempotently; an erasure contract that arrives before registration records an erased tombstone, and a registration contract that arrives after erasure is refused and acknowledged without recreating any key or personal data.
5. If consultation erasure cannot complete because of a permanent contract defect, the message is durably retained on the poison topic as ciphertext and reception data remains erased; an operator can inspect and replay it after fixing the defect, and replay remains idempotent.
