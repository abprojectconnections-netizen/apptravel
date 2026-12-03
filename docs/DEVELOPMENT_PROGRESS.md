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
