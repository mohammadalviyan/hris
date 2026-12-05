#!/bin/sh
# Dev only: runs once when the postgres container creates its data volume.
# POSTGRES_USER (hris_owner) owns the schema and runs migrations and hrisctl.
# hris_app is the role api and worker connect as: not the owner and without
# BYPASSRLS, so Row Level Security applies to it. Grants on tables come from
# the migrations (HRIS-003).
set -eu

psql -v ON_ERROR_STOP=1 \
  --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  -v app_password="$HRIS_APP_DB_PASSWORD" <<'SQL'
CREATE ROLE hris_app LOGIN PASSWORD :'app_password'
  NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS;
SELECT format('GRANT CONNECT ON DATABASE %I TO hris_app', current_database()) \gexec
GRANT USAGE ON SCHEMA public TO hris_app;
SQL
