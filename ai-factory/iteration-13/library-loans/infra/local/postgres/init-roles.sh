#!/usr/bin/env bash
set -euo pipefail

: "${APP_MIGRATOR_PASSWORD:?APP_MIGRATOR_PASSWORD must be set}"
: "${APP_RW_PASSWORD:?APP_RW_PASSWORD must be set}"
: "${APP_RO_PASSWORD:?APP_RO_PASSWORD must be set}"
: "${PATRONS_WORKER_PASSWORD:=${APP_RW_PASSWORD}}"
: "${CATALOG_WORKER_PASSWORD:=${APP_RW_PASSWORD}}"
: "${LENDING_WORKER_PASSWORD:=${APP_RW_PASSWORD}}"
: "${BILLING_WORKER_PASSWORD:=${APP_RW_PASSWORD}}"
: "${AUDIT_WORKER_PASSWORD:=${APP_RW_PASSWORD}}"

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" -f /opt/db-init/roles.sql

set_role_password() {
  local role="$1"
  local pw="$2"
  psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" -v pw="$pw" <<SQL
ALTER ROLE ${role} PASSWORD :'pw';
SQL
}

set_role_password app_migrator "$APP_MIGRATOR_PASSWORD"
set_role_password app_rw "$APP_RW_PASSWORD"
set_role_password app_ro "$APP_RO_PASSWORD"
set_role_password patrons_worker "$PATRONS_WORKER_PASSWORD"
set_role_password catalog_worker "$CATALOG_WORKER_PASSWORD"
set_role_password lending_worker "$LENDING_WORKER_PASSWORD"
set_role_password billing_worker "$BILLING_WORKER_PASSWORD"
set_role_password audit_worker "$AUDIT_WORKER_PASSWORD"
