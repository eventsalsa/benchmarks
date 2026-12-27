# Consultations Infrastructure Overrides

1. **Schema & tables (`consultations`):**
   - `consultations.consultations` — aggregate state (`consultation_id`, unique `queue_entry_id`, `patient_id`, `status`, `clinician_id`, `outcome_code`, encrypted `outcome_summary` ciphertext `BYTEA`, `called_by`, `called_at`, `started_at`, `completed_at`, `version`).
   - `consultations.consultation_outcomes` — append-only outcome history rows retaining `outcome_code`, `clinician_id`, `recorded_at`, `redacted`, and encrypted `outcome_summary` ciphertext `BYTEA` (scrubbed to `NULL` on erasure).
   - `consultations.consultation_notes` — ordered note entries linked to `consultation_id` and `patient_id` with encrypted `note_text` ciphertext `BYTEA`, `redacted` flag, `clinician_id`, and `recorded_at`.
   - `consultations.patient_privacy_records` — per-`patient_id` privacy state (`patient_id`, `erased`, `erased_at`, `version`).
   - `consultations.encryption_keys` and `consultations.encryption_keys_tombstones` — subject-scoped `erasable` DEKs keyed by `patient_id`.
   - `consultations.outbox` and `consultations.outbox_offsets` — unpartitioned binary (`BYTEA`) transactional SQL outbox committed atomically with `ReferralRequested`.
   - `consultations.dlq_entries` and `consultations.dlq_archive` — durable DLQ tables owned by `goose` migrations.
2. **Encryption & erasure safety:**
   - Check `IsDestroyed` / `patient_privacy_records.erased` inside the write transaction before calling `CreateKey` on `PrepareConsultation` (preventing delayed `patient_called` deliveries from resurrecting erased keys).
   - Never call `CreateKey` inside `RecordConsultationNote`, `RecordConsultationOutcome`, or `CompleteConsultation`; load strictly via `GetActiveKey` and serialize against erasure with `SELECT ... FOR UPDATE` on `consultations.patient_privacy_records` (ensuring `INSERT ... ON CONFLICT (patient_id) DO NOTHING` first so a lock row always exists for first-time concurrent erasure!).
   - On `EraseConsultationPatientData`, execute `DestroyKeys` for `patient_id`, mark `patient_privacy_records.erased = true`, and scrub encrypted `note_text`, `outcome_summary`, and `referral_notes` columns to `NULL` (setting `redacted = true` on notes and outcomes) inside the same write transaction; invalidate `CachingKeyring` strictly post-commit.
   - Preserve `consultation_id`, `queue_entry_id`, `patient_id`, `triage_priority`, `status`, `clinician_id`, `outcome_code`, `referral_specialty`, and timestamps intact.
3. **Outbox, consumer pipeline & DLQ:**
   - Dedicated `consultations_worker` role runs:
     - the isolated Watermill SQL-to-NATS JetStream forwarder publishing `consultations.integration.referral_requested.v1` (zero PII — never `referral_notes`; never wrapped in consumer middleware), and
     - independent durable JetStream consumer subscriptions for `reception.integration.patient_called.v2`, legacy `reception.integration.patient_called.v1`, and `reception.integration.patient_erased.v1`.
   - Outermost-first middleware order: `Durable Poison Sink -> Bounded Retry -> Panic Recovery -> Handler`. Exempt only `context.Canceled` and `context.DeadlineExceeded` from dead-lettering; route malformed, headerless, decode, contract, or retry-exhausted messages as raw bytes into `consultations.dlq_entries` (with opaque `patient_id` header stamped into `subject_id`).
   - Wire `cmd/dlq` against `consultations.dlq_entries` / `consultations.dlq_archive` and `reception.dlq_entries` / `reception.dlq_archive` (selectable by flag/schema) with a real NATS JetStream `dlq.Redriver`.
4. **Additive Release 2 schema (`005_consultations_triage_referrals.sql`):** Add nullable `triage_priority TEXT`, `referral_specialty TEXT`, and `referral_notes BYTEA` columns on `consultations.consultations`, plus `consultations.outbox` and `consultations.outbox_offsets` with `consultations_rw`/`consultations_ro` grants. Never mutate `001`–`004`.
