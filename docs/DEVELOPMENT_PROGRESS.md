# Development Progress

## Current baseline

- Repository: `Bas-travel/TEP`
- Branch reviewed: `main`
- Tracking branch: `origin/main`
- Git audit completed: no `force push`, no secrets, and no staged unrelated changes.
- Existing working-tree change: `apps/mobile-flutter/analysis_options.yaml` was preserved and not included in documentation baseline.
- Created prompt customization: `.github/prompts/travel-super-app.prompt.md`.

## Verified

- [x] Repository structure and technology stack reviewed.
- [x] OpenAPI and ERD documentation reviewed.
- [x] MVP scope, conventions, architecture, migration, security, and UI tokens reviewed.
- [x] Round 5 documentation findings recorded in `docs/review/doc-review-findings.md`.
- [x] Go API: `go test ./...` passed on Go 1.26.5.
- [x] `.env.example` contains placeholders only; `.env` is ignored.

## Documentation baseline status

- [x] OpenAPI contract baseline present.
- [x] ERD and migration additions present.
- [x] Sprint 1 acceptance document present.
- [ ] Final commit/push of documentation pending user authorization if commit/push scope is still required explicitly.

## Sprint 1 verification

- [x] Go API unit package suite passed locally.
- [ ] Docker Compose startup not yet verified; Docker daemon availability must be checked.
- [ ] Flutter analyzer/tests not yet re-run locally in this session.
- [ ] Flutter device/emulator UI validation pending.

## Verification update 2026-11-01

- [x] Flutter dependencies resolved.
- [x] `flutter analyze` completed with no issues.
- [x] `flutter test` passed: 26 tests passed and 5 tests skipped.
- [x] `python scripts/gen_seed.py --check` completed with no drift output.
- [x] Docker build succeeded for the API image and Redis/MinIO/MySQL containers started.
- [x] MySQL 8.0.46 reached `healthy`; Redis reached `healthy`.
- [ ] Full Compose API startup health smoke test is pending a final API-service retry and health curl.
- [ ] Flutter physical device/emulator test remains pending.

## Docker retry blocker

A first startup using the default host ports collided with an existing MinIO stack on `9000/9001`. A retry used isolated ports `3310`, `6381`, `9010`, and `9011`; MySQL subsequently reached `healthy`. No `.env` file was created and temporary DEV values were process variables only.

## Next actions

1. Commit documentation-only changes with an explicit meaningful message.
2. Push only the current `main` branch after final diff/secret review.
3. Run `docker compose config` and, when Docker is available, `docker compose up --build`.
4. Run Flutter `pub get`, `flutter analyze`, and `flutter test`.
5. Replace remaining placeholder/deferred screens only when their dependencies and authorization are available.

## Git baseline update 2026-11-01

- [x] Documentation commit `0043892` created on `main`.
- [x] Commit pushed to `origin/main` successfully.
- [x] No force push used.
- [x] No `.env` or secret file included.
- [ ] `apps/mobile-flutter/analysis_options.yaml` remains a separate uncommitted user change.
- [ ] `04.png` remains an untracked attachment and is not part of the repository baseline commit.

## Update 2026-11-22 (branch `feat/phase-03-sprint-1`, PR #2)
- [x] Role portals (partner / admin / staff) implemented end to end: migrations 0005, RBAC middleware, 32 portal endpoints, Flutter portals, tests, OpenAPI (90 operations).
- [x] `main` "ui ใหม่" merged; placeholder `role_shell.dart` / `portals_screen.dart` replaced by the functional portals.
- [x] Demo dataset (20-30 rows per module, migration 0006 + `demo_dataset.go`, `DEMO_DATASET=true`) verified on MySQL 8.
- [x] `.env` generation scripts, backup/restore scripts + runbook (bash round trip verified).
- [ ] Docker Compose on a real daemon; Flutter on device — pending on the user's machine.
- [ ] Roadmap P2-P7 (back-office completeness, payment sandbox, security hardening, QA >= 80% coverage, staging) — see `docs/implementation/roadmap.md`.

