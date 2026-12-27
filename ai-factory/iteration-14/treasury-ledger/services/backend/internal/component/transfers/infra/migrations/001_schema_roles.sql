-- +goose Up
-- +goose StatementBegin
CREATE SCHEMA IF NOT EXISTS transfers AUTHORIZATION app_migrator;
REVOKE ALL ON SCHEMA transfers FROM PUBLIC;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'transfers_rw') THEN
    CREATE ROLE transfers_rw NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'transfers_ro') THEN
    CREATE ROLE transfers_ro NOLOGIN;
  END IF;
END
$$;

GRANT USAGE ON SCHEMA transfers TO transfers_rw, transfers_ro;
GRANT transfers_rw TO app_rw;
GRANT transfers_ro TO app_ro;
GRANT transfers_rw TO transfers_worker;

ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA transfers
  GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO transfers_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA transfers
  GRANT USAGE, SELECT ON SEQUENCES TO transfers_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA transfers
  GRANT SELECT ON TABLES TO transfers_ro;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP SCHEMA IF EXISTS transfers CASCADE;
-- +goose StatementEnd
