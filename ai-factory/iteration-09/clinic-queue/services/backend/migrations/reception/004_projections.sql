CREATE TABLE IF NOT EXISTS reception.patient_directory (
    patient_id TEXT PRIMARY KEY,
    status TEXT NOT NULL CHECK (status IN ('active', 'erased')),
    email_bidx BYTEA,
    version BIGINT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS patient_directory_active_email_bidx_uq
    ON reception.patient_directory (email_bidx)
    WHERE status = 'active' AND email_bidx IS NOT NULL;

CREATE TABLE IF NOT EXISTS reception.queue_board (
    queue_entry_id TEXT PRIMARY KEY,
    patient_id TEXT NOT NULL,
    location_id TEXT NOT NULL,
    ticket_number BIGINT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('Waiting', 'Called', 'Cancelled', 'NoShow')),
    checked_in_at TIMESTAMPTZ NOT NULL,
    called_at TIMESTAMPTZ,
    cancelled_at TIMESTAMPTZ,
    no_show_at TIMESTAMPTZ,
    version BIGINT NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS queue_board_active_ticket_uq
    ON reception.queue_board (location_id, ticket_number)
    WHERE status IN ('Waiting', 'Called');

CREATE TABLE IF NOT EXISTS reception.kiosk_credentials (
    credential_id TEXT PRIMARY KEY,
    kiosk_id TEXT NOT NULL,
    location_id TEXT NOT NULL,
    secret_hash TEXT NOT NULL,
    key_version BIGINT NOT NULL,
    issued_at TIMESTAMPTZ NOT NULL,
    rotated_at TIMESTAMPTZ,
    version BIGINT NOT NULL
);
