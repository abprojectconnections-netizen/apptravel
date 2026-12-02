# Known Issues

_Last reviewed: 2026-11-22 (branch `feat/phase-03-sprint-1`)._

## Not verified yet (needs the user's machine)
- `docker compose up --build` on a real Docker daemon (the authoring sandbox has no daemon). MySQL 8 was verified separately with the real API binary.
- Flutter on a device/emulator/browser: CI (analyze + 47 tests + contract test) passes, but no human UI pass after the `main` UI merge.
- PowerShell scripts (`setup-env.ps1`, `db-backup.ps1`, `db-restore.ps1`) have not been executed.
- The `minio-init` compose service (creates `tep-media`; anonymous read only on `post_image/`, `avatar/`, `listing_image/`; `incoming/` expires after 1 day via `mc ilm rule add`) and the S3 wiring of the `api` service (`S3_INTERNAL_ENDPOINT`) were written without a Docker daemon and are untested. The finalize flow itself is tested against a SigV4-verifying fake S3.
- Listing image upload is API-only: the Flutter partner form still takes an image URL (no image picker yet). `POST /v1/media/presign` (purpose `listing_image`) returns an `uploadUrl` into `incoming/` for approved partners, staff and admin; `POST /v1/media/finalize` then returns the `publicUrl`.
- The Flutter admin pages (payments, analytics, coupons, FAQs, destinations, reports, settings) and the moderator portal were written without a Flutter SDK; only CI has compiled them.

## Deferred by scope (`docs/requirements/mvp-scope.md`)
- Partner payouts / bank accounts (earnings are reported gross / commission / net only).
- Live chat (staff support uses tickets; live chat needs a WebSocket service).
- Real payment gateway, FCM push, S3 media lifecycle, external weather/LLM services (need credentials). Payment runs on a mock PSP + signed webhook.
- Map and weather use deferred integrations or external deep links.

## Technical debt
- Listing `imageUrl` still accepts any external https URL (not only finalized `listing_image/` keys); external images are not metadata-stripped and can be swapped by their host. Planned as its own change.
- Objects uploaded **before** the finalize flow (public prefixes, if any exist in an environment) were not re-processed and may still contain EXIF/GPS. A backfill job needs explicit approval because it rewrites stored media.
- Image processing runs in the API process (max 2 concurrent decodes, ≤50 MP); a separate worker would isolate it further.
- Firebase (2026-12-01): only Analytics is wired, web registration only. Android/iOS app registrations, an in-app analytics consent toggle (currently a build flag `ANALYTICS_ENABLED`), and FCM push (needs a server service account + VAPID key; `POST /v1/devices/push-tokens` exists but the app does not send tokens yet) are pending. Not compiled locally (no Flutter SDK in the authoring sandbox); CI `flutter analyze` + `flutter test` must confirm.
- PSP reconciliation (2026-12-01): new intents store the Stripe id (migration 0008) and are read directly; rows created before 0008 fall back to the Stripe Search API (eventually consistent ~1 min, not available for every account/region — verify on the real Stripe test account). The job runs in every API replica (safe: row locks + idempotent updates, but duplicate Stripe calls). Issues (amount mismatch, missing at Stripe) are only logged/returned — no alerting yet.
- `package:flutter/material.dart` is deprecated in the newest Flutter stable; CI runs `flutter analyze --no-fatal-infos` until the migration is done as its own change.
- Mock-mode traveler catalog is static (portal listing edits are not reflected to travelers in mock mode; HTTP mode is correct).
- Rate limiting is in-process (not Redis-backed); refresh-token reuse hardening is covered by tests but not by a Redis store.
- Secure token storage on devices is not implemented (tokens live in memory only).
- Go test coverage (in-memory run, 2026-12-01): api 65.8%, auth 93.6%, config 87.8%, db 17.1% (MySQL paths run in the MySQL CI step), httpx 99.1%, media 88.0%, objstore 87.1%, stripe 94.6% — 6/8 packages at the 80% target (auth/httpx raised 2026-12-02). Remaining gap: `internal/api` (handlers) and `internal/db`. CI now enforces per-package floors (`scripts/coverage_gate.py`, ratchet; raise floors as tests land). `staticcheck` is not in CI yet (could not be run in the authoring sandbox to triage existing findings).

## Environments
- No BETA or PRODUCTION deployment exists or is claimed.
