-- +goose Up
CREATE SCHEMA IF NOT EXISTS audit AUTHORIZATION app_migrator;
REVOKE ALL ON SCHEMA audit FROM PUBLIC;

-- +goose StatementBegin
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'audit_rw') THEN
    CREATE ROLE audit_rw NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'audit_ro') THEN
    CREATE ROLE audit_ro NOLOGIN;
  END IF;
END
$$;
-- +goose StatementEnd

GRANT USAGE ON SCHEMA audit TO audit_rw, audit_ro;
GRANT audit_rw TO app_rw;
GRANT audit_ro TO app_ro;

ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA audit
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO audit_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA audit
    GRANT USAGE, SELECT ON SEQUENCES TO audit_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA audit
    GRANT SELECT ON TABLES TO audit_ro;

-- +goose StatementBegin
DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'audit_worker') THEN
    GRANT audit_rw TO audit_worker;
  END IF;
END
$$;
-- +goose StatementEnd

-- +goose Down
DROP SCHEMA IF EXISTS audit CASCADE;
