# Phase 9 · Dispatch under load

Start with [the Phase 8 simulator](phase-08.md). You need Go, Docker Desktop with Linux containers and an understanding of HTTP middleware, Go mutexes, row locks and transactions. The three policies answer different questions. Can this caller spend one more request? How soon should River retry a failed search? How should an already assigned rider visit two orders?

## 9A · Rate limits

The new internal/config/limits.go loads RATE_LIMIT_ENABLED (default true), TRUSTED_PROXY_CIDRS (empty) and RATE_<CATEGORY>_RPM and RATE_<CATEGORY>_BURST. Integer values must be positive with maxima 60000 and 10000. The flags accept true or false. The defaults in .env.example and docker-compose.yml are the local demo settings. Render uses Go defaults for omitted variables.

|Category|Key|Requests per minute|Burst|
|---|---|---:|---:|
|LOGIN|IP|10|10|
|REGISTER|IP|10|10|
|EVAL actors|IP|10|5|
|ORDERS create|customer|240|100|
|LOCATION|rider|60|12|
|POLL offers and route|rider|180|30|
|SUPPORT|subject|20|5|

internal/httpapi/auth.go installs limits.go middleware after authentication on protected routes. A token bucket starts full, refills by RPM/60 tokens per second up to burst, and spends one per attempt. For example, an empty login bucket needs six seconds for one token. registry.wait uses golang.org/x/time/rate from go.mod and go.sum. A mutex keeps map lookup, list movement and token decisions together. Each key has one list element. Removing five-minute idle entries from the front costs amortized O(1) per operation. At 20,000 entries new keys receive 429 until space returns. No per-client timer runs. An idle entry recreated before a very slow custom bucket would fully refill gets a new burst. Retry-After rounds up to seconds and RATE_LIMIT_EXCEEDED uses the standard error envelope. SSE and signed payments are outside these limits.

Gin ignores forwarded headers by default here. On Render first verify the exact proxy peer ranges and that the proxy appends a trustworthy client address. Configure only those ranges as comma-separated CIDRs. Never trust the entire Internet. Until verified, unauthenticated clients may share the proxy's quota. Authenticated riders behind the same gateway retain separate quotas. Restarting clears all buckets and each replica has its own allowance.

## 9B · Surge

internal/config/surge.go defaults SURGE_ENABLED=true, SURGE_ZONE_METERS=1500, SURGE_MODERATE=1, SURGE_HIGH=2 and SURGE_AGE_SECONDS=20. The thresholds must be finite, positive and increasing. In internal/dispatch/surge.go, pressureSQL counts paid, unassigned READY orders without a live offer near the pickup. ST_DWithin uses metres on geography. The supply query sums capacity minus reservations and active deliveries for nearby riders with a ping younger than 60 seconds and free space. Migration 006_surge.sql adds a partial waiting index and the surge_retries counter. Existing spatial indexes narrow the area. Each side stops at 5001 matches. CAPPED totals are partial and use normal backoff. LIMIT bounds matching rows, though the database may inspect more candidates.

Score = waiting / max(1, free slots). A score below 1 is NORMAL, 1 through 2 MODERATE, above 2 HIGH. Waiting with zero slots is NO_SUPPLY. For example five waiting orders and two slots score 2.5. GET /api/admin/surge?lat=0&lng=0 (httpapi/surge.go) exposes aggregate values and policy to admins. It returns only the requested centre, never individual positions.

dispatch.go tries the usual nearest candidates first. Only a failed search needs the additional measurement. jobs.go gives fresh work River priority 3 when enabled. retry caps moderate waits at four seconds and high or no-supply waits at one second with priority 2. After 20 seconds from the order update, retry at one second with priority 1. This reduces starvation risk but cannot guarantee supply. Priority 1 is River's highest. Scheduling time is a lower bound, especially while sleeping. The zone never exceeds the configured dispatch radius. Offer deadlines, round exclusions and prices are unchanged. SURGE_ENABLED=false restores the original scheduling and leaves statistics readable.

## 9C · Two orders

