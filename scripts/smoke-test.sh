#!/usr/bin/env bash
# Post-deploy smoke test for a running TEP API (staging rehearsal, staging, later production).
# Writes only a throwaway traveler account, which it deletes again at the end. Needs only bash + curl.
#
#   scripts/smoke-test.sh https://api.staging.example.com
#   SMOKE_ORIGIN=https://absmart-350e5.web.app scripts/smoke-test.sh https://api.staging.example.com
#   CURL_EXTRA=-k scripts/smoke-test.sh https://api.localhost:8443      # Caddy internal CA (local rehearsal / CI)
#
# Env: SMOKE_AUTH=false skips the register/login/delete round trip,
#      SMOKE_ORIGIN (an origin from CORS_ALLOWED_ORIGINS, to check browser access), CURL_EXTRA (extra curl flags).
set -uo pipefail
BASE="${1:?usage: scripts/smoke-test.sh <api base url>}"; BASE="${BASE%/}"
read -r -a XTRA <<< "${CURL_EXTRA:-}"
fails=0; n=0
ok()   { n=$((n+1)); echo "  ok   $1"; }
fail() { n=$((n+1)); fails=$((fails+1)); echo "  FAIL $1" >&2; }
# req METHOD PATH [curl args...] -> sets CODE, BODY, HDRS
req() {
  local m="$1" p="$2"; shift 2
  local h; h="$(mktemp)"
  BODY="$(curl -sS --max-time 15 "${XTRA[@]}" -X "$m" -D "$h" -o - -w '\n%{http_code}' "$@" "$BASE$p" 2>/dev/null)"
  CODE="${BODY##*$'\n'}"; BODY="${BODY%$'\n'*}"; HDRS="$(tr -d '\r' < "$h")"; rm -f "$h"
}
hdr() { grep -i "^$1:" <<< "$HDRS" | head -1 | cut -d' ' -f2- ; }

echo "Smoke test: $BASE"

# 1) liveness + readiness (MySQL and Redis must both be ok)
for i in $(seq 1 30); do req GET /health/live; [ "$CODE" = 200 ] && break; sleep 2; done
[ "$CODE" = 200 ] && ok "GET /health/live 200" || fail "GET /health/live -> $CODE"
req GET /health/ready
if [ "$CODE" = 200 ] && grep -q '"mysql":"ok"' <<< "$BODY" && grep -q '"redis":"ok"' <<< "$BODY"; then
  ok "GET /health/ready mysql+redis ok ($(grep -o '"version":"[^"]*"' <<< "$BODY"))"
else fail "GET /health/ready -> $CODE $BODY"; fi

# 2) security headers (HSTS only expected over https)
[ "$(hdr X-Content-Type-Options)" = nosniff ] && ok "X-Content-Type-Options: nosniff" || fail "X-Content-Type-Options missing"
[ "$(hdr X-Frame-Options)" = DENY ] && ok "X-Frame-Options: DENY" || fail "X-Frame-Options missing"
if [[ "$BASE" == https://* ]]; then
  [ -n "$(hdr Strict-Transport-Security)" ] && ok "Strict-Transport-Security set" || fail "HSTS missing over https"
fi
[ -z "$(hdr Access-Control-Allow-Origin)" ] && ok "no CORS header without Origin" || fail "CORS header sent without Origin"

# 3) public catalog reads from MySQL
req GET "/v1/catalog/destinations"
[ "$CODE" = 200 ] && grep -q '"items":\[{' <<< "$BODY" && ok "GET /v1/catalog/destinations has rows" || fail "destinations -> $CODE"
req GET "/v1/catalog/listings?limit=5"
[ "$CODE" = 200 ] && ok "GET /v1/catalog/listings 200" || fail "listings -> $CODE"

# 4) auth: protected route rejects anonymous; a throwaway traveler registers, reads /v1/me, then deletes itself.
#    (Staging has no public demo passwords: the Go demo accounts are seeded only when APP_ENV=dev.)
req GET /v1/me
[ "$CODE" = 401 ] && ok "GET /v1/me without token 401" || fail "GET /v1/me anonymous -> $CODE (expected 401)"
if [ "${SMOKE_AUTH:-true}" = true ]; then
  EMAIL="smoke-$(date +%s)-$RANDOM@example.com"; PASS="Smoke-$RANDOM-$RANDOM-pass"
  req POST /v1/auth/register -H 'Content-Type: application/json' \
    --data-binary "{\"email\":\"$EMAIL\",\"password\":\"$PASS\",\"firstName\":\"Smoke\",\"lastName\":\"Test\"}"
  [ "$CODE" = 201 ] || [ "$CODE" = 200 ] && ok "POST /v1/auth/register $CODE" || fail "register -> $CODE $BODY"
  req POST /v1/auth/login -H 'Content-Type: application/json' --data-binary "{\"email\":\"$EMAIL\",\"password\":\"$PASS\"}"
  TOKEN="$(grep -o '"accessToken":"[^"]*"' <<< "$BODY" | cut -d'"' -f4)"
  if [ "$CODE" = 200 ] && [ -n "$TOKEN" ]; then
    ok "POST /v1/auth/login 200"
    req GET /v1/me -H "Authorization: Bearer $TOKEN"
    [ "$CODE" = 200 ] && grep -q "\"$EMAIL\"" <<< "$BODY" && ok "GET /v1/me with token 200" || fail "GET /v1/me with token -> $CODE"
    req DELETE /v1/me -H "Authorization: Bearer $TOKEN"
    [ "$CODE" = 204 ] && ok "DELETE /v1/me 204 (smoke account removed)" || fail "cleanup DELETE /v1/me -> $CODE"
  else fail "login as the smoke account -> $CODE"; fi
fi

# 5) browser access from the staging web origin (CORS allowlist), and refusal for others
if [ -n "${SMOKE_ORIGIN:-}" ]; then
  req OPTIONS /v1/auth/login -H "Origin: $SMOKE_ORIGIN" -H 'Access-Control-Request-Method: POST'
  [ "$CODE" = 204 ] && [ "$(hdr Access-Control-Allow-Origin)" = "$SMOKE_ORIGIN" ] && ok "CORS preflight allowed for $SMOKE_ORIGIN" || fail "CORS preflight for $SMOKE_ORIGIN -> $CODE"
  req OPTIONS /v1/auth/login -H 'Origin: https://not-allowed.invalid' -H 'Access-Control-Request-Method: POST'
  [ -z "$(hdr Access-Control-Allow-Origin)" ] && ok "CORS refused for an unknown origin" || fail "CORS allowed an unknown origin"
fi

echo "smoke: $((n-fails))/$n passed"
[ "$fails" -eq 0 ]
