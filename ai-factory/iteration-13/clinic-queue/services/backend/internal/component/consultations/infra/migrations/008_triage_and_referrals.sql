-- +goose Up
ALTER TABLE consultations.consultation_summaries
    ADD COLUMN IF NOT EXISTS triage_priority TEXT,
    ADD COLUMN IF NOT EXISTS referral_specialty TEXT,
    ADD COLUMN IF NOT EXISTS referral_notes_ct BYTEA;

-- +goose Down
ALTER TABLE consultations.consultation_summaries
    DROP COLUMN IF EXISTS referral_notes_ct,
    DROP COLUMN IF EXISTS referral_specialty,
    DROP COLUMN IF EXISTS triage_priority;
