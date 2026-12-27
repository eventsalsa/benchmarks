# Reception Infrastructure Overrides

1. **Schema & tables (`reception`):**
   - `reception.patients` — aggregate state (`patient_id`, `status`, `version`, encrypted `full_name`, `date_of_birth`, `contact_phone`, `contact_email` stored as ciphertext `BYTEA`, nullable unique `contact_phone_bidx` and `contact_email_bidx`, `registered_at`, `erased_at`).
   - `reception.queue_entries` — aggregate state with partial unique index enforcing at most one active (`waiting` or `called`) entry per `patient_id`, plus sequence-backed `queue_number` allocation per `clinic_day`.
   - `reception.kiosk_credentials` — aggregate state storing `secret_hash` (salted hash / HMAC-SHA256 verified with `crypto/subtle.ConstantTimeCompare`), never plaintext secrets.
   - `reception.outbox` — transactional binary (`BYTEA`) SQL outbox (unpartitioned) committed atomically with `PatientCalled` and `PatientPersonalDataErased`.
   - `reception.encryption_keys` and `reception.encryption_keys_tombstones` — subject-scoped `erasable` DEKs keyed by `patient_id`.
   - `reception.dlq_entries` and `reception.dlq_archive` — durable DLQ tables owned by `goose` migrations (generated via `eventsalsa.dev/dlq/cmd/migrate-gen` or equivalent schema-qualified DDL).
2. **Encryption & blind indexes:**
   - Call `CreateKey` for `patient_id` strictly inside `RegisterPatient`.
   - Use `GetActiveKey` exclusively on reads/updates; map `ErrKeyNotFound` on reads to redacted output (`erased: true`, PII fields omitted).
   - On `ErasePatientData`, execute `DestroyKeys`, scrub encrypted columns to `NULL`, and set `contact_phone_bidx = NULL` and `contact_email_bidx = NULL` inside the same write transaction; serialize concurrent writes with `SELECT ... FOR UPDATE` on `reception.patients`; invalidate `CachingKeyring` strictly post-commit.
   - Canonicalize phone/email before `HMACHasher` (`BLIND_INDEX_KEY`) and write SQL `NULL` (never `HMAC("")`) when empty or erased.
3. **Outbox, consumer & worker:** Dedicated `reception_worker` role runs:
   - the Watermill SQL-to-NATS JetStream forwarder dual-publishing `reception.integration.patient_called.v1` (legacy transition compatibility) and `reception.integration.patient_called.v2` (carries triage `priority`), plus `reception.integration.patient_erased.v1` (isolated from consumer retry/decryption/DLQ middleware), and
   - the durable JetStream consumer subscription for `consultations.integration.referral_requested.v1` with outermost `DLQ -> Bounded Retry -> Panic Recovery -> Handler` writing raw bytes to `reception.dlq_entries`.
4. **Queue ordering concurrency & backward compatibility:** `CallNextPatient` selects the next `waiting` row using `SELECT ... FROM reception.queue_entries WHERE status = 'waiting' ORDER BY CASE priority WHEN 'emergency' THEN 0 WHEN 'urgent' THEN 1 ELSE 2 END, checked_in_at ASC, queue_number ASC LIMIT 1 FOR UPDATE SKIP LOCKED` inside the write transaction (ranking legacy Release 1 `'standard'` identically to `'normal'`), ensuring concurrent callers never double-call the same patient.
5. **Additive Release 2 schema (`005_reception_triage_referrals.sql`):** Add nullable `specialist_referral_requested` (default `FALSE`), `referral_specialty`, `referral_requested_at`, `referral_consultation_id`, and escalation metadata (`last_escalated_from`, `last_escalation_reason`, `last_escalated_by`, `last_escalated_at`) plus `reception.queue_priority_escalations` history table and widen `priority` CHECK constraint to allow `('normal', 'standard', 'urgent', 'emergency')`. Never mutate `001`–`004`.
