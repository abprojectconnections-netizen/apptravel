#!/usr/bin/env bash
# Deploys / updates the STAGING stack on the staging host (Linux + Docker Compose v2). Never touches production.
#
#   scripts/deploy-staging.sh              preflight → backup → build → start → smoke test
#   scripts/deploy-staging.sh --check      preflight only (config + secrets + compose file), changes nothing
#   scripts/deploy-staging.sh --rollback   put the previous API image back (database is NOT rolled back: see runbook)
#
# Reads .env.staging (create it with: scripts/setup-env.sh --staging). See docs/runbooks/staging.md.
# Env: SKIP_BACKUP=1 (first deploy / rehearsal only), SMOKE_CURL_EXTRA=-k (local rehearsal with Caddy's internal CA).
set -euo pipefail
cd "$(dirname "$0")/.."
ENV_FILE="${ENV_FILE:-.env.staging}"
DC=(docker compose -f docker-compose.staging.yml --env-file "$ENV_FILE" -p tep-staging)
MODE="${1:-deploy}"
step() { echo; echo "==> $*"; }
die()  { echo "ERROR: $*" >&2; exit 1; }

[ -f "$ENV_FILE" ] || die "$ENV_FILE not found (scripts/setup-env.sh --staging, then set the domains)"
val() { grep -E "^$1=" "$ENV_FILE" | tail -1 | cut -d= -f2- | sed -e 's/[[:space:]]*#.*$//' -e 's/[[:space:]]*$//'; }

if [ "$MODE" = --rollback ]; then
  step "Rollback: tep-api:staging-previous -> tep-api:staging"
  docker image inspect tep-api:staging-previous >/dev/null 2>&1 || die "no previous image (tep-api:staging-previous) on this host"
  docker tag tep-api:staging-previous tep-api:staging
  "${DC[@]}" up -d --no-build --wait api
  echo "API rolled back. Migrations are forward-only: if the failed release changed the schema, restore the"
  echo "pre-deploy backup as described in docs/runbooks/staging.md (section Rollback)."
  exit 0
fi

step "Preflight: $ENV_FILE"
SETTINGS="$(grep -v '^[[:space:]]*#' "$ENV_FILE")"     # values only: the template's comments mention sk_live_ themselves
grep -q '__GENERATE__' <<< "$SETTINGS" && die "$ENV_FILE still has __GENERATE__ values (scripts/setup-env.sh --staging)"
grep -Eq '(sk|rk|pk)_live_' <<< "$SETTINGS" && die "live Stripe keys found: staging is sandbox only (sk_test_ keys)"
for k in API_DOMAIN MEDIA_DOMAIN; do
  v="$(val "$k")"; [ -n "$v" ] || die "$k is empty"
  [[ "$v" == *staging.example.com ]] && die "$k is still the example value ($v)"
done
[ "$(val MOCK_PAYMENT)" = false ] && [ -z "$(val STRIPE_SECRET_KEY)" ] && die "MOCK_PAYMENT=false needs Stripe TEST keys"
echo "env file ok"
"${DC[@]}" config --quiet && echo "compose file ok"

step "Build API image (previous one kept as tep-api:staging-previous)"
docker image inspect tep-api:staging >/dev/null 2>&1 && docker tag tep-api:staging tep-api:staging-previous || true
"${DC[@]}" build api
"${DC[@]}" run --rm --no-deps api -check-config        # same validation the API runs at startup, before anything restarts

[ "$MODE" = --check ] && { echo; echo "Preflight passed. Nothing was started or changed (except the built image)."; exit 0; }

step "Backup before migrations"
if [ -n "${SKIP_BACKUP:-}" ]; then
  echo "SKIP_BACKUP set: no backup taken"
elif "${DC[@]}" ps --status running --services 2>/dev/null | grep -qx mysql; then
  mkdir -p backups/staging
  db="$(val MYSQL_DATABASE)"; db="${db:-tep}"
  f="backups/staging/$db-$(date +%Y%m%d-%H%M%S).sql.gz"
  "${DC[@]}" exec -T -e MYSQL_PWD="$(val MYSQL_ROOT_PASSWORD)" mysql \
    mysqldump -uroot --single-transaction --routines --triggers --events --hex-blob --set-gtid-purged=OFF --no-tablespaces \
    "$db" | gzip -9 > "$f"
  gzip -t "$f" && echo "backup ok: $f ($(wc -c < "$f") bytes)"
else
  echo "MySQL not running yet (first deploy): nothing to back up"
fi

step "Start / update the stack"
"${DC[@]}" up -d --wait --wait-timeout 300 mysql redis minio api caddy
"${DC[@]}" run --rm minio-init                         # one-shot, idempotent: bucket, public prefixes, upload expiry
"${DC[@]}" ps

step "Smoke test"
API_URL="https://$(val API_DOMAIN)$(val PUBLIC_PORT_SUFFIX)"
ORIGIN="$(val CORS_ALLOWED_ORIGINS | cut -d, -f1 | tr -d ' ')"
if CURL_EXTRA="${SMOKE_CURL_EXTRA:-}" SMOKE_ORIGIN="$ORIGIN" scripts/smoke-test.sh "$API_URL"; then
  echo; echo "Staging deploy OK: $API_URL"
else
  echo; echo "Smoke test FAILED. Logs: ${DC[*]} logs --tail 100 api caddy" >&2
  echo "Roll back the API image with: scripts/deploy-staging.sh --rollback" >&2
  exit 1
fi
