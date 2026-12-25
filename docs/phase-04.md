# Phase 4 · Rider locations, search and offline detection

**Walkthrough goal.** Explain why a ping costs one SQL statement, why a silent rider drops out at exactly 60 seconds, and why the nearest result still needs a capacity check during assignment.

Start Docker Desktop with Linux containers and follow the [README](../README.md). You need a running Go API, PostgreSQL with PostGIS, and a rider JWT. The [Phase 2 lab](phase-02.md) explains tokens and the [Phase 3 lab](phase-03.md) explains transactions. Postman is optional. There are no new services or paid dependencies.

## Trace a ping

```mermaid
sequenceDiagram
    participant R as Rider
    participant G as Gin
    participant P as PostgreSQL
    participant W as Future dispatch caller
    R->>G: POST /api/riders/{id}/location with bearer token and lat/lng
    G->>G: Check token, role, owner and coordinates
    G->>P: One conditional UPSERT with database time
    P-->>G: Applied timestamp or no change
    G-->>R: 200 with updated flag
    W->>P: Internal search by pickup point
    P->>P: Filter radius, heartbeat, exclusions and capacity
    P-->>W: Ordered UUIDs and distances in metres
```

### 1. Authentication and validation

Read [auth.go](../internal/httpapi/auth.go) at the POST registration and [location.go](../internal/httpapi/location.go) for the handler. The route reuses the [middleware](../internal/httpapi/middleware.go) from Phase 2.

1. authenticate verifies the signed JWT. requireRole requires rider. requireOwner compares the route ID with the verified subject. Use the exact UUID returned by the server. A rider cannot impersonate someone else by editing the URL.
2. validate decodes the two fields into [auth.Point](../internal/auth/accounts.go). A pointer lets Go distinguish zero from an absent coordinate. A nil field fails validation. Latitude must be between −90 and 90 and longitude between −180 and 180, inclusive. JSON syntax rejects NaN and Infinity. The numeric range comparisons also reject non-finite Go values.
3. updateLocation returns a Gin handler that remembers the store. It passes the verified subject and the request context to Save. The expressions `*point.Lat` and `*point.Lng` read the numbers after the nil checks. A missing rider profile is detected by the database foreign key. No separate lookup is required.
4. A successful example response follows. The local database timestamp uses UTC. updated=false with updated_at=null means an older or tied SQL statement did not change the record. It does not refresh the heartbeat.

```json
{
  "rider_id": "ad6ae0d2-9fee-4e32-b733-b0fe9ea16654",
  "updated": true,
  "updated_at": "2026-12-24T17:51:08.940413Z"
}
```

| HTTP | Example |
|---|---|
| 200 | Saved ping or superseded write |
| 400 | Invalid JSON, string coordinates, extra timestamp field or non-finite literal |
| 401 | Missing, invalid or expired JWT |
| 403 | Wrong role or another rider's path |
| 404 | Verified subject has no rider profile |
| 422 | Missing, null or out-of-range coordinate |
| 500 | Unexpected database failure |

Failures use the existing error object with code, message and request_id. There is no public location listing or search endpoint.

### 2. The data model

[Migration 002](../migrations/002_identities.sql) created the required table and index. No fourth migration or data conversion was necessary.

| Existing field | Meaning |
|---|---|
| rider_id | Primary key gives at most one row per rider. Foreign key references riders.id. |
| position | Required, nonempty geography(Point,4326) containing the latest location. |
| last_seen_at | TIMESTAMPTZ heartbeat. Returned as updated_at on a successful write. |
| rider_locations_geo | GiST spatial index on position. |

The evaluator already creates rider profiles, coordinates and initial database timestamps. It also seeds restaurant pickups. The unchanged [actor generator](../internal/auth/actors.go) supplies the same UUID for the rider, token subject and location row. Ordinary registered riders become discoverable only after their first ping.

