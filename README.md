# Tomato Live

A Go backend for food delivery. Phase 2 adds registration, login, identity lookup and evaluator accounts. Start with the [authentication walkthrough, PowerShell examples and Postman exercises](docs/phase-02.md). Orders and dispatch are future work. See [progress](PROGRESS.md), [architecture](ARCHITECTURE.md), [the Go lesson](docs/phase-01.md) and [AI usage](AI_USAGE.md).

## Run on Windows

Install Docker Desktop with Linux containers. For native Go commands install Go 1.27.4. In PowerShell at the repository root, run the copy command only for a new setup.

```powershell
if (!(Test-Path .env)) {
    $bytes = New-Object byte[] 32
    [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
    $secret = [Convert]::ToBase64String($bytes)
    (Get-Content .env.example).Replace('JWT_SECRET=', "JWT_SECRET=$secret") | Set-Content -Encoding ascii .env
}
docker compose up --build -d
docker compose logs api
Invoke-RestMethod http://localhost:8080/health
Invoke-RestMethod http://localhost:8080/ready
```

Already have a Phase 1 .env? Generate a fresh random value using the three lines starting at `$bytes` above, then add it once as JWT_SECRET to your ignored .env. Startup rejects fewer than 32 bytes. Never commit this file. Use `EVAL_ENABLED=true` only for a controlled evaluation. Recreate the API with `docker compose up -d api` after editing .env.

Open [Swagger UI](http://localhost:8080/docs) or [the OpenAPI schema](http://localhost:8080/docs/openapi.yaml). Register a customer, log in, copy the returned token into **Authorize** and try **GET /api/auth/me**.

The API listens on all container interfaces. Compose publishes only to localhost. Keep ports 8080 and 5432 available. Compose reads PORT from .env for the host port. It uses a fixed local development database inside the Compose network so a cloud URL cannot accidentally replace the test database.

| Request | Expected result |
|---|---|
| GET /health | 200 and `{"status":"ok"}` |
| GET /ready | 200 and `{"status":"ready","database":"connected","postgis":"enabled"}` |
| GET /ready during initialization or outage | 503 with error.code DEPENDENCY_UNAVAILABLE and a request ID |
| POST /api/auth/register | 201 with id, role and email. Duplicate email returns 409 |
| POST /api/auth/login | 200 with token and user, invalid credentials return 401 |
| GET /api/auth/me | 200 with the current identity, requires Authorization Bearer |
| POST /api/eval/actors | 200 when explicitly enabled, otherwise 404 |
| Unknown path | 404 with error.code NOT_FOUND |

Wait for the migration completion log before expecting readiness. Use `docker compose logs db` for database errors.

### Test and recover

```powershell
go mod download
go build ./...
$env:TEST_DATABASE_URL = 'postgres://tomato:tomato_dev@127.0.0.1:5432/tomato?sslmode=disable'
go test -v -count=1 ./...
go vet ./...
docker compose exec db psql -U tomato -c "SELECT postgis_version(), version FROM schema_migrations"
docker compose stop db
curl.exe -i http://localhost:8080/health
curl.exe -i http://localhost:8080/ready
docker compose start db
docker compose ps
curl.exe -i http://localhost:8080/ready
docker compose restart api
docker compose exec db psql -U tomato -c "TABLE schema_migrations"
```

Expect 200 then 503 during the outage. Retry readiness after PostgreSQL starts. Expect 200 again and two migration rows after restarting the API. Use `docker compose down` to stop without deleting the database volume.

TEST_DATABASE_URL enables integration tests in a disposable schema. Use the local Compose database only. Without this variable, the integration test skips. See the [Phase 2 guide](docs/phase-02.md) for the trusted local admin command and Linux race checks.

To debug Go directly, stop the Compose API and keep its database running. Native Go reads the process environment. It does not load .env automatically.

```powershell
docker compose stop api
docker compose up -d db
$env:DATABASE_URL = 'postgres://tomato:tomato_dev@localhost:5432/tomato?sslmode=disable'
$env:PORT = '8080'
$env:JWT_SECRET = ((Get-Content .env | Where-Object { $_ -like 'JWT_SECRET=*' }) -split '=',2)[1]
$env:EVAL_ENABLED = 'false'
go run ./cmd/api
```

Press Ctrl+C for graceful shutdown.

## Deploy for ₹0

1. Verify the public GitHub repository was created after your competition unlock. Enable GitHub Actions using standard Linux runners. Check that the Go and PostGIS workflow passes on main. No cloud secrets are needed by CI.
2. Review [Render limits](https://render.com/docs/free) and [Neon limits](https://neon.com/docs/introduction/plans) in the dashboards. Use a free workspace without paid billing or overages. Stop if either provider requires a purchase. Never add a keep-alive job.
3. In Neon create one **Free** PostgreSQL 17 project. Pick a region close to an available Render Free region. Leave scale-to-zero enabled. Select the default database and owner in Connect. Turn connection pooling off and copy the direct connection URI with TLS enabled. Keep the entire URI private. The hostname should have no `-pooler` suffix.
4. In Render choose **New → Blueprint**. Authorize access to the GitHub repository, select main and render.yaml. Review the preview for exactly one Docker web service on **Free**. Adjust the service name if unavailable. If changing the region, set it in the Blueprint before creation. Do not add a worker, disk or hosted database.
5. Set DATABASE_URL to the Neon URI and PAYMENT_WEBHOOK_SECRET to the evaluator value `whsec_aiopen_r2_test` in Render's secret inputs. This shared test value is unsuitable for real payments. The Blueprint sets EVAL_ENABLED=true. This exposes a public, unauthenticated data creation endpoint. Disable it outside evaluation. Render generates JWT_SECRET through the Blueprint. Existing services need a stable random secret of at least 32 bytes. Leave PORT to Render. No Gemini key is needed yet.
6. Apply the Blueprint. Check build logs and runtime logs for the listening port and migration completion. The binary applies embedded SQL on startup. In Neon's SQL editor verify `SELECT postgis_version(), version FROM schema_migrations;`. If extension creation fails, check that the selected owner can [enable PostGIS](https://neon.com/docs/extensions/postgis).
7. Copy the actual HTTPS URL shown by Render. Test both paths below. Allow for a cold start and repeat readiness if the database is still waking up. A green service health check alone does not verify Neon.
8. Verify the linked branch is main and auto-deploy is set to **After CI Checks Pass**. For the next approved change, compare the GitHub commit SHA with Render's deployed commit and repeat both requests. Keep subsequent migration files backward compatible.

```powershell
$base = Read-Host 'Paste the public HTTPS URL without a trailing slash'
curl.exe -i "$base/health"
curl.exe -i "$base/ready"
```

Monitor build minutes, outbound traffic, running hours and database consumption before demonstrations. Free hosting cannot guarantee uninterrupted background processing or availability through January 31, 2027. See [trade-offs](ARCHITECTURE.md).

No public deployment URL has been verified yet.
