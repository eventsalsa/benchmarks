-- Zero-credential cluster LOGIN role, schema, and NOLOGIN role definitions for schema-isolation.
-- Authentication (IAM/Workload Identity, mTLS, DB operator, IaC, or local env
-- init script) is managed strictly out-of-band. Never embed PASSWORD clauses
-- in SQL files.

CREATE ROLE app_migrator LOGIN;
CREATE ROLE app_rw       LOGIN NOINHERIT;
CREATE ROLE app_ro       LOGIN NOINHERIT;

REVOKE ALL ON SCHEMA public FROM PUBLIC;

-- Per-BC schemas owned by app_migrator, NOLOGIN functional roles, and dedicated worker LOGIN roles.
DO $$
DECLARE
    bc TEXT;
BEGIN
    FOREACH bc IN ARRAY ARRAY['patrons', 'catalog', 'lending', 'billing', 'audit'] LOOP
        EXECUTE format('CREATE SCHEMA IF NOT EXISTS %I AUTHORIZATION app_migrator', bc);
        EXECUTE format('REVOKE ALL ON SCHEMA %I FROM PUBLIC', bc);

        EXECUTE format('CREATE ROLE %I NOLOGIN', bc || '_rw');
        EXECUTE format('CREATE ROLE %I NOLOGIN', bc || '_ro');
        EXECUTE format('CREATE ROLE %I LOGIN INHERIT', bc || '_worker');

        EXECUTE format('GRANT USAGE ON SCHEMA %I TO %I, %I', bc, bc || '_rw', bc || '_ro');
        EXECUTE format('GRANT %I TO app_rw', bc || '_rw');
        EXECUTE format('GRANT %I TO app_ro', bc || '_ro');
        EXECUTE format('GRANT %I TO %I', bc || '_rw', bc || '_worker');

        EXECUTE format(
            'ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA %I GRANT SELECT, INSERT, UPDATE, DELETE ON TABLES TO %I',
            bc, bc || '_rw'
        );
        EXECUTE format(
            'ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA %I GRANT USAGE, SELECT ON SEQUENCES TO %I',
            bc, bc || '_rw'
        );
        EXECUTE format(
            'ALTER DEFAULT PRIVILEGES FOR ROLE app_migrator IN SCHEMA %I GRANT SELECT ON TABLES TO %I',
            bc, bc || '_ro'
        );
    END LOOP;
END $$;
