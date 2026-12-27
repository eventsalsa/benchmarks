-- +goose Up
CREATE SCHEMA IF NOT EXISTS loans AUTHORIZATION app_migrator;
REVOKE ALL ON SCHEMA loans FROM PUBLIC;

-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'loans_rw') THEN
    CREATE ROLE loans_rw NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'loans_ro') THEN
    CREATE ROLE loans_ro NOLOGIN;
  END IF;
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA loans TO loans_rw, loans_ro;
GRANT loans_rw TO app_rw;
GRANT loans_ro TO app_ro;

ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA loans
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO loans_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA loans
    GRANT USAGE, SELECT ON SEQUENCES TO loans_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA loans
    GRANT SELECT ON TABLES TO loans_ro;

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'loans_worker') THEN
    GRANT loans_rw TO loans_worker;
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP SCHEMA IF EXISTS loans CASCADE;