**Coordinates.** Latitude measures north or south of the equator. Longitude measures east or west of the prime meridian. PostGIS uses X for longitude and Y for latitude. For the request lat 12.9716 and lng 77.5946, pass X 77.5946 first. SRID 4326 labels WGS 84 longitude and latitude. ST_SetSRID labels the coordinates and does not transform a different system into WGS 84.

**Geography and geometry.** Geometry works in the coordinate system's planar units. A distance between two geometry points in 4326 is measured in degrees. Geography interprets the coordinates on Earth, allowing radius and distance in metres. A cast to geometry in the snapshot query simply lets ST_X and ST_Y read the coordinate components.

### 3. UPSERT and concurrent pings

[internal/locations/location.go](../internal/locations/location.go) contains Store.Save and Store.LatestForOrder. Store holds the existing bounded pool. Save runs a single statement in PostgreSQL's automatic transaction.

```sql
INSERT INTO rider_locations (rider_id, position, last_seen_at)
VALUES ($1, ST_SetSRID(ST_MakePoint($2, $3), 4326)::geography, statement_timestamp())
ON CONFLICT (rider_id) DO UPDATE
SET position = EXCLUDED.position, last_seen_at = EXCLUDED.last_seen_at
WHERE rider_locations.last_seen_at < EXCLUDED.last_seen_at
RETURNING last_seen_at
```

