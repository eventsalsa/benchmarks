-- +goose Up
CREATE SCHEMA IF NOT EXISTS patrons AUTHORIZATION app_migrator;
REVOKE ALL ON SCHEMA patrons FROM PUBLIC;

-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'patrons_rw') THEN
    CREATE ROLE patrons_rw NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'patrons_ro') THEN
    CREATE ROLE patrons_ro NOLOGIN;
  END IF;
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA patrons TO patrons_rw, patrons_ro;
GRANT patrons_rw TO app_rw;
GRANT patrons_ro TO app_ro;

ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA patrons
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO patrons_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA patrons
    GRANT USAGE, SELECT ON SEQUENCES TO patrons_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA patrons
    GRANT SELECT ON TABLES TO patrons_ro;

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'patrons_worker') THEN
    GRANT patrons_rw TO patrons_worker;
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP SCHEMA IF EXISTS patrons CASCADE;
