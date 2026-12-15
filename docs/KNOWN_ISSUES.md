# Known Issues

_Last reviewed: 2026-12-04 (branch `feat/phase-03-sprint-1`, after PR #5)._

## Not verified yet (needs the user's machine)
- `docker compose up --build`: verified on 2026-12-04 for `mysql`, `redis` and `api` on Docker Desktop (Windows), including the full API test suite on that MySQL. `minio/mc` and `minio/minio` were removed from Docker Hub (and quay.io now needs an account); compose now uses **Silo** (`pgsty/silo` + `pgsty/mc`, pinned `RELEASE.2026-11-12T00-00-00Z`), a community-maintained MinIO fork — verified 2026-12-07 on Docker Desktop: bucket, per-prefix anonymous read and `incoming/` expiry are set up; the upload → finalize flow through the app has not been exercised against Silo yet. Risk: a community fork could be taken down (trademark); the S3 API is standard, so another S3-compatible store can replace it without Go changes.
- Flutter on a device/emulator/browser: CI (analyze + 47 tests + contract test) passes, but no human UI pass after the `main` UI merge.
- PowerShell scripts (`setup-env.ps1`, `db-backup.ps1`, `db-restore.ps1`) have not been executed.
- The `minio-init` compose service (creates `tep-media`; anonymous read only on `post_image/`, `avatar/`, `listing_image/`; `incoming/` expires after 1 day via `mc ilm rule add`) and the S3 wiring of the `api` service (`S3_INTERNAL_ENDPOINT`) were written without a Docker daemon and are untested. The finalize flow itself is tested against a SigV4-verifying fake S3.
- Listing image upload is API-only: the Flutter partner form still takes an image URL (no image picker yet). `POST /v1/media/presign` (purpose `listing_image`) returns an `uploadUrl` into `incoming/` for approved partners, staff and admin; `POST /v1/media/finalize` then returns the `publicUrl`.
- The Flutter admin pages (payments, analytics, coupons, FAQs, destinations, reports, settings) and the moderator portal were written without a Flutter SDK; only CI has compiled them.

- New screens from PR #5 (flights, create trip, trip detail, add activity) passed widget tests and CI but have had no manual pass on a device/emulator/browser yet.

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
- Session persistence (2026-12-08): the refresh token is kept in OS secure storage (`flutter_secure_storage`: Keychain, Android Keystore, Windows Credential Locker, libsecret) and the app signs back in silently at start; the access token stays in memory. **Web keeps both in memory on purpose** (the plugin's web backend is experimental and lives in localStorage), so a browser reload still asks for login. Linux desktop builds need `libsecret-1-dev`; running on Linux needs a keyring (gnome-keyring/KWallet). Not yet checked on a real Android/iOS device.
- Go test coverage (2026-12-02, in-memory + MySQL runs merged by `scripts/coverage_gate.py`): api 84.5% (in-memory alone 65.8%), auth 93.6%, config 87.8%, db ≈96% after 2026-12-07 (estimate from the in-memory run with the real driver; the authoring sandbox only had a stub driver and measured 78.6% without `Open`), httpx 99.1%, media 88.4%, objstore 89.4%, stripe 94.6% — all 8 packages at the 80% target once CI confirms the db figure. CI enforces per-package floors and needs both runs. `staticcheck` is not in CI yet.

## Environments
- No BETA or PRODUCTION deployment exists or is claimed.

## Decisions from the sabai_app port (2026-12-04)
- Orange theme only: the light/dark/system theme selector from `sabai_app` was intentionally not ported; the Settings screen still shows the pre-existing "dark mode in a later version" row.
- Flights have no departure time in the catalogue, so the "earliest departure" sort became "top rated"; routes are parsed from the listing name (`BKK → HKT …`) until listings get structured flight fields.
- Activities can be added but not edited, reordered or removed one by one (same as `sabai_app`); `trip_day_items` rows have no id in the API yet.
- `loadTrips` (SQL) now reads days for every trip (one extra query per trip, as before only for AI trips). Fine for current list sizes; batch it if trip lists grow.

