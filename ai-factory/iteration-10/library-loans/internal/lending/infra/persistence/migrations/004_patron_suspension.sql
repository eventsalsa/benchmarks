ALTER TABLE patrons DROP CONSTRAINT IF EXISTS patrons_status_check;
ALTER TABLE patrons
    ADD CONSTRAINT patrons_status_check CHECK (status IN ('active', 'suspended', 'erased'));

ALTER TABLE patrons
    ADD COLUMN IF NOT EXISTS suspension_reason TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS suspended_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS suspension_lifted_at TIMESTAMPTZ;