internal/config/batch.go defaults BATCHING_ENABLED=true, BATCH_PICKUP_METERS=500, BATCH_DROP_METERS=2000 and BATCH_DELAY_SECONDS=300. Distances and time must be positive, up to 100000 metres and 86400 seconds respectively. The planner uses the service's ETA_SPEED_KMH, ETA_ROAD_MULTIPLIER and ETA_PICKUP_SECONDS.

1. offers.go locks the order, offer, rider and current location before acceptance. The database rechecks the deadline after waiting for locks. Expiration releases the reservation and schedules dispatch. An accepted offer converts exactly one reservation to an active assignment.
2. dispatch/batch.go tryBatch runs in that transaction with two active assignments, paid partner and no open route. A rider lock serializes changes to this rider's plans. Reading the committed partner without taking a second order lock avoids a cycle with a concurrent pickup waiting for the rider. If pickup commits first the planner sees it. If acceptance commits first the pickup advances the new route.
3. PostGIS builds a 5 by 5 distance matrix in rider, P1, D1, P2, D2 order. plan checks both separations, then tries 1234, 1324, 1342, 3412, 3124, 3142. Each pickup precedes its own drop. An already visited P1 is skipped. The arrival at D1 is rounded-up travel seconds plus handling for each pending pickup through D1. Compare against the direct remaining trip for order one. Reject candidates exceeding the delay allowance. Choose minimum total metres, retaining the first tie. Six paths of at most four stops give O(1) time and space for two orders. With n pairs the unconstrained enumeration would grow to (2n)! / 2^n legal sequences.
4. A first-customer-first trip remains feasible at zero added delay even if the fastest shared trip would delay them too long. If separation fails the new assignment is marked batch_rejected and both orders proceed normally. A capacity above two stays intact. Extra orders cannot join an open pair. This is local planning at acceptance, without reassignment or a fleet-wide optimizer.
5. Migration 007_routes.sql links route membership to assignments by composite foreign keys. A partial unique index permits one open route per rider. Each stop stores its order, sequence, location, kind and completion or cancellation timestamp. lifecycle.go takes the rider lock and advance marks the affected stops, increments version and closes an empty plan. Delivery or cancellation releases one slot. Legal out-of-plan transitions still work. Remaining stops retain their relative order and ETA is recomputed. Disabling creation leaves existing routes readable and manageable across restarts.
6. httpapi/route.go serves GET /api/riders/{id}/route only to the owning rider. Each route version triggers commit-time notifications for both orders. tracking/snapshot.go JourneySQL selects only pending legs up to this customer's drop. SQL lag supplies the previous point or the current rider location for the first leg. Estimate adds each pending pickup allowance. support/store.go reads the same snapshot. Neither public snapshot includes the counterpart's stops, identity or payment. Rider movement itself remains visible during delivery. The estimate models straight-line distance with a road multiplier, without traffic data.

## Local walkthrough

