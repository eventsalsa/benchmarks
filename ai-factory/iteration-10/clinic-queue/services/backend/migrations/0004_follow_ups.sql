-- +goose Up
CREATE TABLE IF NOT EXISTS reception.follow_ups (
    follow_up_id UUID PRIMARY KEY,
    patient_id UUID NOT NULL,
    scheduled_for TIMESTAMPTZ NOT NULL,
    reason_enc BYTEA,
    status TEXT NOT NULL,
    cancel_reason TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL,
    cancelled_at TIMESTAMPTZ,
    version BIGINT NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_follow_ups_patient_id ON reception.follow_ups (patient_id);

-- +goose Down
DROP TABLE IF EXISTS reception.follow_ups;
