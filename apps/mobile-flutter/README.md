# apps/mobile-flutter — Sabai jai Travel (Sprint 1)

Flutter client that follows the product board (`docs/ux/board-mapping.md`). It talks to the backend only through
`lib/data/api_client.dart`, with two interchangeable implementations:

| `API_MODE` | Implementation | Needs backend? |
|------------|----------------|----------------|
| `mock` (default) | `MockApiClient` — in-memory, same business rules as the API (3 % fee, `WELCOME10`, wallet) | No |
| `http` | `HttpApiClient` → `services/api-go` | Yes (`docker compose up`) |

## Screens in Sprint 1 (board ids)
Login/Register · Home 1.1 · Search 1.2–1.3 (type chips, destination filter, paging) · Listing detail 1.4/1.13 ·
Booking 1.5–1.9 (date, quantity, coupon, price, PromptPay/card/Wallet, success) · My bookings 1.10 · Booking detail + cancel 1.11 ·
Wallet 1.19 (top-up, history) · Profile 1.20 · Help center 1.23.

Deferred (see `docs/requirements/mvp-scope.md`): flights seat selection, tickets/pass, map, weather, messages, community, AI planner, Partner/Admin/Staff portals.

## Run
```bash
cd apps/mobile-flutter
flutter create --platforms=android,ios .   # once: generates android/ ios/ (git-ignored)
flutter pub get
flutter run                                 # mock mode, login demo@tep.dev / Passw0rd!

# against the real API (Android emulator reaches host via 10.0.2.2)
docker compose up --build                   # from repo root
flutter run --dart-define=API_MODE=http --dart-define=API_BASE_URL=http://10.0.2.2:8080
```

## Firebase Analytics (optional)
Firebase is **off** unless the build carries a config for the current platform *and* `ANALYTICS_ENABLED=true`.
Values come from a git-ignored file, never from source:

```bash
cp firebase.example.json firebase.local.json        # fill in from Firebase console → Project settings → Your apps
flutter create --platforms=web .                    # once (web/ is git-ignored)
flutter run -d chrome --dart-define-from-file=firebase.local.json
```

- Each platform needs its **own** app registration (Web, Android, iOS have different `appId`s). A web config is never used on Android/iOS — those builds simply run without analytics until `FIREBASE_ANDROID_*` / `FIREBASE_IOS_*` are filled.
- Only the internal numeric user id is sent (`setUserId`), never email/phone/name. Events today: `login`, `sign_up`.
- Before enabling in staging/production: restrict the API key (Google Cloud → Credentials → HTTP referrers / app restrictions), enable App Check, and show the privacy notice / consent required by PDPA.

## Test
```bash
flutter analyze
flutter test                                              # models, MockApiClient rules, widget journey
TEP_API_URL=http://127.0.0.1:8080 flutter test test/integration   # contract vs a running Go API
```

`lib/data/mock_fixtures.dart` is generated from the same seed as the Go API: `python3 scripts/gen_seed.py`.

## Known limits
- Tokens are kept in memory only (secure storage + auto-login: Sprint 2).
- Listing images: API has no media yet, so the UI renders typed gradient thumbnails (`imageUrl` is honoured when present).
- The booking date chosen in the UI is sent: the API `POST /bookings` has a stay/visit date field (tracked in `docs/review/doc-review-findings.md`, F-1).

## Sprint status

- Sprint 1 mock/client shell: implemented and CI-tested.
- Booking dates, guests, and cancellation/refund flows: implemented in mock and DB-capable API paths.
- Real device/emulator verification and local Docker daemon startup: still not verified in this workspace.