First create a local .env following [Run on Windows](../README.md#run-on-windows). Use a disposable local database. Commands below use PowerShell from the repository root. Wait for readiness after each Compose change. Run one demonstration at a time and let riders go offline for over 60 seconds before reusing a centre.

```powershell
$env:COMPOSE_PROJECT_NAME='tomato9'
$env:LOCAL_DB_PORT='15433'
$env:PORT='19080'
$env:EVAL_ENABLED='true'
$env:AI_ENABLED='false'
$env:RATE_LIMIT_ENABLED='true'
$env:SURGE_ENABLED='true'
$env:BATCHING_ENABLED='true'
$env:PAYMENT_WEBHOOK_SECRET=((Get-Content .env | Where-Object { $_ -like 'PAYMENT_WEBHOOK_SECRET=*' }) -split '=',2)[1]
$env:TEST_DATABASE_URL='postgres://tomato:tomato_dev@127.0.0.1:15433/tomato?sslmode=disable'
$base='http://localhost:19080'
docker compose up --build -d
curl.exe --retry 25 --retry-delay 1 --retry-all-errors -fsS "$base/ready"
go fmt ./...
go vet ./...
go test -count=1 ./...
go build ./...
go test -count=1 -v ./internal/dispatch ./internal/httpapi -run 'TestPlan|TestBatchLifecycle|TestTokenBuckets|TestLimitMiddleware|TestSurge'
npx.cmd --yes @redocly/cli@2 lint internal/httpapi/openapi.yaml --extends=minimal
go run ./cmd/simulator --base-url $base --mode rate-limit
go run ./cmd/simulator --base-url $base --mode surge --lat 15.6
go run ./cmd/simulator --base-url $base --mode batching --lat 16.6
go run ./cmd/simulator --base-url $base --mode batching --incompatible --lat 17.6 --speed 240
go run ./cmd/simulator --base-url $base --mode evaluation --lat 13.1716
$env:SIM_REPORT=(Get-ChildItem reports/evaluation-*.json | Sort-Object LastWriteTime -Descending | Select-Object -First 1).FullName
go test -count=1 -v ./internal/httpapi -run TestSimulationAudit
Remove-Item Env:SIM_REPORT
```

Use the [Phase 8 Linux race command](phase-08.md) in this shell. For the surge comparison set BATCHING_ENABLED=false and change SURGE_ENABLED between false and true with docker compose up -d api each time. Wait for readiness and repeat the same seed 42 surge scenario on an empty or offline fleet. During the first ten seconds query GET /api/admin/surge?lat=15.6&lng=77.5946 with an admin token. Expect NO_SUPPLY followed by recovery as eight riders arrive. The simulator's waiting count is client-observed unassigned work, including offers awaiting acceptance.

The rate-limit mode expects one throttle and validates another rider can still poll. In batching mode one rider waits for two offers and follows the authenticated ordered stop list. Both deliveries should finish. Repeat the audit with the corresponding absolute batching report path. Expect one closed route for the nearby pair and one rejection for the distant pair. TestBatchLifecycle checks ETA before and after dropping or cancelling one partner, roles, capacity, late acceptance, concurrency, restart and disabling creation. TestPlan checks shortest path and delay filtering. TestSurgeArea checks the admin measurements and priorities. TestTokenBuckets advances a fake clock and TestLimitMiddleware exercises proxy trust and independent subjects. The CI workflow now expects seven migrations. Keep reports local.

## Interview practice

1. **What does burst mean?** The most requests a full bucket permits immediately.
2. **Why a mutex?** Concurrent handlers change both a map and an ordered list as one operation.
3. **Why limit by subject?** Hundreds of riders can share one public IP.
4. **Why restrict forwarded headers?** An untrusted caller can supply arbitrary IP strings.
5. **What happens on restart?** Tokens reset. PostgreSQL retains assignments, plans and River jobs.
6. **Why count slots?** Two riders may have different remaining capacity.
7. **Why omit valid offers?** Their reservations already consume supply.
8. **Why use geography?** PostGIS can compare distances in metres across coordinates.
9. **Does surge change price?** It changes retry timing and queue priority only.
10. **Can a delayed job steal an order?** Dispatch locks and checks eligibility again.
11. **What prevents double assignment?** Order serialization and assignment uniqueness.
12. **What if an offer expires while waiting?** Database time at acceptance decides. A late attempt returns conflict and releases the reservation.
13. **Why six paths?** Each independent pickup precedence halves the 24 permutations.
14. **Why precompute distances?** Every candidate reuses the same committed locations.
15. **What if pickup already happened?** Skip P1 and compare to a direct trip to D1.
16. **Why cap detour?** The shortest combined route could delay the first customer.
17. **Why lock the rider?** Separate orders compete for the same capacity and route.
18. **How do cancellations affect ETA?** Cancelled stops disappear from the pending prefix.
19. **How do both customers learn of changes?** Database notifications trigger separate authorized reads after commit.
20. **What if a notification is missed?** Reconnection reads current database state.
21. **Why can HTTP and database percentiles differ?** Poll timing and network time are visible only to the client.
22. **Where does this design stop scaling?** A single-process limiter cannot coordinate replicas and frequent retries consume database resources.

## Local measurements · December 25, 2026

Windows Go client, Docker Linux API, PostgreSQL 17 and PostGIS. Each evaluation used 100 riders with capacity two, five-second pings, one-second polling, 300 orders over 120 seconds and 50 streams. Phase 8 numbers come from the preserved [baseline](phase-08.md#local-results--december-25-2026). Phase 9 used a separate Compose database. The simulator now reads the rider route after a second acceptance. All timings below are milliseconds unless noted.

|Measure|Phase 8 (5aef19cd)|Limits only (411944aa)|All enabled (4dc19d70)|
|---|---:|---:|---:|
|Created / delivered / remaining|300 / 300 / 0|300 / 300 / 0|300 / 300 / 0|
|Delivered by 120 s / during drain|254 / 46|253 / 47|263 / 37|
|Total elapsed seconds|162.18|175.52|143.08|
|Duplicates / capacity violations / expired offers|0 / 0 / 0|0 / 0 / 0|0 / 0 / 0|
|Unauthorized probes rejected / unexpected 429|not separately counted|2 / 0|2 / 0|
|Shared routes / rejected pairs|off|off|111 / 0|
|Mean planned first-customer detour, seconds|—|—|123.47|
|Surge policy retries|off|off|0|
|Database READY to offer p95|77.57|55.86|58.01|
|Database READY to acceptance p95|979.37|978.55|981.56|
|Client READY to observed offer p95|975.86|973.58|979.45|
|Client READY to acceptance response p95|986.82|985.26|991.96|
|Matched ping to SSE p95 (samples)|11.17 (173)|6.84 (173)|17.40 (148)|
|HTTP p95|10.34|13.45|12.60|

With all policies on, the client measured 18,948 requests, 900 stream events including 352 ETA updates, and zero unexpected failures. Nine more orders finished inside the window than in Phase 8. Acceptance, tracking and HTTP p95 were higher. These are single runs on shared hardware. Other local work overlapped parts of the runs, including the geographically separate incompatible scenario. The shorter elapsed time does not establish a general throughput gain. Planned detour uses the service's ETA model and is not observed lateness. The dense fleet never needed surge retries in the evaluation.

### Controlled scenarios

- Limits (36b24f2c) recorded 34 successes and one expected 429 in 35 requests.
- Surge off (df751962) versus on (378f4c62) started with 16 unassigned orders and delayed supply until second ten. Three seconds after adding riders, one versus zero remained unassigned. Both delivered 16. Database offer p95 was 13098.73 versus 10139.52 and acceptance p95 was 13487.63 versus 11556.23. Client acceptance p95 was 20122.19 versus 11660.60. With only 16 samples client nearest-rank p95 is the maximum. The database uses interpolated percentiles. The enabled run logged 33 accelerated retries versus zero. This benefit came with extra queue and database work.
- Nearby pair (b2901684) completed one route with a predicted 126-second detour. The distant pair (6772cdd4) rejected one plan, finished both ordinary deliveries and created no route.
- All six Phase 9 order reports passed the read-only simulation_audit_test.go checks. The audit filters by run-specific idempotency keys, matches payments and assignments, reconstructs reservation intervals and checks route closure. Peak occupied slots were two with zero history violations, unpaid assignments, duplicate assignments, outstanding reservations or expired offers. The throttling demo created no orders.

### Verification notes

The final Docker build and Linux go test -race -count=1 ./... passed with local PostGIS and SIM_LOCAL_SMOKE=1. The rebuilt service returned 503 during startup before reporting ready on retry. The database recorded seven migrations. The served OpenAPI 0.9.0 included the surge and rider route paths. The benchmark preceded the extraction of the route handler into route.go and a readability refactor of matrix indexing. The final suites exercised the refactored code. The restart test remounts handlers and starts a new River worker against persisted assignments. The Docker restart was performed after workloads finished.

The first rate-limit mode setup failed order-count validation. The mode now resets its count after normal flag validation. A surge test exposed River's default priority and later a fixture still using the disabled router. Both were corrected and the assertions passed. A batching attempt during API restart failed before actor creation (b711c27a). The successful retry followed readiness. The first direct audit executable invocation failed on PowerShell flag parsing. Quoting the flags fixed it. There were no assertion relaxations.

Native go fmt, vet, uncached tests with TEST_DATABASE_URL, build and offline Redocly minimal lint passed. The separate opt-in Phase 8 location, dispatch and tracking stress suites were not part of this phase's standard test command. No live Gemini, remote CI, public deployment or remote load testing was performed. Before Phase 10 verify free quotas, model availability, direct database settings, trusted proxy configuration and evaluation secrets. Free hosting can sleep and cannot guarantee continuous background processing or availability through January 31, 2027.
