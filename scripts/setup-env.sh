#!/usr/bin/env bash
# Creates .env from .env.example with cryptographically random secrets.
# Usage: scripts/setup-env.sh [--force]            .env.example         -> .env          (local DEV)
#        scripts/setup-env.sh --staging [--force]  .env.staging.example -> .env.staging  (on the staging host)
# Refuses to overwrite an existing file without --force.
set -euo pipefail
cd "$(dirname "$0")/.."

SRC=.env.example; DST=.env; FORCE=
for a in "$@"; do
  case "$a" in
    --staging) SRC=.env.staging.example; DST=.env.staging ;;
    --force) FORCE=1 ;;
    *) echo "unknown option: $a" >&2; exit 2 ;;
  esac
done

if [[ -f "$DST" && -z "$FORCE" ]]; then
  echo "$DST already exists — nothing changed (use --force to regenerate; this also invalidates existing DB volumes' passwords)." >&2
  exit 1
fi

# Alphanumeric only: safe inside the MySQL DSN, docker compose interpolation and shell quoting.
gen() { LC_ALL=C tr -dc 'A-Za-z0-9' </dev/urandom 2>/dev/null | head -c "$1"; }   # tr's broken-pipe notice is expected

umask 077
sed \
  -e "s/^JWT_SECRET=__GENERATE__/JWT_SECRET=$(gen 64)/" \
  -e "s/^MYSQL_PASSWORD=__GENERATE__/MYSQL_PASSWORD=$(gen 32)/" \
  -e "s/^MYSQL_ROOT_PASSWORD=__GENERATE__/MYSQL_ROOT_PASSWORD=$(gen 32)/" \
  -e "s/^MINIO_ROOT_USER=__GENERATE__/MINIO_ROOT_USER=tep$(gen 10)/" \
  -e "s/^MINIO_ROOT_PASSWORD=__GENERATE__/MINIO_ROOT_PASSWORD=$(gen 32)/" \
  "$SRC" > "$DST"

echo "Created $DST with generated secrets (git-ignored)."
if [[ "$DST" = .env.staging ]]; then
  echo "Next: set API_DOMAIN / MEDIA_DOMAIN / CORS_ALLOWED_ORIGINS in .env.staging, then scripts/deploy-staging.sh"
else
  echo "Next:  docker compose up --build   then   curl http://localhost:8080/health/ready"
fi
