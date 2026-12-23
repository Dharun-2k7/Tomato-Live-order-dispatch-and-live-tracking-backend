# Tomato Live

A Go backend for food delivery. Phase 1 provides a runnable HTTP server, database migrations and recovery checks. Dispatch and customer features are planned. See [progress](PROGRESS.md), [architecture](ARCHITECTURE.md), [the Go lesson](docs/phase-01.md) and [AI usage](AI_USAGE.md).

## Run on Windows

Install Docker Desktop with Linux containers. For native Go commands install Go 1.27.4. In PowerShell at the repository root, run the copy command only for a new setup.

```powershell
Copy-Item .env.example .env
docker compose up --build -d
docker compose logs api
Invoke-RestMethod http://localhost:8080/health
Invoke-RestMethod http://localhost:8080/ready
```

The API listens on all container interfaces. Compose publishes only to localhost. Keep ports 8080 and 5432 available. Compose reads PORT from .env for the host port. It uses a fixed local development database inside the Compose network so a cloud URL cannot accidentally replace the test database.

| Request | Expected result |
|---|---|
| GET /health | 200 and `{"status":"ok"}` |
| GET /ready | 200 and `{"status":"ready","database":"connected","postgis":"enabled"}` |
| GET /ready during initialization or outage | 503 with error.code DEPENDENCY_UNAVAILABLE and a request ID |
| Unknown path | 404 with error.code NOT_FOUND |

Wait for the migration completion log before expecting readiness. Use `docker compose logs db` for database errors.

### Test and recover

```powershell
go mod download
go build ./...
go test -v ./...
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

Expect 200 then 503 during the outage. Retry readiness after PostgreSQL starts. Expect 200 again and only one migration row after restarting the API. Use `docker compose down` to stop without deleting the database volume.

To debug Go directly, stop the Compose API and keep its database running. Native Go reads the process environment. It does not load .env automatically.

```powershell
docker compose stop api
docker compose up -d db
$env:DATABASE_URL = 'postgres://tomato:tomato_dev@localhost:5432/tomato?sslmode=disable'
$env:PORT = '8080'
go run ./cmd/api
```

Press Ctrl+C for graceful shutdown.

## Deploy for ₹0

1. Verify the public GitHub repository was created after your competition unlock. Enable GitHub Actions using standard Linux runners. Check that the Phase 1 workflow passes on main. No cloud secrets are needed by CI.
2. Review [Render limits](https://render.com/docs/free) and [Neon limits](https://neon.com/docs/introduction/plans) in the dashboards. Use a free workspace without paid billing or overages. Stop if either provider requires a purchase. Never add a keep-alive job.
3. In Neon create one **Free** PostgreSQL 17 project. Pick a region close to an available Render Free region. Leave scale-to-zero enabled. Select the default database and owner in Connect. Turn connection pooling off and copy the direct connection URI with TLS enabled. Keep the entire URI private. The hostname should have no `-pooler` suffix.
4. In Render choose **New → Blueprint**. Authorize access to the GitHub repository, select main and render.yaml. Review the preview for exactly one Docker web service on **Free**. Adjust the service name if unavailable. If changing the region, set it in the Blueprint before creation. Do not add a worker, disk or hosted database.
5. Set DATABASE_URL to the Neon URI and PAYMENT_WEBHOOK_SECRET to the evaluator value `whsec_aiopen_r2_test` in Render's secret inputs. This shared test value is unsuitable for real payments. The Blueprint sets EVAL_ENABLED=true. Both are reserved for later phases. Leave PORT to Render. No JWT or Gemini key is needed yet.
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