## Update 2026-12-01 (branch `feat/media-finalize-strip-metadata`)
- Added `POST /v1/media/finalize` and the `incoming/` upload area: photos are validated and stripped of EXIF/GPS before they become public (privacy fix — previously the original file, including location, was served as-is).
- New packages: `internal/media` (decode/orient/resize/re-encode), `internal/objstore` client (presigned get/put/delete) and `objstore/s3fake` (test double that verifies SigV4).
- Contract change: `/media/presign` no longer returns `publicUrl`; posts reject raw `incoming/` keys and other users' keys. No Flutter code used presign, so no client change was needed.
- Verified: `go vet`, `go test -race ./...` (all packages pass), `scripts/openapi_parity.py` (119/119). Not verified: compose `minio-init` policy/lifecycle commands (no Docker daemon).
## Update 2026-12-01 (branch `feat/firebase-analytics`)
- Flutter: optional Firebase Analytics behind an `Analytics` interface (`lib/core/analytics.dart`, `lib/core/firebase_env.dart`); config via `--dart-define-from-file=firebase.local.json` (git-ignored, template `firebase.example.json`). Default build and all existing tests run with `NoopAnalytics`.
- New tests: `test/firebase_env_test.dart`. Verification pending CI (no Flutter SDK locally); offline syntax check passed.
## Update 2026-12-01 (branch `feat/payment-reconcile`, roadmap P3)
- Stripe provider reconciliation for missed webhooks: background job every `PSP_RECONCILE_MINUTES` (default 5) and `POST /admin/v1/payments/psp-reconcile` (admin, audited). Applies only evidence from Stripe (paid + matching amount → succeeded; cancelled → failed; unpaid > 24 h → cancel at Stripe, then failed); ambiguous cases are reported and left pending.
- Stripe client: `FindByIntentID` (Search API, injection-safe id), `Cancel` (idempotent). Live-mode objects are still refused.
- Verified: `go vet`, `go test -race ./...` all pass; stripe package coverage 93.8%; 10 targeted mutants all caught; OpenAPI parity 119/119. Not verified: against the real Stripe test API (no test account yet — Stripe mock first, per decision).

## Update 2026-12-01 — migration 0008 (approved by the user)
- `payment_intents.provider_ref` + unique index + `(status, created_at)` index. Stripe id saved when the intent is created; reconciliation reads it with `GET /v1/payment_intents/{id}` (strongly consistent) and checks `metadata.intent_id` points back to the same intent; legacy rows use Search.
- Verified: full Go suite in memory **and on MySQL 8.0.46** (`TEP_TEST_MYSQL_DSN`); migration up/down/up on a database with rows; 5 targeted mutants caught; stripe package coverage 94.6%.

## Update 2026-12-01 (roadmap P4/P5 — CI gates)
- CI `api` job: `gofmt -l` must be empty; coverage profile + `scripts/coverage_gate.py` (per-package floors = coverage measured today, packages ≥80% must stay ≥80%, new packages need a floor) with the table in the job summary and `coverage.out` uploaded as an artifact.
- New CI job `vuln`: `golang/govulncheck-action@v1` on `services/api-go` (reachable vulnerabilities, stdlib included).
- Verified locally: `actionlint` (only the 2 pre-existing SC2034 warnings), gate passes on today's profile and fails on a coverage drop and on a new untested package (pipefail checked). Not verified: govulncheck itself (Go vuln DB unreachable from the authoring sandbox) — the first CI run is the real check and may report findings that need a Go/dependency bump.

## Update 2026-12-02 (branch `test/coverage-httpx-auth`)
- New tests: `internal/httpx/httpx_test.go` (JSON/problem writers, request-id propagation and replacement of over-long ids, panic recovery without leaking the panic value, access log, CORS only in dev incl. preflight, 1 MiB body limit) and `internal/auth/auth_more_test.go` (malformed/alg-none/re-signed/expired JWTs, malformed password hashes, salt uniqueness, opaque token entropy).
- Coverage: auth 74.5% → 93.6%, httpx 53.6% → 99.1%; gate floors raised to 93/99. 9 targeted mutants caught. No production code changed.

## Update 2026-12-02 (branch `ci/mysql-coverage`)
- The MySQL test run now writes `coverage-mysql.out` with `-coverpkg=./internal/...`; the gate merges it with the in-memory profile (a block is covered if either run covered it) and runs after the MySQL step. Floors raised: api 65 → 84, db 17 → 65. The gate fails if only the in-memory profile is supplied.
- Verified locally against MySQL 8.0.46; actionlint unchanged (2 pre-existing SC2034).
## Update 2026-12-02 (branch `feat/firebase-hosting-preview`)
- Flutter web → Firebase Hosting **preview channels** per PR (`.github/workflows/web-preview.yml`, `apps/mobile-flutter/firebase.json`, `.firebaserc` → `absmart-350e5`). Mock API, analytics off, 7-day expiry, security headers + noindex. No live-channel deploy; production stays disabled until approved.
- Needs the GitHub secret `FIREBASE_SERVICE_ACCOUNT_ABSMART_350E5` (setup in `apps/mobile-flutter/README.md`); without it the build runs and the deploy is skipped.