* The bound parameters are the authenticated ID, longitude and latitude. The primary key determines which existing row conflicts. The first ping inserts. Later ones update the existing latest value.
* EXCLUDED is PostgreSQL's name for the proposed row. The WHERE condition requires the incoming timestamp to be strictly later. If statement A starts before B but waits while B commits, A cannot overwrite B. A timestamp tie also preserves the stored value. The concurrency test checks the saved point against the greatest successful timestamp from 40 requests.
* [statement_timestamp()](https://www.postgresql.org/docs/17/functions-datetime.html) is fixed for the command. The server orders writes by database statement start. The payload has no device sample sequence or time, so the server cannot identify old GPS samples that arrive later over the network or wait before entering PostgreSQL.
* RETURNING provides the applied heartbeat without a second query. When the conflict guard skips the update, Scan returns pgx.ErrNoRows. The API acknowledges it without publishing a new position. Each call is synchronous inside the existing HTTP request. It creates no background goroutine.
* LatestForOrder joins orders.id to the assigned rider's location using primary keys. The caller must authorize the order first. An unassigned order or absent point yields pgx.ErrNoRows. A snapshot can be stale, so future tracking must inspect UpdatedAt. Any future publication should follow a successful commit and updated=true. No SSE publisher runs in Phase 4.

### 4. Nearest available riders

Read [search.go](../internal/locations/search.go) and [nearest.sql](../internal/locations/nearest.sql) together. The go:embed directive includes the SQL in the compiled binary. A Go interface describes the one Query method shared by pgxpool.Pool and pgx.Tx. That allows a future worker to pass its transaction. The following is a usage example inside Go, not an HTTP endpoint.

```go
candidates, err := locations.Nearest(ctx, pool, locations.Search{
    Lat: 12.9716,
    Lng: 77.5946,
    RadiusMeters: 5000,
    Limit: 10,
    Exclude: alreadyOffered, // []uuid.UUID or nil
})
```

Search.normalized uses 5,000 metres and 10 candidates for zero values. Negative radius or limit, invalid coordinates and non-finite radius return errors. These are per-call options. The SQL receives longitude, latitude, radius, excluded UUIDs and limit in that order. pgx.CollectRows closes the result rows and maps the selected UUID and distance into Candidate in column order. Check err and then len(candidates) before indexing.

1. The pickup expression creates the restaurant point once in the query. The inner join omits a rider without a location.
2. The exact freshness predicate is `last_seen_at > statement_timestamp() - interval '60 seconds'`. At 59 seconds a rider is fresh. At exactly 60 or 61 seconds the rider is offline. A ping from the server restores freshness automatically. No timer flips a flag. Leaving a stale row in storage does not make the rider eligible.
3. The condition `reserved_slots + active_deliveries < capacity` requires at least one unused slot. With capacity two, one reservation and one active delivery make the rider full.
4. The expression `<> ALL` removes previously offered UUIDs. COALESCE turns a nil exclusion array into an empty list so the condition accepts everyone else.
5. [ST_DWithin](https://postgis.net/docs/ST_DWithin.html) filters to the requested radius. GiST groups spatial bounds into a search tree, so the planner can prune distant regions. A bounding box can contain points outside the circle. The exact distance check removes those extra points.
6. [ST_Distance](https://postgis.net/docs/ST_Distance.html) computes geodesic distance in metres using the geography spheroid by default. SQL orders by distance, then UUID to break ties, before applying the limit. This measures geographical proximity, not travel time on city streets.

**Phase 5 handoff.** A candidate may become full or stale immediately after the query. The future worker must lock the relevant order and rider rows in a consistent order, recheck capacity, freshness and eligibility, and persist a reservation and offer together. A skipped or invalid candidate should cause the worker to consider the next one. No Phase 4 read locks a rider for assignment or modifies capacity.

## How location writes scale

Use this as a 90-second walkthrough answer.

> I divide the number of active riders by the five-second ping interval to estimate average load. One hundred riders generate 20 writes per second on average. They can still send 100 requests almost simultaneously. We tested that burst pattern over loopback HTTP with real JWTs and PostGIS. Each handler validates locally and sends one conditional UPSERT through a pool capped at five connections. PostgreSQL replaces the rider's latest point and heartbeat and returns the timestamp. There is no read-before-write query, historical point stream or goroutine per update beyond ordinary HTTP handling.
>
> The rider's balance of reserved and active deliveries lives on a different row, so routine movement does not rewrite the capacity row that dispatch needs to lock. The foreign key still protects identity and competing pings for the same rider can wait on each other. After 500 successful updates we had 100 latest rows and verified every final point. The local run averaged about 100 ms per ping with P95 around 166 ms. We have measured this particular load, not maximum capacity.
>
> Larger workloads still cost CPU, disk writes, WAL and GiST updates. PostgreSQL creates dead row versions that vacuum must reclaim. Under heavier load I would measure pool wait time, database CPU, lock waits, write volume, vacuum activity, query plans and tail latency before changing the design. A hosted test would also have to account for network latency, sleeping services and free-tier limits.

| Active riders | Arithmetic | Average offered load | Evidence |
|---|---|---|---|
| 100 | 100 / 5 | 20 writes/s | Measured locally at this cadence |
| 1,000 | 1,000 / 5 | 200 writes/s | Calculation only |
| 10,000 | 10,000 / 5 | 2,000 writes/s | Calculation only |

### Measurement and query plans

[TestLocationBenchmark and TestNearestExplain](../internal/httpapi/location_benchmark_test.go) are opt-in so ordinary tests stay fast. The benchmark used Windows/386 Go 1.27.4, Gin via httptest.NewServer over loopback TCP, five pgx connections and Docker PostgreSQL 17.5 with PostGIS 3.5. Evaluation created 100 fresh riders before timing. Five bursts at seconds 0, 5, 10, 15 and 20 ran for five full intervals. At most 100 client goroutines sent requests per burst. Each request timed out after four seconds. Latency measures HTTP send through response decoding. Successful samples require 200 and updated=true. P95 is the nearest-rank 475th sorted sample out of 500.

| Measured quantity | Corrected local run |
|---|---:|
| Window | 25.0001665 seconds |
| Successful requests | 500 |
| Failed requests | 0 |
| Successful throughput | 20.00/s |
| Mean latency | 99.68 ms |
| P95 latency | 165.81 ms |
| Final location rows | 100 |
| Riders with both final coordinates verified | 100 |

The first run failed its final-position assertion because it compared a computed floating-point value directly with the rounded wire decimal. The corrected test checks each UUID and both coordinates at the six decimal places sent by the client. The table reports only the corrected rerun. Timing varies by machine. This is an offered-load check, not a saturation test.

The plan exercise uses another isolated schema with 10,000 synthetic fresh riders spaced 0.01° apart on a 100×100 grid around Bengaluru. It runs ANALYZE and then EXPLAIN (ANALYZE, BUFFERS) on the production SQL with an empty exclusion list and limit ten. The second radius deliberately covers the grid. This separate experiment does not simulate 10,000 moving riders.

| Radius | Observed plan | Qualified rows before LIMIT | Execution time |
|---|---|---:|---:|
| 5,000 m | Bitmap Index Scan on rider_locations_geo, then heap filter and rider primary-key lookups | 69 | 18.947 ms |
| 100,000 m | Sequential scan on riders, then rider_locations primary-key lookups | 10,000 | 38.398 ms |

At 5 km the spatial index produced 81 possible rows. The filter removed 12. At 100 km spatial pruning could save little, and PostgreSQL chose a different join order. Both plans used top-N heapsort for ten results. The planner decides based on statistics, selectivity and estimated costs. A small table may use a sequential scan too. These single query timings include different cache conditions and do not establish a fixed speedup.

## PowerShell lab

Run these commands at the project root in the same PowerShell session. Start the [local stack](../README.md) with EVAL_ENABLED=true in the ignored .env for this lab. Run `docker compose up --build -d` after changing configuration. Disable evaluation when you finish. This example creates four local accounts. Automated tests use disposable schemas.

```powershell
$base = 'http://127.0.0.1:8080'
Invoke-RestMethod "$base/health"
Invoke-RestMethod "$base/ready"
(Invoke-WebRequest -UseBasicParsing "$base/docs").StatusCode
curl.exe -fsS "$base/docs/openapi.yaml" | Select-String 'updateRiderLocation'

$seed = '{"riders":2,"restaurants":1,"customers":1,"near":{"lat":12.9716,"lng":77.5946},"rider_capacity":2}'
$actors = Invoke-RestMethod -Method Post -Uri "$base/api/eval/actors" -ContentType 'application/json' -Body $seed
$rider = $actors.riders[0]
$url = "$base/api/riders/$($rider.id)/location"
$own = @{Authorization="Bearer $($rider.token)"}
$other = @{Authorization="Bearer $($actors.riders[1].token)"}
$customer = @{Authorization="Bearer $($actors.customers[0].token)"}

function Send-TomatoPing($headers, $json) {
    Invoke-RestMethod -Method Post -Uri $url -Headers $headers -ContentType 'application/json' -Body $json
}
$ping = '{"lat":12.9716,"lng":77.5946}'
Send-TomatoPing $own $ping | Format-List *
Send-TomatoPing $own '{"lat":0,"lng":0}' | Format-List *
Send-TomatoPing $own '{"lat":12.9721,"lng":77.5951}' | Format-List *

try { Send-TomatoPing @{} $ping } catch { [int]$_.Exception.Response.StatusCode }
try { Send-TomatoPing $customer $ping } catch { [int]$_.Exception.Response.StatusCode }
try { Send-TomatoPing $other $ping } catch { [int]$_.Exception.Response.StatusCode }
try { Send-TomatoPing $own '{"lat":91,"lng":0}' } catch { [int]$_.Exception.Response.StatusCode }
try { Send-TomatoPing $own '{"lat":0}' } catch { [int]$_.Exception.Response.StatusCode }
try { Send-TomatoPing $own '{"lat":0,"lng":0,"updated_at":"tomorrow"}' } catch { [int]$_.Exception.Response.StatusCode }

$id = [guid]$rider.id
docker compose exec -T db psql -U tomato -c "SELECT ST_Y(position::geometry) AS lat, ST_X(position::geometry) AS lng, last_seen_at, last_seen_at > statement_timestamp() - interval '60 seconds' AS fresh FROM rider_locations WHERE rider_id = '$id'"
```

Expect ok, ready and 200 for documentation. All three pings should report updated=true. The six negative requests should return 401, 403, 403, 422, 422 and 400. The SQL should show one row at latitude 12.9721 and longitude 77.5951. If a minute has passed, fresh becomes false. Send another valid ping and repeat the SQL to see it become true.

### Automated tests

Run the following against local Compose only. The tests create a unique schema with the existing tables. They drop only that schema on cleanup. Without TEST_DATABASE_URL database tests skip. Run the performance commands separately from other heavy work.

```powershell
$env:TEST_DATABASE_URL = 'postgres://tomato:tomato_dev@127.0.0.1:5432/tomato?sslmode=disable'
$env:GIN_MODE = 'release'
go fmt ./...
go vet ./...
go test ./...
go build ./...
go test -v -count=1 ./internal/locations ./internal/httpapi -run 'Location|Nearest|SearchOptions'

$env:LOCATION_BENCHMARK = '1'
go test -v -count=1 ./internal/httpapi -run 'TestLocationBenchmark|TestNearestExplain'
Remove-Item Env:LOCATION_BENCHMARK
```

The last command removes only the temporary opt-in from your PowerShell session. A benchmark prints window, success, failed, throughput, mean, p95, rows and final_positions, followed by both query plans. For supported Linux hosts with a C compiler use `go test -race -count=1 ./...`. The [Phase 3 Docker race instructions](phase-03.md#tests-and-evidence) work on Windows/386.

## Postman lab

1. Use a local collection and set base to http://127.0.0.1:8080. Check GET {{base}}/ready. Import {{base}}/docs/openapi.yaml or open [Swagger UI](http://localhost:8080/docs).
2. POST {{base}}/api/eval/actors with No Auth. Choose Body → raw → JSON. Paste the seed object from the PowerShell lab without the surrounding single quotes.
3. Save the first rider's id and token in private local variables riderID and riderToken. Keep the other rider's and customer's tokens for negative tests. Do not put real secrets in shared collections.
4. POST {{base}}/api/riders/{{riderID}}/location. Under Authorization select Bearer Token and enter {{riderToken}} alone. Use raw JSON with Content-Type application/json.
5. Send `{"lat":12.9716,"lng":77.5946}`. Expect 200 and your rider ID. Send `{"lat":0,"lng":0}` and confirm the timestamp advances.
6. Switch to No Auth for 401. Keep the first rider ID and try the other rider token, then the customer token. Each should return 403. Restore the original token.
7. Send `{"lat":0}` and `{"lat":0,"lng":181}` for 422. Add an updated_at field to a valid ping for 400. Compare the request ID in the error with X-Request-ID.
8. To inspect freshness without waiting, run TestLocationFreshness. It exercises exactly 59, 60 and 61 seconds on a controlled test clock in PostgreSQL. There is no public rider search to use in Postman.

## Code map and test strategy

| Created or modified file | What to explain |
|---|---|
| [internal/httpapi/auth.go](../internal/httpapi/auth.go) | Registers the authenticated route and enforces role and ownership before decoding. |
| [internal/httpapi/location.go](../internal/httpapi/location.go) | Creates the Gin handler, validates the point, calls Save and maps errors. |
| [internal/locations/location.go](../internal/locations/location.go) | Store, Update, coordinate checks, conditional write and private order lookup. |
| [internal/locations/search.go](../internal/locations/search.go) | Search defaults, query interface and typed result collection. |
| [internal/locations/nearest.sql](../internal/locations/nearest.sql) | All distance, availability, exclusion, ordering and limit decisions run inside PostgreSQL. |
| [internal/locations/search_test.go](../internal/locations/search_test.go) | Tests default options, bounds, invalid radius, limit and non-finite values. |
| [internal/httpapi/location_integration_test.go](../internal/httpapi/location_integration_test.go) | Tests seeded identities, missing profile, repeated and concurrent writes, no-location and capacity cases, ordering, exclusions and snapshots. TestLocationFreshness uses a transaction-local view that calculates the ages using the same statement timestamp as the query, then rolls it back and checks recovery on actual rows. Only the test schema manually links a rider to an order. |
| [internal/httpapi/location_benchmark_test.go](../internal/httpapi/location_benchmark_test.go) | Runs opt-in HTTP load and spatial query plan checks. The client uses bounded concurrency and waits for each burst before the next. |
| [internal/httpapi/openapi.yaml](../internal/httpapi/openapi.yaml) | Documents the UUID path, JWT, coordinates, update acknowledgement and errors. |
| [.env.example](../.env.example) | Lists optional local test environment variables. Set them in the Go test process. No new production setting is required. |
| [README](../README.md), [architecture](../ARCHITECTURE.md), [progress](../PROGRESS.md), [AI log](../AI_USAGE.md) and this lesson | Updated endpoints, design, evidence, limitations and study plan. |

## Interview practice

1. **What is a heartbeat?** A server-timed indication that a rider has recently communicated. A stationary rider should still ping.
2. **Why accept zero?** Both the equator and prime meridian are valid coordinates. Pointers distinguish missing input from zero.
3. **Why is longitude first in SQL?** ST_MakePoint takes X then Y. For these coordinates, X is longitude.
4. **What is SRID 4326?** An identifier for the WGS 84 geographic coordinate system.
5. **Why use geography?** PostGIS can measure Earth distances in metres without treating degrees as metres.
6. **What does the primary key accomplish?** It enforces one current location per rider and gives the UPSERT a conflict target.
7. **What does EXCLUDED mean?** It refers to the proposed new row in ON CONFLICT DO UPDATE.
8. **How do racing updates avoid moving a rider backward?** The conflict guard applies only strictly newer database statement timestamps. It cannot detect reordering before SQL starts without device metadata.
9. **Why keep locations separate from capacity?** Frequent position changes stop rewriting the row that dispatch needs for capacity changes. Foreign keys and database resources are still shared.
10. **What happens at exactly 60 seconds?** The strict greater-than cutoff excludes the rider. No background task needs to mark the row.
11. **How can an offline rider return?** A valid fresh ping restores freshness. The radius, exclusions and capacity filters still apply.
12. **Why use a GiST index?** It can narrow the search to plausible spatial bounds before exact calculations.
13. **Why both ST_DWithin and ST_Distance?** The first is an index-aware radius test. The second computes the distance for sorting and display.
14. **Why can a sequential scan be reasonable?** Nearly every row may qualify, or the table may be small enough that index access adds overhead.
15. **How do ties work?** Lower rider UUID sorts first at equal distance, so repeated reads of unchanged eligible data are deterministic.
16. **How are previous offers skipped?** The caller passes UUIDs to exclude. SQL filters them before sorting and limiting results.
17. **Does nearest imply available at acceptance?** No. The result is a snapshot. The worker must revalidate under a transaction before changing capacity.
18. **How many writes did you prove?** Five rounds of 100 successful pings at 20/s over 25 seconds on local hardware. Peak sustainable capacity is unknown.
19. **What does P95 mean?** The nearest-rank 95th percentile is the 475th sorted duration out of 500. At least 95% finished within that duration.
20. **Why withhold a public search endpoint?** Rider coordinates are sensitive. Dispatch needs internal access and the future customer view should be limited to an authorized order.
21. **How would you handle an SSE subscriber reconnecting?** Authorize the order, read its latest committed snapshot and report freshness. Publish only after writes commit.

## Before Phase 5

Study transactional job insertion, River retries, SELECT FOR UPDATE SKIP LOCKED, consistent lock ordering, expiring reservations, unique partial indexes, and idempotent recovery. Be ready to explain how two orders could see the same rider as free and why one locked capacity update must decide which reservation wins. This phase includes no offer, assignment, worker or streaming endpoint.
