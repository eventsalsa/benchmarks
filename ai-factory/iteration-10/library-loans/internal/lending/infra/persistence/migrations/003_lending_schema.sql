CREATE TABLE IF NOT EXISTS patrons (
    patron_id TEXT PRIMARY KEY,
    full_name TEXT NOT NULL,
    email_ciphertext BYTEA,
    email_key_version INT,
    phone_ciphertext BYTEA,
    phone_key_version INT,
    email_bidx BYTEA,
    status TEXT NOT NULL CHECK (status IN ('active', 'erased')),
    registered_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    erased_at TIMESTAMPTZ,
    version BIGINT NOT NULL CHECK (version > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_patrons_email_bidx
    ON patrons (email_bidx)
    WHERE email_bidx IS NOT NULL;

CREATE TABLE IF NOT EXISTS copies (
    copy_id TEXT PRIMARY KEY,
    isbn TEXT NOT NULL,
    title TEXT NOT NULL,
    author TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('available', 'borrowed', 'quarantined')),
    active_loan_id TEXT NOT NULL DEFAULT '',
    quarantine_reason TEXT NOT NULL DEFAULT '',
    registered_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL CHECK (version > 0)
);

CREATE TABLE IF NOT EXISTS loans (
    loan_id TEXT PRIMARY KEY,
    copy_id TEXT NOT NULL REFERENCES copies(copy_id),
    patron_id TEXT NOT NULL REFERENCES patrons(patron_id),
    status TEXT NOT NULL CHECK (status IN ('active', 'returned')),
    borrowed_at TIMESTAMPTZ NOT NULL,
    due_at TIMESTAMPTZ NOT NULL,
    returned_at TIMESTAMPTZ,
    condition TEXT NOT NULL DEFAULT '',
    overdue_days BIGINT NOT NULL DEFAULT 0 CHECK (overdue_days >= 0),
    version BIGINT NOT NULL CHECK (version > 0)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_loans_active_copy
    ON loans (copy_id)
    WHERE status = 'active';

CREATE INDEX IF NOT EXISTS idx_loans_copy_id ON loans (copy_id);

CREATE TABLE IF NOT EXISTS late_fees (
    late_fee_id TEXT PRIMARY KEY,
    loan_id TEXT NOT NULL UNIQUE REFERENCES loans(loan_id),
    patron_id TEXT NOT NULL REFERENCES patrons(patron_id),
    overdue_days BIGINT NOT NULL CHECK (overdue_days > 0),
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    status TEXT NOT NULL CHECK (status IN ('unpaid', 'paid')),
    assessed_at TIMESTAMPTZ NOT NULL,
    paid_at TIMESTAMPTZ,
    version BIGINT NOT NULL CHECK (version > 0)
);

CREATE INDEX IF NOT EXISTS idx_late_fees_loan_id ON late_fees (loan_id);

CREATE TABLE IF NOT EXISTS audit_entries (
    audit_id TEXT PRIMARY KEY,
    loan_id TEXT NOT NULL UNIQUE REFERENCES loans(loan_id),
    copy_id TEXT NOT NULL,
    patron_id TEXT NOT NULL,
    condition TEXT NOT NULL CHECK (condition IN ('intact', 'damaged')),
    overdue_days BIGINT NOT NULL CHECK (overdue_days >= 0),
    recorded_at TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL CHECK (version > 0)
);

CREATE INDEX IF NOT EXISTS idx_audit_entries_loan_id ON audit_entries (loan_id);

CREATE TABLE IF NOT EXISTS outbox_messages (
    "offset" BIGSERIAL,
    "uuid" VARCHAR(36) NOT NULL,
    "created_at" TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    "payload" BYTEA DEFAULT NULL,
    "metadata" JSON DEFAULT NULL,
    "transaction_id" xid8 NOT NULL,
    PRIMARY KEY ("transaction_id", "offset")
);

CREATE TABLE IF NOT EXISTS outbox_offsets (
    consumer_group VARCHAR(255) NOT NULL,
    offset_acked BIGINT,
    last_processed_transaction_id xid8 NOT NULL,
    PRIMARY KEY (consumer_group)
);

INSERT INTO outbox_offsets (consumer_group, offset_acked, last_processed_transaction_id)
VALUES ('lending.outbox_forwarder', 0, '0')
ON CONFLICT (consumer_group) DO NOTHING;
