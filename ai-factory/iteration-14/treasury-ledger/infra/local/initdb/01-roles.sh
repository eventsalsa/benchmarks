#!/usr/bin/env bash
set -euo pipefail

# Out-of-band local development LOGIN role bootstrap.
# Never embed credentials in version-controlled SQL migrations.

: "${POSTGRES_USER:?POSTGRES_USER is required}"
: "${POSTGRES_DB:?POSTGRES_DB is required}"
: "${APP_MIGRATOR_PASSWORD:?APP_MIGRATOR_PASSWORD is required}"
: "${APP_RW_PASSWORD:?APP_RW_PASSWORD is required}"
: "${APP_RO_PASSWORD:?APP_RO_PASSWORD is required}"
: "${TRANSFERS_WORKER_PASSWORD:?TRANSFERS_WORKER_PASSWORD is required}"
: "${LEDGER_WORKER_PASSWORD:?LEDGER_WORKER_PASSWORD is required}"

psql -v ON_ERROR_STOP=1 --username "${POSTGRES_USER}" --dbname "${POSTGRES_DB}" \
  -v db_name="${POSTGRES_DB}" \
  -v migrator_pw="${APP_MIGRATOR_PASSWORD}" \
  -v rw_pw="${APP_RW_PASSWORD}" \
  -v ro_pw="${APP_RO_PASSWORD}" \
  -v transfers_worker_pw="${TRANSFERS_WORKER_PASSWORD}" \
  -v ledger_worker_pw="${LEDGER_WORKER_PASSWORD}" <<'SQL'
-- Lock down default public schema.
REVOKE ALL ON SCHEMA public FROM PUBLIC;

-- Cluster-level LOGIN roles (authentication managed out-of-band).
DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_migrator') THEN
    CREATE ROLE app_migrator LOGIN CREATEROLE;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_rw') THEN
    CREATE ROLE app_rw LOGIN NOINHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_ro') THEN
    CREATE ROLE app_ro LOGIN NOINHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'transfers_worker') THEN
    CREATE ROLE transfers_worker LOGIN INHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'ledger_worker') THEN
    CREATE ROLE ledger_worker LOGIN INHERIT;
  END IF;
END
$$;

GRANT CREATE ON DATABASE :"db_name" TO app_migrator;

ALTER ROLE app_migrator PASSWORD :'migrator_pw';
ALTER ROLE app_rw PASSWORD :'rw_pw';
ALTER ROLE app_ro PASSWORD :'ro_pw';
ALTER ROLE transfers_worker PASSWORD :'transfers_worker_pw';
ALTER ROLE ledger_worker PASSWORD :'ledger_worker_pw';
SQL
