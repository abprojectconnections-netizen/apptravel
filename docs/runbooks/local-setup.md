# Local setup (Docker stack)

Runs MySQL 8, Redis 7, MinIO and the Go API with persistence (`API_MODE=db`) and demo data.

## 1. Prerequisites
Docker Desktop (Compose v2) running. On Windows use PowerShell.

## 2. Create `.env` (once)
Secrets are generated randomly — never type or reuse them, never commit `.env` (it is git-ignored).

| OS | Command |
|----|---------|
| Windows | `powershell -ExecutionPolicy Bypass -File scripts\setup-env.ps1` |
| macOS / Linux | `scripts/setup-env.sh` |

The script refuses to overwrite an existing `.env` (add `-Force` / `--force` to regenerate). It fills `JWT_SECRET` (64 chars), `MYSQL_PASSWORD`, `MYSQL_ROOT_PASSWORD`, `MINIO_ROOT_USER`, `MINIO_ROOT_PASSWORD` and keeps the rest from `.env.example`:

| Variable | Dev value | Meaning |
|----------|-----------|---------|
| `API_MODE` | `db` | `db` = MySQL, `mock` = in-memory (no DB) |
| `MIGRATE_ON_START` | `true` | applies `services/api-go/migrations` on start |
| `MIGRATE_SEED` | `true` | creates synthetic demo data and demo accounts; ignored when `APP_ENV=production` |
| `MOCK_PAYMENT` | `true` | fake payment provider; **must be `false` in production** |

## 3. Start and verify
> **Object storage = Silo.** MinIO removed its images from Docker Hub/quay.io in 2026; the `minio` and `minio-init` services now run `pgsty/silo` / `pgsty/mc` (community-maintained MinIO fork, same `MINIO_*` variables and S3 API), pinned to `RELEASE.2026-11-12T00-00-00Z`. If those images cannot be pulled either, start without storage: `docker compose up --build -d mysql redis api` (media upload unavailable).

```powershell
docker compose up --build -d
docker compose ps                                  # all services healthy
curl.exe http://localhost:8080/health/ready        # {"status":"ok", ... "mysql":"ok", "redis":"ok"}
```
Demo accounts (password `Passw0rd!`): `demo@tep.dev` (traveler), `partner@tep.dev`, `staff@tep.dev`, `admin@tep.dev`.

## 4. Run the mobile app against it
```powershell
cd apps\mobile-flutter
flutter create .        # once: generates windows/web/android platform folders
flutter run -d chrome --dart-define=API_MODE=http --dart-define=API_BASE_URL=http://localhost:8080
```
Without the `--dart-define` flags the app runs in mock mode (no backend).

## 5. Everyday commands
| Task | Command |
|------|---------|
| Logs | `docker compose logs -f api` |
| Stop | `docker compose down` |
| Reset database and files (destroys data) | `docker compose down -v` |
| Change passwords | `-Force` regenerate **and** `docker compose down -v` (MySQL keeps the password it was first created with) |

## 6. Rules that keep it safe
- Real environments (beta / production) never use `.env` from this script: secrets come from the host's secret store; the API refuses placeholder secrets and `MIGRATE_SEED` is ignored in production (see `docs/architecture/environment-strategy.md`).
- Secrets are alphanumeric so they are safe inside the MySQL DSN and compose interpolation; do not add `$`, `#` or spaces if you edit by hand.
- Ports (`API_PORT`, `MYSQL_PORT` (default 3307), `REDIS_PORT`, `MINIO_PORT`) can be changed in `.env` if they clash with local services.

## Run the Go test suite against MySQL (local)
The suite **empties every user-level table** of the database it points at, so never point it at `tep`. Use a separate `tep_test` database:
```powershell
$root = (Select-String '^MYSQL_ROOT_PASSWORD=' .env).Line.Split('=',2)[1]
$app  = (Select-String '^MYSQL_PASSWORD=' .env).Line.Split('=',2)[1]
docker compose exec -T -e MYSQL_PWD=$root mysql mysql -uroot -e "CREATE DATABASE IF NOT EXISTS tep_test CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci; GRANT ALL ON tep_test.* TO 'tep'@'%';"
cd services\api-go
$env:TEP_TEST_MYSQL_DSN = "tep:$app@tcp(127.0.0.1:<MYSQL_PORT>)/tep_test"
go test -p 1 -count=1 -timeout 40m ./internal/api
Remove-Item Env:TEP_TEST_MYSQL_DSN
```
On Docker Desktop for Windows the run takes about 17 minutes (CI on Linux: ~3), so the default 10-minute `go test` timeout is not enough: keep `-timeout 40m`.

## Run the E2E tests (real app ↔ running API)
```powershell
cd apps\mobile-flutter
flutter create --platforms=windows .     # once; generates the windows\ runner (not committed)
flutter test integration_test -d windows --dart-define=E2E_API_URL=http://127.0.0.1:8081
```
The tests expect the fixed dev fixtures, so run them against an API with `DEMO_DATASET=false` (CI starts one in memory). Against the demo-dataset stack some fixed ids may differ.

## Troubleshooting
| Symptom | Cause / fix |
|---------|-------------|
| `required variable MYSQL_PASSWORD is missing` | `.env` not created — run step 2 |
| `Access denied for user 'tep'` after regenerating `.env` | old volume has old password — `docker compose down -v` |
| API restarts, log says `JWT_SECRET` | value shorter than 32 chars or still a placeholder — regenerate |
| `No supported devices` in Flutter | run `flutter create .` (step 4) |
| `Bind for 127.0.0.1:3307 failed: port is already allocated` (or 8080, 6379, 9000) | another stack uses the port (`docker ps --filter "publish=3307"`). Change `MYSQL_PORT` / `API_PORT` / `REDIS_PORT` / `MINIO_PORT` in `.env` (any free port works; on the first Windows machine 3307, 8080, 8081 and 9001 were all taken by other stacks — verified: `MYSQL_PORT=3317`, `REDIS_PORT=6389`, `MINIO_PORT=9010`, `MINIO_CONSOLE_PORT=9011`) |
| `curl` on 8080 answers a plain `404 page not found` | that is another program on port 8080, not this API (its 404s are JSON). Set `API_PORT` |
| `pull access denied for minio/mc` or `minio/minio` | an old compose file: this repo uses `pgsty/silo` / `pgsty/mc` now (step 3). As a fallback start `mysql redis api` only |
| `go test` against MySQL ends with `panic: test timed out after 10m0s` | add `-timeout 40m` (Windows Docker Desktop is slow) |
