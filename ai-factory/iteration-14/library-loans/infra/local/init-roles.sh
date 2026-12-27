#!/usr/bin/env bash
# Out-of-band local-dev LOGIN role provisioning for PostgreSQL schema isolation.
# Never embed passwords in version-controlled .sql migration files.
set -euo pipefail

: "${APP_MIGRATOR_PASSWORD:?APP_MIGRATOR_PASSWORD must be set}"
: "${APP_RW_PASSWORD:?APP_RW_PASSWORD must be set}"
: "${APP_RO_PASSWORD:?APP_RO_PASSWORD must be set}"

PATRONS_WORKER_PASSWORD="${PATRONS_WORKER_PASSWORD:-patrons-worker-local-only}"
CATALOG_WORKER_PASSWORD="${CATALOG_WORKER_PASSWORD:-catalog-worker-local-only}"
LOANS_WORKER_PASSWORD="${LOANS_WORKER_PASSWORD:-loans-worker-local-only}"
FINES_WORKER_PASSWORD="${FINES_WORKER_PASSWORD:-fines-worker-local-only}"
AUDIT_WORKER_PASSWORD="${AUDIT_WORKER_PASSWORD:-audit-worker-local-only}"

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<'SQL'
REVOKE ALL ON SCHEMA public FROM PUBLIC;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_migrator') THEN
    CREATE ROLE app_migrator LOGIN CREATEROLE;
  ELSE
    ALTER ROLE app_migrator CREATEROLE;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_rw') THEN
    CREATE ROLE app_rw LOGIN NOINHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_ro') THEN
    CREATE ROLE app_ro LOGIN NOINHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'patrons_worker') THEN
    CREATE ROLE patrons_worker LOGIN INHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'catalog_worker') THEN
    CREATE ROLE catalog_worker LOGIN INHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'loans_worker') THEN
    CREATE ROLE loans_worker LOGIN INHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'fines_worker') THEN
    CREATE ROLE fines_worker LOGIN INHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'audit_worker') THEN
    CREATE ROLE audit_worker LOGIN INHERIT;
  END IF;
END
$$;

-- Dedicated schema owned by app_migrator to hold per-BC goose version tracking tables.
CREATE SCHEMA IF NOT EXISTS migrations AUTHORIZATION app_migrator;
REVOKE ALL ON SCHEMA migrations FROM PUBLIC;
SQL

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  -v db="$POSTGRES_DB" <<'SQL'
GRANT CREATE ON DATABASE :"db" TO app_migrator;
SQL

set_pw() {
  local role="$1"
  local pw="$2"
  psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
    -v pw="$pw" <<SQL
ALTER ROLE ${role} PASSWORD :'pw';
SQL
}

set_pw app_migrator "$APP_MIGRATOR_PASSWORD"
set_pw app_rw "$APP_RW_PASSWORD"
set_pw app_ro "$APP_RO_PASSWORD"
set_pw patrons_worker "$PATRONS_WORKER_PASSWORD"
set_pw catalog_worker "$CATALOG_WORKER_PASSWORD"
set_pw loans_worker "$LOANS_WORKER_PASSWORD"
set_pw fines_worker "$FINES_WORKER_PASSWORD"
set_pw audit_worker "$AUDIT_WORKER_PASSWORD"
