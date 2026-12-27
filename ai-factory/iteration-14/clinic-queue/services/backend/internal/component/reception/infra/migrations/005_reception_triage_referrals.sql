-- +goose Up
-- Additive Release 2 schema: triage priorities, escalation metadata/history, and specialist referral tracking.

ALTER TABLE reception.queue_entries
    DROP CONSTRAINT IF EXISTS queue_entries_priority_check;

ALTER TABLE reception.queue_entries
    ADD CONSTRAINT chk_queue_entries_priority
    CHECK (priority IN ('normal', 'standard', 'urgent', 'emergency'));

ALTER TABLE reception.queue_entries
    ADD COLUMN IF NOT EXISTS specialist_referral_requested BOOLEAN NOT NULL DEFAULT FALSE,
    ADD COLUMN IF NOT EXISTS referral_specialty TEXT,
    ADD COLUMN IF NOT EXISTS referral_requested_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS referral_consultation_id UUID,
    ADD COLUMN IF NOT EXISTS last_escalated_from TEXT,
    ADD COLUMN IF NOT EXISTS last_escalation_reason TEXT,
    ADD COLUMN IF NOT EXISTS last_escalated_by TEXT,
    ADD COLUMN IF NOT EXISTS last_escalated_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_queue_entries_waiting_triage_order
    ON reception.queue_entries (
        status,
        (CASE priority WHEN 'emergency' THEN 0 WHEN 'urgent' THEN 1 ELSE 2 END),
        checked_in_at,
        queue_number
    )
    WHERE status = 'waiting';

CREATE TABLE IF NOT EXISTS reception.queue_priority_escalations (
    escalation_id UUID PRIMARY KEY,
    queue_entry_id UUID NOT NULL REFERENCES reception.queue_entries (queue_entry_id),
    patient_id UUID NOT NULL,
    previous_priority TEXT NOT NULL,
    new_priority TEXT NOT NULL,
    reason TEXT NOT NULL,
    escalated_by TEXT NOT NULL,
    escalated_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_queue_priority_escalations_entry
    ON reception.queue_priority_escalations (queue_entry_id, escalated_at ASC, escalation_id ASC);

GRANT SELECT, INSERT, UPDATE, DELETE ON reception.queue_priority_escalations TO reception_rw;
GRANT SELECT ON reception.queue_priority_escalations TO reception_ro;

-- +goose Down
DROP TABLE IF EXISTS reception.queue_priority_escalations;
DROP INDEX IF EXISTS reception.idx_queue_entries_waiting_triage_order;

ALTER TABLE reception.queue_entries
    DROP COLUMN IF EXISTS last_escalated_at,
    DROP COLUMN IF EXISTS last_escalated_by,
    DROP COLUMN IF EXISTS last_escalation_reason,
    DROP COLUMN IF EXISTS last_escalated_from,
    DROP COLUMN IF EXISTS referral_consultation_id,
    DROP COLUMN IF EXISTS referral_requested_at,
    DROP COLUMN IF EXISTS referral_specialty,
    DROP COLUMN IF EXISTS specialist_referral_requested;

ALTER TABLE reception.queue_entries
    DROP CONSTRAINT IF EXISTS chk_queue_entries_priority;

ALTER TABLE reception.queue_entries
    ADD CONSTRAINT queue_entries_priority_check
    CHECK (priority IN ('standard', 'urgent'));
