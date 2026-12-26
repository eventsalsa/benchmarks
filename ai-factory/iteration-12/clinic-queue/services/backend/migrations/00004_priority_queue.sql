-- +goose Up
ALTER TABLE reception.queue_board
    ADD COLUMN IF NOT EXISTS priority TEXT NOT NULL DEFAULT 'routine';

ALTER TABLE reception.queue_board
    DROP CONSTRAINT IF EXISTS chk_reception_queue_board_priority;

ALTER TABLE reception.queue_board
    ADD CONSTRAINT chk_reception_queue_board_priority
    CHECK (priority IN ('routine', 'urgent', 'emergency'));

-- Inline projection: clinician_queue_view (zero PII, waiting entries only)
CREATE TABLE IF NOT EXISTS reception.clinician_queue_view (
    queue_date TEXT NOT NULL,
    ticket_id UUID NOT NULL,
    patient_id UUID NOT NULL,
    sequence_number BIGINT NOT NULL,
    priority TEXT NOT NULL,
    priority_rank INT NOT NULL,
    checked_in_at TIMESTAMPTZ NOT NULL,
    PRIMARY KEY (queue_date, ticket_id),
    CHECK (priority IN ('routine', 'urgent', 'emergency')),
    CHECK (priority_rank IN (0, 1, 2))
);

CREATE INDEX IF NOT EXISTS idx_reception_clinician_queue_view_order
    ON reception.clinician_queue_view (queue_date, priority_rank, sequence_number);

-- +goose Down
DROP TABLE IF EXISTS reception.clinician_queue_view;

ALTER TABLE reception.queue_board
    DROP CONSTRAINT IF EXISTS chk_reception_queue_board_priority;

ALTER TABLE reception.queue_board
    DROP COLUMN IF EXISTS priority;
