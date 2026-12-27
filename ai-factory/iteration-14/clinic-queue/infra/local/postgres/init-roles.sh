#!/bin/sh
set -eu

: "${POSTGRES_USER:?POSTGRES_USER is required}"
: "${POSTGRES_DB:?POSTGRES_DB is required}"
: "${APP_MIGRATOR_PASSWORD:?APP_MIGRATOR_PASSWORD is required}"
: "${APP_RW_PASSWORD:?APP_RW_PASSWORD is required}"
: "${APP_RO_PASSWORD:?APP_RO_PASSWORD is required}"
: "${RECEPTION_WORKER_PASSWORD:?RECEPTION_WORKER_PASSWORD is required}"
: "${CONSULTATIONS_WORKER_PASSWORD:?CONSULTATIONS_WORKER_PASSWORD is required}"

# Out-of-band LOGIN role provisioning for local development and E2E only.
# Passwords are injected via psql :'var' interpolation — never embedded in SQL migrations.
psql -v ON_ERROR_STOP=1 \
  --username "$POSTGRES_USER" \
  --dbname "$POSTGRES_DB" \
  -v db="$POSTGRES_DB" \
  -v migrator_pw="$APP_MIGRATOR_PASSWORD" \
  -v app_rw_pw="$APP_RW_PASSWORD" \
  -v app_ro_pw="$APP_RO_PASSWORD" \
  -v reception_worker_pw="$RECEPTION_WORKER_PASSWORD" \
  -v consultations_worker_pw="$CONSULTATIONS_WORKER_PASSWORD" <<'SQL'
REVOKE ALL ON SCHEMA public FROM PUBLIC;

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
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'reception_worker') THEN
    CREATE ROLE reception_worker LOGIN INHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'consultations_worker') THEN
    CREATE ROLE consultations_worker LOGIN INHERIT;
  END IF;
END
$$;

ALTER ROLE app_migrator PASSWORD :'migrator_pw';
ALTER ROLE app_rw PASSWORD :'app_rw_pw';
ALTER ROLE app_ro PASSWORD :'app_ro_pw';
ALTER ROLE reception_worker PASSWORD :'reception_worker_pw';
ALTER ROLE consultations_worker PASSWORD :'consultations_worker_pw';

GRANT CONNECT, CREATE ON DATABASE :"db" TO app_migrator;
GRANT USAGE, CREATE ON SCHEMA public TO app_migrator;
GRANT CONNECT ON DATABASE :"db" TO app_rw, app_ro, reception_worker, consultations_worker;
SQL
