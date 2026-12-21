ALTER TABLE reception.patients
    ALTER COLUMN full_name_enc DROP NOT NULL,
    ALTER COLUMN email_enc DROP NOT NULL,
    ALTER COLUMN phone_enc DROP NOT NULL,
    ADD COLUMN erased_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS reception.kiosk_sessions (
    kiosk_id UUID PRIMARY KEY,
    token_secret_enc BYTEA,
    token_key_version INT,
    active BOOLEAN NOT NULL,
    version BIGINT NOT NULL,
    issued_at TIMESTAMPTZ,
    revoked_at TIMESTAMPTZ
);
