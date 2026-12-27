# Tomato Live

[Phase 9.5](docs/phase-09-5.md) combines a real-time delivery backend and a React storefront in one Docker image. [See the campaign](docs/phase-09-5.md#screen-gallery), [run it locally](docs/phase-09-5.md#local-setup), [review the 3D assets](ASSETS.md) or [prepare for interviews](docs/phase-09-5.md#interview-practice).

![Tomato Live WebGL burger opening](docs/screenshots/burger-desktop.jpg)

If a restaurant closes during checkout, your bag stays in the current tab. If confirmation is interrupted, use **Retry same order** to resend the original request safely. See [checkout recovery and the browser test](docs/phase-09-5.md#checkout-recovery).

Select **Explore restaurants** to go directly to the [restaurant list](http://localhost:8080/restaurants). The opening scene uses original Three.js geometry with scroll-controlled layers, pizza and scooter. Small screens, reduced motion and unavailable WebGL use a locally rendered poster. Search, menus, checkout and order tracking run independently of WebGL.

Open [Tomato Live](http://localhost:8080/) after the Windows setup. A new database has no listed restaurants. Select **List your restaurant** in the footer, pin the kitchen, then open **Manage menu**. Enter a name and pickup address, add dishes and prices, check **Open for orders** and select **Publish menu**. The public catalog shows open kitchens only. Closing a menu stops new orders and preserves the order queue.

Customers and riders use separate registered accounts. Riders select **Share GPS** and stay within the dispatch radius. Customers choose a dish, fill the address, confirm the pin and complete checkout. The kitchen accepts a paid order and marks it ready. River issues a timed offer. Once the rider accepts, the customer can follow pickup and delivery. See the [three-account walkthrough](docs/phase-09-5.md#browse-the-storefront).

Local Compose defaults to `MOCK_CHECKOUT_ENABLED=true` for signed, no-charge checkout. The Render blueprint and standalone server default to false. With it disabled a provider must send the signed webhook. Never use this test checkout to collect money. For a private simulated delivery, set `DEMO_ENABLED=true` locally, recreate the API and open [/demo](http://localhost:8080/demo). Choose a dish and press **Try Live Demo**. The three temporary actors execute a separate order through the signed mock payment, River and live tracking. Registered accounts and evaluation actors remain separate. No Gemini key is required.

An optional [local catalog command](docs/phase-09-5.md#optional-sample-restaurants) creates 12 clearly labelled sample kitchens with eight dishes each using normal restaurant registration and publication. These shops require a signed-in restaurant operator to accept orders. The private tour runs its own kitchen automatically. Never run the sample catalog against a shared or public database.

[Phase 9](docs/phase-09.md) adds per-user and per-IP rate limits, demand-aware retries and two-order routes. All three switches default to true. Set RATE_LIMIT_ENABLED, SURGE_ENABLED or BATCHING_ENABLED to false independently and recreate the API to disable a policy. Apply migrations 006 and 007 even when disabled. The rider can read their active plan at GET /api/riders/{id}/route. Admins can inspect GET /api/admin/surge?lat=12.9716&lng=77.5946. The [local walkthrough](docs/phase-09.md#local-walkthrough) covers reproducible demos, database checks and comparison with Phase 8. Deployment is pending.

[Phase 8](docs/phase-08.md) adds a standalone HTTP/SSE simulator, competition contract checks and a separate read-only database audit. The local evaluation created 300 orders across 120 seconds with 100 moving riders. It delivered 254 in that window and 46 during drain. See the [measurements and limitations](docs/phase-08.md#local-results--december-25-2026).

A Go backend for food delivery. [Phase 7](docs/phase-07.md) answers order questions and classifies delays using committed PostgreSQL records. [Phase 6](docs/phase-06.md) streams order updates, rider location and estimated delivery time. Review [dispatch and offers](docs/phase-05.md), [rider locations](docs/phase-04.md), [orders and signed payments](docs/phase-03.md), [authentication](docs/phase-02.md) and [the Go foundation](docs/phase-01.md). See [progress](PROGRESS.md), [architecture](ARCHITECTURE.md) and [AI assistance](AI_USAGE.md).

## Run on Windows

Install Docker Desktop with Linux containers. For native Go commands install Go 1.27.4. Use PowerShell at the repository root. This setup generates random local keys for a new .env and fills a blank Phase 2 payment secret. It preserves existing values.

```powershell
function New-TomatoLocalSecret {
    $bytes = New-Object byte[] 32
    [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($bytes)
    [Convert]::ToBase64String($bytes)
}
if (!(Test-Path .env)) { Copy-Item .env.example .env }
$settings = Get-Content .env
foreach ($name in 'JWT_SECRET','PAYMENT_WEBHOOK_SECRET') {
    if (!($settings -match "^$name=")) { $settings += "$name=" }
    if ($settings -match "^$name=$") {
        $settings = $settings -replace "^$name=$", "$name=$(New-TomatoLocalSecret)"
    }
}
$settings | Set-Content -Encoding utf8 .env
docker compose up --build -d
docker compose logs api
Invoke-RestMethod http://localhost:8080/health
Invoke-RestMethod http://localhost:8080/ready
```

JWT_SECRET needs at least 32 random bytes of key material. PAYMENT_WEBHOOK_SECRET is required separately. PAYMENT_WEBHOOK_TOLERANCE_SECONDS defaults to 300. The API does not load .env itself. Compose passes these settings. Keep .env private. Set EVAL_ENABLED=true only for a controlled test. Recreate the API with `docker compose up -d api` after editing .env.

Open [Swagger UI](http://localhost:8080/docs) or [the OpenAPI schema](http://localhost:8080/docs/openapi.yaml). Register a customer, log in, copy the returned token into **Authorize** and try **GET /api/auth/me**.

The API listens on all container interfaces. Compose publishes only to localhost. Keep ports 8080 and 5432 available. Compose reads PORT from .env for the host port. It uses a fixed local development database inside the Compose network so a cloud URL cannot accidentally replace the test database.

| Request | Expected result |
|---|---|
| GET /health | 200 and `{"status":"ok"}` |
| GET /ready | 200 and `{"status":"ready","database":"connected","postgis":"enabled"}` |
| GET /ready during initialization or outage | 503 with error.code DEPENDENCY_UNAVAILABLE and a request ID |
| POST /api/auth/register | 201 with id, role and email. Duplicate email returns 409 |
| POST /api/auth/login | 200 with token and user, invalid credentials return 401 |
| GET /api/catalog | Up to 60 open restaurants with descriptions, diet flags, pickup points and recent delivered quantities |
| GET and POST /api/restaurant/menu | Restaurant owner reads or replaces their menu and opens or closes for orders |
| POST /api/orders/:id/checkout | Customer confirms their own server-priced order when the signed test provider is enabled |
| GET /api/auth/me | 200 with the current identity, requires Authorization Bearer |
| POST /api/eval/actors | 200 when explicitly enabled, otherwise 404 |
| POST /api/riders/:id/location | Rider's own JWT and JSON lat/lng. 200 with rider_id, updated and updated_at |
| GET /api/riders/:id/offers | Own rider JWT. 200 with `{"offers":[{"offer_id":"uuid","order_id":"uuid"}]}` or `{"offers":[]}` |
| POST /api/riders/:id/offers/:offerId/accept | Own JWT, no body. 200 with offer_id and order_id. Deadline reached returns 409 OFFER_EXPIRED |
| POST /api/orders | Customer JWT and Idempotency-Key. 201 original snapshot, 409 for a changed request under the same key |
| GET /api/orders/:id | 200 for the owning customer, responsible restaurant, assigned rider or admin |
| POST /api/support/ask | Owning customer or admin JWT. Send order_id and question. Returns status, answer, ETA, delay reason and source |
| GET /api/admin/delays | Admin JWT only. Optional classification, limit and cursor query parameters |
| GET /api/orders/:id/track | Owning customer or admin JWT. 200 text/event-stream with an immediate snapshot, live changes and ETA |
| POST /api/orders/:id/status | 200 for an authorized transition, 409 for a state conflict |
| POST /api/payments/webhook | Signed raw JSON. 200 marks paid. Invalid signature 401, duplicate payment 409 |
| Unknown path | 404 with error.code NOT_FOUND |

Wait for the migration completion log before expecting readiness. Use `docker compose logs db` for database errors.

### Rider location demo

Log in as a rider or use a local evaluation rider. Use that rider's UUID in the path and its bearer token. Send `{"lat":12.9716,"lng":77.5946}` every five seconds. Successful writes replace the previous point. A superseded ping returns 200 with updated=false and updated_at=null. Only the database sets timestamps.

The internal search defaults to 5,000 metres and ten candidates. It filters out full, excluded, missing and stale riders and sorts by distance then UUID. Age 60 seconds is already offline. The search never assigns or reserves a rider. No public location listing exists.

The [Phase 4 guide](docs/phase-04.md) includes PowerShell and Postman instructions, test SQL and a reproducible benchmark. Locally, 100 simulated riders made 500 successful HTTP updates over 25 seconds with 100 stored rows. This tests the offered 20 writes/s on this setup. Higher rates and hosted performance are unverified.

### Order and payment demo

Use the [PowerShell and Postman walkthrough](docs/phase-03.md#powershell-lab) for the exact requests. The evaluation client supplies the total for restaurants without a menu. For published menus, Go recalculates the expected total from the restaurant's stored prices and rejects any mismatch. All money is in integer minor units, so 45000 paise is ₹450.

1. Create one restaurant and one customer via evaluation or registration. Place an order with a new key. Repeat the request to receive the same order.
2. Before payment, restaurant acceptance returns 409. Generate a signed mock event locally with `go run ./cmd/mockpayment -order <uuid> -amount 45000`. Set PAYMENT_WEBHOOK_SECRET in the terminal first. Send the exact body with its X-Signature header.
3. Payment leaves the order PLACED. Use the restaurant JWT to send ACCEPTED, then READY. This queues dispatch. Customer cancellation is allowed before READY. The restaurant or admin can cancel until pickup. Paid cancellation flags REFUND_REQUIRED. A payment received after cancellation gets 409. No actual charge or refund occurs.

### Rider offers

Run the [full PowerShell or Postman demo](docs/phase-05.md#powershell-walkthrough). A worker offers the order to a nearby rider for 30 seconds. Accept with that rider's token, then send PICKED_UP and DELIVERED. Each open offer holds a slot. Delivery or permitted cancellation frees it. After the deadline the inbox hides the offer even during a queue delay.

The API, River and tracking gateway run in one process. Use a direct PostgreSQL URL and a role allowed to apply application and River migrations. With DATABASE_MAX_CONNECTIONS=5 the defaults are DISPATCH_WORKERS=3, DISPATCH_RADIUS_METERS=5000 and DISPATCH_ROUND_DELAY_SECONDS=5. Budget two additional direct connections, one each for River and tracking. Startup runs both migration sets automatically. No second service is required. When Render sleeps, work waits for wake-up. No continuous availability or dispatch guarantee through January 31, 2027 is possible on this free deployment.

### Live tracking

Follow the [PowerShell and Postman demo](docs/phase-06.md#powershell-walkthrough) to create actors, place and pay for an order, accept an offer and stream the delivery. For an existing order use a customer token in the Authorization header.

```powershell
$orderId = Read-Host 'Order UUID'
$token = Read-Host 'Owning customer JWT'
curl.exe -N -H "Authorization: Bearer $token" "http://localhost:8080/api/orders/$orderId/track"
```

Expect `snapshot` immediately, then updates and 15-second heartbeat comments. Reconnect with a valid token for a new snapshot. IDs are local to each connection. Delivery and cancellation end the stream. An active rider silent for 60 seconds has a last-known point marked stale and no reliable ETA. Use the tracking stream for dynamic ETA. The estimate uses ETA_SPEED_KMH=20, ETA_ROAD_MULTIPLIER=1.3 and ETA_PICKUP_SECONDS=120. It has no traffic or routing feed.

### Ask about an order

Use the customer token and order ID from the tracking demo. With no key, expect HTTP 200 and `source: fallback`. Both paths use the same database records, ETA and delay checks. The live Gemini path still needs verification.

```powershell
$body = @{order_id=$orderId; question='Why is my order late?'} | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri 'http://localhost:8080/api/support/ask' -Headers @{Authorization="Bearer $token"} -ContentType 'application/json' -Body $body
```

For ₹0 use, leave GEMINI_API_KEY empty or select a project **without billing** in [Google AI Studio](https://aistudio.google.com/apikey). Confirm [free pricing](https://ai.google.dev/gemini-api/docs/pricing#gemini-3.5-flash-lite), model availability and project limits first. Create a key for that project only. Put it in the ignored .env locally or Render's private Environment settings. Never paste it in Git, Swagger or Postman. Recreate the local API with `docker compose up -d api` or redeploy Render. Defaults are AI_PROVIDER=gemini, AI_ENABLED=true, GEMINI_MODEL=gemini-3.5-flash-lite and AI_TIMEOUT_SECONDS=8. Set AI_ENABLED=false to keep selection local. Use synthetic evaluation data. See the [Phase 7 guide](docs/phase-07.md) for key setup, privacy, admin queries, opt-in verification and interview questions.

### Exercise the running API

Use an isolated **local** database. The simulator creates persistent synthetic actors, orders and mock payments. See the [isolated Windows walkthrough](docs/phase-08.md#local-setup-on-windows-11) to keep your ordinary development volume separate. With the default localhost:8080 stack, run the following after generating .env as above.

```powershell
$env:EVAL_ENABLED = 'true'
$env:AI_ENABLED = 'false'
$env:PAYMENT_WEBHOOK_SECRET = ((Get-Content .env | Where-Object { $_ -like 'PAYMENT_WEBHOOK_SECRET=*' }) -split '=',2)[1]
docker compose up --build -d
curl.exe --retry 20 --retry-all-errors --retry-delay 1 -fsS http://localhost:8080/ready
go run ./cmd/simulator --mode smoke --lat 13.9716
go run ./cmd/simulator --mode standard --lat 13.7716
go run ./cmd/simulator --mode evaluation --lat 13.1716
go run ./cmd/simulator --mode race --lat 13.5716
go run ./cmd/simulator --mode recovery --lat 13.3716
```

The different latitudes keep recent riders out of subsequent runs. Wait at least 60 seconds before repeating a successful run at the same centre. The CLI reads the payment secret from its environment. It uses the public API and requests local-only support selection. It never connects to PostgreSQL. Each run prints endpoint latency and writes a new file under ignored reports/. Review the report even when the CLI returns a failure. Disable evaluation after testing.

Run `go run ./cmd/simulator --help` for all flags. GNU Make shortcuts include `make smoke-test`, `make simulate`, `make load-test`, `make race-test` and `make contract-test`. The last two need TEST_DATABASE_URL. See the [verification commands](docs/phase-08.md#automated-verification) for Windows equivalents, Linux race instrumentation and the optional local audit.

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

Expect 200 then 503 during the outage. Retry readiness after PostgreSQL starts. Expect 200 again and nine application migrations after restarting the API. River records its own versions in river_migration. Use `docker compose down` to stop without deleting the database volume.

TEST_DATABASE_URL enables integration tests in a disposable schema. Use the local Compose database only. Without this variable, the integration test skips. See the [Phase 2 guide](docs/phase-02.md) for the trusted local admin command and Linux race checks.

To debug Go directly, stop the Compose API and keep its database running. Native Go reads the process environment. It does not load .env automatically.

```powershell
docker compose stop api
docker compose up -d db
$env:DATABASE_URL = 'postgres://tomato:tomato_dev@localhost:5432/tomato?sslmode=disable'
$env:PORT = '8080'
$env:JWT_SECRET = ((Get-Content .env | Where-Object { $_ -like 'JWT_SECRET=*' }) -split '=',2)[1]
$env:PAYMENT_WEBHOOK_SECRET = ((Get-Content .env | Where-Object { $_ -like 'PAYMENT_WEBHOOK_SECRET=*' }) -split '=',2)[1]
$env:EVAL_ENABLED = 'false'
go run ./cmd/api
```

Press Ctrl+C for graceful shutdown.

## Deploy for ₹0

1. Verify the public GitHub repository was created after your competition unlock. Enable GitHub Actions using standard Linux runners. Check that the Go and PostGIS workflow passes on main. No cloud secrets are needed by CI.
2. Review [Render limits](https://render.com/docs/free) and [Neon limits](https://neon.com/docs/introduction/plans) in the dashboards. Use a free workspace without paid billing or overages. Stop if either provider requires a purchase. Never add a keep-alive job.
3. In Neon create one **Free** PostgreSQL 17 project. Pick a region close to an available Render Free region. Leave scale-to-zero enabled. Select the default database and owner in Connect. Turn connection pooling off and copy the direct connection URI with TLS enabled. Keep the entire URI private. The hostname should have no `-pooler` suffix.
4. In Render choose **New → Blueprint**. Authorize access to the GitHub repository, select main and render.yaml. Review the preview for exactly one Docker web service on **Free**. Adjust the service name if unavailable. If changing the region, set it in the Blueprint before creation. Do not add a worker, disk or hosted database.
5. The Docker image serves the frontend and Go API together. Keep DEMO_ENABLED and MOCK_CHECKOUT_ENABLED false for a normal public service. The evaluation webhook still works with both off. Set DATABASE_URL to the Neon URI and PAYMENT_WEBHOOK_SECRET to the exact evaluation secret supplied in the competition brief in Render's secret inputs. This shared test value is unsuitable for real payments. The Blueprint sets EVAL_ENABLED=true. This exposes a public, unauthenticated data creation endpoint. Disable it outside evaluation. Render generates JWT_SECRET through the Blueprint. Existing services need a stable random secret of at least 32 bytes. Leave PORT to Render. GEMINI_API_KEY is optional and omitted from the Blueprint. See [support setup](#ask-about-an-order).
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
