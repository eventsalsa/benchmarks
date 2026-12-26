# GDPR Patient Erasure Journey

1. `reception.ErasePatient` immediately crypto-shreds the patient's DEK in `reception`, deletes the `Patient` snapshot, scrubs `patient_directory` (including `email_bidx`), and emits `reception.integration.patient_erased.v1`.
2. `consultation.PatientErasedPolicy` consumes `reception.integration.patient_erased.v1`, destroys the patient's DEK in `consultation` (including recording a tombstone even if zero consultations exist yet), deletes snapshots, and scrubs all `consultation_records` for that `patient_id`.
3. Erasure propagation to `consultation` completes within 5 seconds under normal load.
4. Post-erasure caching keyrings in both contexts are invalidated strictly after transaction commit, and cached KEK TTLs stay within the erasure SLA.
5. Late or replayed `reception.integration.patient_called.v1` messages arriving after erasure in `consultation` are rejected cleanly without recreating the destroyed patient DEK.
