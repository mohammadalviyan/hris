#!/bin/sh
# Dev only, one-off: remove the tenants that integration tests left in the
# dev database before the tests got their own database (hris_test).
#
#   sh backend/dev/purge-test-tenants.sh         # dry run: counts per table
#   sh backend/dev/purge-test-tenants.sh --yes   # delete, in one transaction
#
# Guards:
#   - Only slugs made by dbtest.RandomSlug match: test-<12 hex digits>.
#     nusantara and every other tenant stay.
#   - psql runs inside the local docker compose postgres container, so only
#     the local dev database (POSTGRES_DB, or PURGE_DB) can be reached.
#   - APP_ENV must be development; without --yes nothing is changed.
#
# Deleting sets session_replication_role=replica for the transaction
# (superuser: hris_owner in the dev container) to get past the append-only
# trigger of audit_logs and the ON DELETE RESTRICT foreign keys. Every row
# whose tenant_id matches is deleted from every table in schema public, so
# no row is left pointing at a deleted tenant.
#
# Run from anywhere; reads .env, or .env.example when .env is missing.
set -eu

yes=0
case "${1:-}" in
  "") ;;
  --yes) yes=1 ;;
  *) echo "usage: sh backend/dev/purge-test-tenants.sh [--yes]" >&2; exit 2 ;;
esac

root="$(cd "$(dirname "$0")/../.." && pwd)"
env_file="$root/.env"
[ -f "$env_file" ] || env_file="$root/.env.example"
set -a
# shellcheck disable=SC1090
. "$env_file"
set +a

if [ "${APP_ENV:-}" != "development" ]; then
  echo "purge-test-tenants: APP_ENV is '${APP_ENV:-}', not development; refusing" >&2
  exit 1
fi
db="${PURGE_DB:-$POSTGRES_DB}"

cd "$root"
echo "purge-test-tenants: database $db in the docker compose postgres container"
docker compose exec -T postgres psql -X -q -v ON_ERROR_STOP=1 \
  --username "$POSTGRES_USER" --dbname "$db" -v do_delete="$yes" <<'SQL'
\pset footer off
BEGIN;

CREATE TEMP TABLE purge_tenants ON COMMIT DROP AS
  SELECT id, slug FROM tenants WHERE slug ~ '^test-[0-9a-f]{12}$';

SELECT count(*) AS test_tenants,
       (SELECT count(*) FROM tenants) - count(*) AS tenants_kept
FROM purge_tenants;

-- Rows per table that belong to the matching tenants.
SELECT coalesce(
         string_agg(format(
           'SELECT %L AS table_name, count(*) AS rows FROM %I.%I WHERE tenant_id IN (SELECT id FROM purge_tenants)',
           c.relname, n.nspname, c.relname), ' UNION ALL ' ORDER BY c.relname),
         'SELECT NULL AS table_name, 0 AS rows')
       || ' ORDER BY 1'
FROM pg_class c
JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = 'public'
JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
WHERE c.relkind IN ('r', 'p') AND NOT c.relispartition
\gexec

\if :do_delete
  SET LOCAL session_replication_role = replica;
  SELECT format('DELETE FROM %I.%I WHERE tenant_id IN (SELECT id FROM purge_tenants)', n.nspname, c.relname)
  FROM pg_class c
  JOIN pg_namespace n ON n.oid = c.relnamespace AND n.nspname = 'public'
  JOIN pg_attribute a ON a.attrelid = c.oid AND a.attname = 'tenant_id' AND NOT a.attisdropped
  WHERE c.relkind IN ('r', 'p') AND NOT c.relispartition
  \gexec
  DELETE FROM tenants WHERE id IN (SELECT id FROM purge_tenants);
  COMMIT;
  SELECT count(*) AS tenants_left FROM tenants;
\else
  ROLLBACK;
  \echo 'dry run: nothing deleted; rerun with --yes to delete these rows'
\endif
SQL
