-- +goose Up
CREATE SCHEMA IF NOT EXISTS catalog AUTHORIZATION app_migrator;
REVOKE ALL ON SCHEMA catalog FROM PUBLIC;

-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'catalog_rw') THEN
    CREATE ROLE catalog_rw NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'catalog_ro') THEN
    CREATE ROLE catalog_ro NOLOGIN;
  END IF;
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA catalog TO catalog_rw, catalog_ro;
GRANT catalog_rw TO app_rw;
GRANT catalog_ro TO app_ro;

ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA catalog
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO catalog_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA catalog
    GRANT USAGE, SELECT ON SEQUENCES TO catalog_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA catalog
    GRANT SELECT ON TABLES TO catalog_ro;

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'catalog_worker') THEN
    GRANT catalog_rw TO catalog_worker;
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP SCHEMA IF EXISTS catalog CASCADE;
