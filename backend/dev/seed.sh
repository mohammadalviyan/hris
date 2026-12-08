#!/bin/sh
# Dev only: load the national holidays and cuti bersama of backend/seed/holidays
# and create the demo tenant nusantara (http://nusantara.localhost:5173)
# through hrisctl, the same path operators use. Safe to rerun: the holidays
# import changes nothing the second time, and hrisctl exits with 3 when the
# slug already exists, which counts as done here.
#
# Run from the repo root after `make migrate`:  sh backend/dev/seed.sh
# Without exported variables it reads .env, or .env.example when .env is
# missing.
set -eu

root="$(cd "$(dirname "$0")/../.." && pwd)"
if [ -z "${DATABASE_OWNER_URL:-}" ]; then
  env_file="$root/.env"
  [ -f "$env_file" ] || env_file="$root/.env.example"
  set -a
  # shellcheck disable=SC1090
  . "$env_file"
  set +a
fi

cd "$root/backend"
# go run reports every non-zero exit as 1, so build the binary first to
# see hrisctl's own exit code.
bin="$(mktemp -d)/hrisctl"
trap 'rm -rf "$(dirname "$bin")"' EXIT
go build -o "$bin" ./cmd/hrisctl
for f in "$root"/backend/seed/holidays/*.csv; do
  "$bin" holidays import --file "$f"
done

status=0
"$bin" tenant create \
  --slug nusantara \
  --name "PT Nusantara Teknologi" \
  --admin-email admin@nusantara.test || status=$?

case "$status" in
  0) ;;
  3) echo "seed: tenant nusantara already exists, nothing to do" ;;
  *) exit "$status" ;;
esac

echo "seed: to use the Saya menu (clock-in, face enrollment) as the Super Admin,"
echo "      create an employee with email admin@nusantara.test in the app, then run"
echo "      cd backend && go run ./cmd/hrisctl user link-employee --slug nusantara --email admin@nusantara.test"
