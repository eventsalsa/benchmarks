-- +goose Up
CREATE SCHEMA IF NOT EXISTS fines AUTHORIZATION app_migrator;
REVOKE ALL ON SCHEMA fines FROM PUBLIC;

-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'fines_rw') THEN
    CREATE ROLE fines_rw NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'fines_ro') THEN
    CREATE ROLE fines_ro NOLOGIN;
  END IF;
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA fines TO fines_rw, fines_ro;
GRANT fines_rw TO app_rw;
GRANT fines_ro TO app_ro;

ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA fines
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO fines_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA fines
    GRANT USAGE, SELECT ON SEQUENCES TO fines_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA fines
    GRANT SELECT ON TABLES TO fines_ro;

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'fines_worker') THEN
    GRANT fines_rw TO fines_worker;
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP SCHEMA IF EXISTS fines CASCADE;
