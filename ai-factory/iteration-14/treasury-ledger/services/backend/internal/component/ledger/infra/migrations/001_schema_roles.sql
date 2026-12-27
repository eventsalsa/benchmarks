-- +goose Up
-- +goose StatementBegin
CREATE SCHEMA IF NOT EXISTS ledger AUTHORIZATION app_migrator;
REVOKE ALL ON SCHEMA ledger FROM PUBLIC;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'ledger_rw') THEN
    CREATE ROLE ledger_rw NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'ledger_ro') THEN
    CREATE ROLE ledger_ro NOLOGIN;
  END IF;
END
$$;

GRANT USAGE ON SCHEMA ledger TO ledger_rw, ledger_ro;
GRANT ledger_rw TO app_rw;
GRANT ledger_ro TO app_ro;
GRANT ledger_rw TO ledger_worker;

ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA ledger
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO ledger_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA ledger
  GRANT USAGE, SELECT ON SEQUENCES TO ledger_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA ledger
  GRANT SELECT ON TABLES TO ledger_ro;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP SCHEMA IF EXISTS ledger CASCADE;
-- +goose StatementEnd
