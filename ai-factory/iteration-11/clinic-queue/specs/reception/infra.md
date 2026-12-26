# Reception Infrastructure Overrides

Overrides and concrete operational parameters for `reception` (inherits shared defaults from `specs/infra.md`).

1. **PostgreSQL schema:** `reception` (streams, snapshots, inline read models `patients`, `queue_entries`, `kiosk_credentials`, and SQL outbox tables `outbox_messages`, `outbox_offsets`).
2. **Encryption key scope:** DEK scope `"reception.patient"` keyed by opaque `patient_id` UUID string.
3. **Blind index:** `reception.patients.email_bidx` (`TEXT UNIQUE`, nullable) computed via `hash.NewHMACHasher` over canonicalized email; set to `NULL` on erasure.
4. **Snapshot cleanup on erasure:** Delete snapshots for `Patient` (`patient_id`) and all `QueueEntry` streams belonging to `patient_id` inside the erasure transaction alongside `keyStore.DestroyKeys`.
5. **Broker routing:** Outbox forwarder publishes `reception.integration.patient_called.v1` and `reception.integration.patient_erased.v1` to NATS JetStream; subscriber consumes `consultations.integration.consultation_completed.v1` with durable consumer group `reception-consultation-completed`.