## Update 2026-12-04 (PR #5 `feat/orange-port-ab`, merged into `feat/phase-03-sprint-1` as `1475022`)
- Ported the remaining `sabai_app` features (local-only app, green theme) into `apps/mobile-flutter`, keeping the "Sunset Journey" orange theme only. `sabai_app` itself was not brought into the repository.
- Mobile: theme lock test (`test/theme_lock_test.dart` fails if the orange tokens change or `TepApp` stops using `TepTheme`); flights screen (sandbox notice, origin/destination, cheapest / top-rated); Google Maps deep links (listing detail, per activity, whole-day route, max 10 stops); plan a trip by hand (name, destination, start date, 1..60 days) with trip detail, add activity (day, text, place, start/end time) and delete; optional start date in the AI planner.
- API: migration 0009 (additive: `saved_trips.name`, `saved_trips.start_date`, `trip_day_items.end_time_label`); `POST /v1/trips/saved` takes `name`/`startDate` (manual trips 1..60 days, ai/community stay 1..14); new `DELETE /v1/trips/saved/{tripId}` and `POST /v1/trips/saved/{tripId}/items`; itinerary days carry their `day` number. OpenAPI parity 122/122.
- Fix: `TestPSPReconcileRepairsMissedWebhooks` was flaky on Windows (`time.Now().UnixNano()` repeated as an Idempotency-Key on the coarse clock); keys now come from a counter.
- Verified: Windows — `flutter analyze` (2 pre-existing infos only) and `flutter test`; `go test ./...` in memory. CI on PR #5 — all 10 checks green, including the Go suite and migration 0009 on MySQL 8, Flutter analyze/test, the Flutter↔Go contract test (new trips round trip), govulncheck and the Firebase web preview.
- Not verified: a human UI pass on a device/emulator of the new screens; the map deep links open an external app, which tests do not exercise.

## Update 2026-12-04 — roadmap P1: local Docker stack verified on the user's Windows machine
- `scripts/setup-env.ps1` created `.env`; `docker compose up --build -d mysql redis api` built the API image and started MySQL 8.0, Redis 7 and the API (all three `healthy`).
- `/health/ready` → `{"checks":{"mysql":"ok","redis":"ok"},"status":"ok"}`; the API applied migrations `0001`–`0009_trip_planning` on a fresh volume; demo login + `GET /v1/trips/saved` returned 200 (12 demo trips).
- Full `internal/api` suite on that MySQL (separate `tep_test` database, `-timeout 40m -v`): **50/50 top-level tests passed** in 1025 s (Docker Desktop on Windows is ~5x slower than CI; the default 10-minute `go test` timeout is too short there).
- Port clashes with other local stacks were solved through `.env` only (`API_PORT=8081`, `MYSQL_PORT=3317`, `REDIS_PORT=6389`).
- Not verified: MinIO / `minio-init` — `minio/mc` (and `minio/minio`) are no longer pullable from Docker Hub, so object storage did not start. Replacement image is pending a decision. Backup/restore round trip (rest of P1) not run yet.

## Update 2026-12-07 — roadmap P5 (written while the user's machine was offline; not run anywhere yet)
- `internal/db` tests without MySQL: stdlib fake `database/sql` driver for `Migrate` (order, seed skip, idempotent reruns, every error path) and a fake RESP server for `PingRedis`; coverage gate floor for `internal/db` 65 → 90 (in-memory run with the real driver estimated ≈96%; the sandbox stub driver measured 78.6% without `Open`). CI confirms the real number.
- E2E: `apps/mobile-flutter/integration_test/app_e2e_test.dart` drives the real app (`HttpApiClient`) against a running API — book + pay with Wallet → My Bookings; plan a trip by hand → add activity → delete (asserts the orange app bar); flights from the API; logout. New CI job `e2e` runs it on a Linux desktop build under `xvfb-run`. First real run will be on the PR.
- Object storage: compose switched to Silo (`pgsty/silo`, `pgsty/mc`, pinned `RELEASE.2026-11-12T00-00-00Z`). Verified on Docker Desktop (Windows) 2026-12-07: images pull, `/minio/health/live` → 200 (`Server: Silo`), `minio-init` creates `tep-media`, sets `post_image/`, `avatar/`, `listing_image/` to anonymous download and adds the `incoming/` 1-day expiry. The init script used `grep`, which the `pgsty/mc` image does not ship; replaced by a shell `case` so the rule stays idempotent.
- Measured on Windows with the real driver: `internal/db` coverage **95.7%** (gate floor 90). `flutter analyze` clean with the new `integration_test/` (2 pre-existing infos).

