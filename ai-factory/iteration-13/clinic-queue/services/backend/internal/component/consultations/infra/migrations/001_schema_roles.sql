-- +goose Up
CREATE SCHEMA IF NOT EXISTS consultations AUTHORIZATION app_migrator;
REVOKE ALL ON SCHEMA consultations FROM PUBLIC;

GRANT USAGE ON SCHEMA consultations TO consultations_rw, consultations_ro;

ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA consultations
    GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO consultations_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA consultations
    GRANT USAGE, SELECT ON SEQUENCES TO consultations_rw;
ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA consultations
    GRANT SELECT ON TABLES TO consultations_ro;

-- +goose Down
DROP SCHEMA IF EXISTS consultations CASCADE;
