CREATE TABLE IF NOT EXISTS patrons (
    patron_id UUID PRIMARY KEY,
    full_name TEXT NOT NULL,
    email_ciphertext BYTEA,
    email_key_version INT,
    phone_ciphertext BYTEA,
    phone_key_version INT,
    email_bidx TEXT,
    contact_erased BOOLEAN NOT NULL DEFAULT FALSE,
    registered_at TIMESTAMPTZ NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL DEFAULT 1
);

CREATE UNIQUE INDEX IF NOT EXISTS patrons_email_bidx_uq
    ON patrons (email_bidx)
    WHERE email_bidx IS NOT NULL;

CREATE TABLE IF NOT EXISTS copies (
    copy_id UUID PRIMARY KEY,
    title TEXT NOT NULL,
    isbn TEXT,
    status TEXT NOT NULL CHECK (status IN ('available', 'on_loan', 'quarantined')),
    added_at TIMESTAMPTZ NOT NULL,
    active_loan_id UUID,
    version BIGINT NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS loans (
    loan_id UUID PRIMARY KEY,
    copy_id UUID NOT NULL REFERENCES copies (copy_id),
    patron_id UUID NOT NULL REFERENCES patrons (patron_id),
    checked_out_at TIMESTAMPTZ NOT NULL,
    due_at TIMESTAMPTZ NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('active', 'returned')),
    returned_at TIMESTAMPTZ,
    return_condition TEXT CHECK (return_condition IS NULL OR return_condition IN ('intact', 'damaged')),
    overdue_days BIGINT,
    late_fee_cents BIGINT,
    version BIGINT NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS active_copy_loans (
    copy_id UUID PRIMARY KEY REFERENCES copies (copy_id),
    loan_id UUID NOT NULL UNIQUE REFERENCES loans (loan_id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS late_fees (
    loan_id UUID PRIMARY KEY REFERENCES loans (loan_id),
    patron_id UUID NOT NULL REFERENCES patrons (patron_id),
    amount_cents BIGINT NOT NULL CHECK (amount_cents > 0),
    overdue_days BIGINT NOT NULL CHECK (overdue_days > 0),
    assessed_at TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS return_audit_entries (
    loan_id UUID PRIMARY KEY REFERENCES loans (loan_id),
    copy_id UUID NOT NULL REFERENCES copies (copy_id),
    patron_id UUID NOT NULL REFERENCES patrons (patron_id),
    returned_at TIMESTAMPTZ NOT NULL,
    condition TEXT NOT NULL CHECK (condition IN ('intact', 'damaged')),
    overdue_days BIGINT NOT NULL CHECK (overdue_days >= 0),
    late_fee_cents BIGINT NOT NULL CHECK (late_fee_cents >= 0),
    recorded_at TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL DEFAULT 1
);
