# Staging (BETA) runbook

Staging runs the same API image as production will, with `APP_ENV=beta`, its own secrets, synthetic data only and
**Stripe in test mode only**. Nothing here touches production. Deploying to a real host still needs the owner's go-ahead.

```
Internet ──443/80──▶ Caddy (TLS, Let's Encrypt) ──▶ api:8080 ──▶ mysql:3306, redis:6379, minio:9000
                         └── MEDIA_DOMAIN ─────────▶ minio:9000 (presigned uploads / public images)
```
Only Caddy publishes ports. MySQL, Redis, storage and the API are reachable only on the private compose network.

## Files
| File | Purpose |
|---|---|
| `docker-compose.staging.yml` | the stack (project name `tep-staging`) |
| `deploy/staging/Caddyfile` | TLS + reverse proxy for `API_DOMAIN` and `MEDIA_DOMAIN` |
| `.env.staging.example` | settings template; the real `.env.staging` lives only on the host (git-ignored) |
| `scripts/deploy-staging.sh` | preflight → backup → build → start → smoke test; `--check`, `--rollback` |
| `scripts/smoke-test.sh` | post-deploy checks against any API URL (bash + curl only) |

## 1. Host prerequisites (once)
- Linux VM (2 vCPU / 4 GB RAM is enough), Docker Engine + Compose v2, ports 80 and 443 open, everything else closed.
- DNS: `API_DOMAIN` and `MEDIA_DOMAIN` (A/AAAA records) point at the VM, so Caddy can get certificates.
- A clone of this repository on the host.

## 2. Configure (once)
```bash
scripts/setup-env.sh --staging        # .env.staging with fresh random secrets (refuses to overwrite)
nano .env.staging                     # API_DOMAIN, MEDIA_DOMAIN, CORS_ALLOWED_ORIGINS; optional Stripe TEST keys
scripts/deploy-staging.sh --check     # validates everything, starts nothing
```
- `CORS_ALLOWED_ORIGINS`: the https origin(s) of the staging web build (default: the Firebase Hosting site). The API
  refuses wildcards, paths and plain http outside dev.
- Payments: leave `MOCK_PAYMENT=true` for the mock provider, or set `STRIPE_SECRET_KEY=sk_test_…` and
  `STRIPE_WEBHOOK_SECRET=whsec_…` (Stripe dashboard in test mode, webhook URL
  `https://<API_DOMAIN>/v1/webhooks/payments/stripe`). Live keys are refused by both the script and the API.
- There are no demo logins on staging (they are seeded only in dev). Testers register their own accounts; create
  partner/staff/admin test accounts by promoting a registered user from an admin account.

## 3. Deploy / update
```bash
git pull --ff-only
scripts/deploy-staging.sh
```
What it does, in order: refuses `__GENERATE__` values, live Stripe keys and example domains → validates the compose
file → builds the API image (keeps the old one as `tep-api:staging-previous`) → runs the API's own config validation
(`api -check-config`) → **backs up MySQL** to `backups/staging/` (skipped on the very first deploy) → starts the stack
and waits for health checks → prepares the media bucket → runs `scripts/smoke-test.sh`.

The smoke test checks health (MySQL + Redis), security headers and HSTS, catalog reads, that `/v1/me` refuses anonymous
calls, a register → login → `/v1/me` → delete round trip with a throwaway account, and CORS for the first allowed origin.

## 4. Rollback
```bash
scripts/deploy-staging.sh --rollback          # previous API image back, then re-check:
scripts/smoke-test.sh https://<API_DOMAIN>
```
Migrations are forward-only. If the failed release changed the schema, also restore the backup taken just before it:
```bash
DC="docker compose -f docker-compose.staging.yml --env-file .env.staging -p tep-staging"
$DC stop api
gunzip -c backups/staging/tep-<timestamp>.sql.gz | $DC exec -T -e MYSQL_PWD="<MYSQL_ROOT_PASSWORD>" mysql mysql -uroot tep
$DC start api
```
(Restoring overwrites staging data written after the backup. Staging only, never production.)

## 5. Everyday commands
| Task | Command |
|---|---|
| Status | `$DC ps` |
| API / proxy logs | `$DC logs -f --tail 100 api caddy` |
| Manual backup | `$DC exec -T -e MYSQL_PWD=… mysql mysqldump -uroot --single-transaction tep \| gzip > backups/staging/manual.sql.gz` |
| Stop (keeps data) | `$DC down` |
| Wipe staging completely (destroys data and certificates) | `$DC down -v` |

## 6. Verified in CI
The `staging` job in `.github/workflows/ci.yml` rehearses this runbook on every push: it creates `.env.staging` with
`*.localhost` domains (Caddy's internal CA on :8443), checks that the preflight refuses a live key, an ungenerated secret,
the example domain and a wildcard CORS origin, then runs a first deploy, a redeploy with backup and a rollback, each
followed by the smoke test, and confirms that only Caddy publishes ports.

## Not covered yet
- Provisioning the VM and DNS (manual; needs the owner's cloud account and approval).
- A staging web build pointed at the staging API (`flutter build web --dart-define=API_MODE=http --dart-define=API_BASE_URL=https://<API_DOMAIN>`), deployed to its own Firebase Hosting channel.
- Off-host copies of `backups/staging/` and monitoring/alerting (P7).
