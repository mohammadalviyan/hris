#!/bin/sh
# Dev and CI only. Sets up the roles and databases:
#   - POSTGRES_USER (hris_owner) owns the schema and runs migrations and
#     hrisctl.
#   - hris_app is the role api, worker and the integration tests connect as:
#     not the owner and without BYPASSRLS, so Row Level Security applies to
#     it. Grants on tables come from the migrations (HRIS-003).
#   - POSTGRES_DB (hris) is the dev database; POSTGRES_TEST_DB (hris_test)
#     is the integration test database, so `make test` never writes into the
#     dev data. The tests apply the migrations to it themselves.
#
# docker compose runs it once when the postgres volume is created. It is
# idempotent: `make test-db` runs it again on an existing volume, and CI runs
# it against its service container.
set -eu

test_db="${POSTGRES_TEST_DB:-hris_test}"

psql -v ON_ERROR_STOP=1 \
  --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" \
  -v app_password="$HRIS_APP_DB_PASSWORD" -v test_db="$test_db" <<'SQL'
SELECT format('CREATE ROLE hris_app LOGIN PASSWORD %L
  NOSUPERUSER NOCREATEDB NOCREATEROLE NOBYPASSRLS', :'app_password')
WHERE NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'hris_app') \gexec
SELECT format('CREATE DATABASE %I OWNER %I', :'test_db', current_user)
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = :'test_db') \gexec
SQL

for db in "$POSTGRES_DB" "$test_db"; do
  psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$db" <<'SQL'
SELECT format('GRANT CONNECT ON DATABASE %I TO hris_app', current_database()) \gexec
GRANT USAGE ON SCHEMA public TO hris_app;
SQL
done
