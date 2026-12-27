#!/usr/bin/env bash
set -euo pipefail

# Out-of-band local development LOGIN role provisioning.
# Never embed passwords or credentials in version-controlled SQL migrations.
: "${POSTGRES_USER:?POSTGRES_USER is required}"
: "${POSTGRES_DB:?POSTGRES_DB is required}"
: "${APP_MIGRATOR_PASSWORD:?APP_MIGRATOR_PASSWORD is required}"
: "${APP_RW_PASSWORD:?APP_RW_PASSWORD is required}"
: "${APP_RO_PASSWORD:?APP_RO_PASSWORD is required}"
: "${RECEPTION_WORKER_PASSWORD:?RECEPTION_WORKER_PASSWORD is required}"
: "${CONSULTATIONS_WORKER_PASSWORD:?CONSULTATIONS_WORKER_PASSWORD is required}"

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<'SQL'
REVOKE ALL ON SCHEMA public FROM PUBLIC;

DO $$
BEGIN
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_migrator') THEN
    CREATE ROLE app_migrator LOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_rw') THEN
    CREATE ROLE app_rw LOGIN NOINHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'app_ro') THEN
    CREATE ROLE app_ro LOGIN NOINHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'reception_rw') THEN
    CREATE ROLE reception_rw NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'reception_ro') THEN
    CREATE ROLE reception_ro NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'consultations_rw') THEN
    CREATE ROLE consultations_rw NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'consultations_ro') THEN
    CREATE ROLE consultations_ro NOLOGIN;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'reception_worker') THEN
    CREATE ROLE reception_worker LOGIN INHERIT;
  END IF;
  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'consultations_worker') THEN
    CREATE ROLE consultations_worker LOGIN INHERIT;
  END IF;
END
$$;

GRANT reception_rw TO app_rw;
GRANT reception_ro TO app_ro;
GRANT consultations_rw TO app_rw;
GRANT consultations_ro TO app_ro;
GRANT reception_rw TO reception_worker;
GRANT consultations_rw TO consultations_worker;
SQL

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" -v db="$POSTGRES_DB" <<'SQL'
GRANT CREATE ON DATABASE :"db" TO app_migrator;
SQL

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" -v pw="$APP_MIGRATOR_PASSWORD" <<'SQL'
ALTER ROLE app_migrator PASSWORD :'pw';
SQL

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" -v pw="$APP_RW_PASSWORD" <<'SQL'
ALTER ROLE app_rw PASSWORD :'pw';
SQL

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" -v pw="$APP_RO_PASSWORD" <<'SQL'
ALTER ROLE app_ro PASSWORD :'pw';
SQL

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" -v pw="$RECEPTION_WORKER_PASSWORD" <<'SQL'
ALTER ROLE reception_worker PASSWORD :'pw';
SQL

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" -v pw="$CONSULTATIONS_WORKER_PASSWORD" <<'SQL'
ALTER ROLE consultations_worker PASSWORD :'pw';
SQL
