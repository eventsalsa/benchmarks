#!/bin/sh
set -eu

: "${APP_MIGRATOR_PASSWORD:?APP_MIGRATOR_PASSWORD must be set}"
: "${APP_RW_PASSWORD:?APP_RW_PASSWORD must be set}"
: "${APP_RO_PASSWORD:?APP_RO_PASSWORD must be set}"
: "${TRANSFERS_WORKER_PASSWORD:?TRANSFERS_WORKER_PASSWORD must be set}"
: "${LEDGER_WORKER_PASSWORD:?LEDGER_WORKER_PASSWORD must be set}"

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  -v db_name="$POSTGRES_DB" \
  -v migrator_pw="$APP_MIGRATOR_PASSWORD" \
  -v rw_pw="$APP_RW_PASSWORD" \
  -v ro_pw="$APP_RO_PASSWORD" \
  -v transfers_worker_pw="$TRANSFERS_WORKER_PASSWORD" \
  -v ledger_worker_pw="$LEDGER_WORKER_PASSWORD" <<'SQL'
REVOKE ALL ON SCHEMA public FROM PUBLIC;

CREATE ROLE app_migrator LOGIN CREATEROLE;
ALTER ROLE app_migrator PASSWORD :'migrator_pw';
GRANT CREATE ON DATABASE :"db_name" TO app_migrator;
CREATE SCHEMA IF NOT EXISTS migrator AUTHORIZATION app_migrator;

CREATE ROLE app_rw LOGIN NOINHERIT;
ALTER ROLE app_rw PASSWORD :'rw_pw';

CREATE ROLE app_ro LOGIN NOINHERIT;
ALTER ROLE app_ro PASSWORD :'ro_pw';

CREATE ROLE transfers_worker LOGIN INHERIT;
ALTER ROLE transfers_worker PASSWORD :'transfers_worker_pw';

CREATE ROLE ledger_worker LOGIN INHERIT;
ALTER ROLE ledger_worker PASSWORD :'ledger_worker_pw';
SQL