## Update 2026-12-07 — roadmap P1 closed: backup/restore drill
- `scripts/db-backup.ps1` → `backups/tep-20261204-234101.sql.gz`; `scripts/db-restore.ps1 -Target tep_restore_check` → `restore ok`; row counts of all **40 tables identical** (`differences=0`); a second restore without `-Yes` was refused (`already has 40 tables`). Scratch database dropped afterwards.
- Remaining P1 note: the API container did not start on this machine in the last run only because port 8081 had been taken by another program meanwhile (not an app fault); pick a free `API_PORT`.

## Update 2026-12-08 — PR #6 merged (`c25c449`); roadmap P4: session persistence (in progress)
- PR #6 CI: all 7 checks green; the first E2E run found a real bug (Flights asked for `limit=100`, API max 50 → 422) — fixed, mock client now enforces 1..50.
- P4 secure token storage: `TokenStore` (`MemoryTokenStore` / `SecureTokenStore`), refresh token persisted after login/register/refresh and cleared on logout or a refused refresh (kept on a network error); `restoreSession()` at app start with a splash; refresh is single-flight so parallel 401s cannot reuse a rotated token (the API revokes the family on reuse). Tests: `test/session_restore_test.dart` (fake auth server with rotation). Web stays memory-only by decision.


## Update 2026-12-15 — PR #7 merged (`0d5da81`, P4 session persistence); roadmap P6: staging (prepared, not deployed)
- `docker-compose.staging.yml` (`APP_ENV=beta`): Caddy terminates TLS and is the only service with public ports; MySQL, Redis, Silo and the API stay on the private network. `deploy/staging/Caddyfile` serves `API_DOMAIN` and `MEDIA_DOMAIN` (presigned uploads keep their Host header).
- API: `CORS_ALLOWED_ORIGINS` allowlist outside dev (https only, exact origins, `Vary: Origin`), validated at startup; `api -check-config` validates the environment and exits (deploy preflight).
- `scripts/deploy-staging.sh`: refuses `__GENERATE__` values, live Stripe keys and example domains → build (previous image kept) → `-check-config` → MySQL backup → `up --wait` → bucket init → smoke test; `--check` and `--rollback`. `scripts/setup-env.sh --staging` creates `.env.staging`.
- `scripts/smoke-test.sh`: health (MySQL+Redis), security headers/HSTS, catalog, 401 for anonymous `/v1/me`, register → login → `/v1/me` → delete with a throwaway account, CORS allow/deny.
- Finding: Go demo logins are seeded only in dev, so staging has no shared demo passwords; the smoke test registers and deletes its own account.
- CI job `staging` rehearses the whole runbook (preflight refusals, first deploy, redeploy with backup, rollback). Runbook: `docs/runbooks/staging.md`.

## Update 2026-12-23 — UI consistency pass (Sunset Journey design system)
- One main-menu layout for every shell: `TepAdaptiveNav` (`lib/ui/widgets/adaptive_nav.dart`) — bottom bar on phones, rail with the TEP mark from 840 px. The back-office portals (partner/staff/admin/moderator) now get the desktop rail too, with outlined/filled icon pairs like the traveler app.
- Theme (`lib/core/theme.dart`): outlined/text button, FAB, card, dialog, bottom sheet, snackbar, tab bar, rail and nav-bar label themes; `TepRadius` scale; `TepButtons` variants (`danger`, `dangerOutlined`, `onBrand`, `compact(...)`) replace ad-hoc `styleFrom` calls (button heights were 38/40/46/50/52, outlined buttons were pill-shaped).
- One badge: `Pill` moved to `widgets/common.dart`; `StatusBadge` and portal pills share `TepColors.tone` (pending states now use the AA-readable warning colour instead of yellow text).
- Off-brand blue/green/purple gradients (listing thumbnails, destination cards, community image, listing header) replaced by the Sunset palette (`TepColors.sunset(id)`). Destination `gradientCss` from data is no longer used for display.
- KPI grids: fixed tile height and max width (2 columns on phones, 4 on desktop, no oversized cards).
- Tests: `test/design_system_test.dart` (tones, palette, button scale, portal rail). `flutter analyze` no errors; `flutter test` 90 passed, 7 skipped (Flutter 3.50.4 in the cloud sandbox).
