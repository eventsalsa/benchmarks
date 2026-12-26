# Consultations Infrastructure Overrides

Overrides and concrete operational parameters for `consultations` (inherits shared defaults from `specs/infra.md`).

1. **PostgreSQL schema:** `consultations` (streams, snapshots, inline read models `consultations_summary`, `patient_consultation_index`, and SQL outbox tables `outbox_messages`, `outbox_offsets`).
2. **Encryption key scope:** Reads the patient's erasable DEK using scope `"reception.patient"` keyed by `patient_id` from the shared `infrastructure.encryption_keys` / `infrastructure.encryption_keys_tombstones` tables via `GetActiveKey` / `GetKey` / `IsDestroyed` (never calls `CreateKey` or `DestroyKeys`).
3. **Snapshot cleanup on erasure:** Delete the `Consultation` snapshot (`consultation_id`) inside the erasure transaction whenever `ConsultationPatientDataErased` commits.
4. **Broker routing:** Outbox forwarder publishes `consultations.integration.consultation_completed.v1` to NATS JetStream; subscribers consume `reception.integration.patient_called.v1` (`consultations-patient-called`) and `reception.integration.patient_erased.v1` (`consultations-patient-erased`) as durable consumer groups.
