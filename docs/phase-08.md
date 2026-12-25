# Phase 8 · Running and auditing a delivery workload

**The question to answer in the walkthrough** is whether two clients can claim the same work. A successful HTTP response alone cannot establish that. We collect a client report, then independently query committed records in a local read-only transaction. We also release competing operations at a barrier to exercise overlap deliberately.

## Concepts before running the tests

- A **unit test** checks a small function in isolation. The movement test advances a rider by a known number of metres and checks that they stop at their destination.
- An **integration test** exercises collaborating components. Gin handlers, signed JWTs, pgx transactions, PostGIS and River jobs run against an isolated schema with real constraints.
- An **end-to-end test** starts outside the app, pays for a synthetic order, observes a real stream, completes delivery and reads the final result through HTTP.
- A **load test** applies a specified arrival schedule and measures the responses. A **stress test** pushes a bottleneck to expose saturation. Six orders competing for four slots with one offer held open is a small deliberate contention case. No maximum sustainable production rate was measured.
- Go's **race detector** instruments memory accesses to catch concurrent reads and writes without synchronization on the executed paths. Two independent transactions could both pass an unsafe check without causing any Go memory race. Database constraints, locks and row counts cover that separate risk.
- A **database invariant** is a rule that must hold across requests. For example, a rider's reservations plus active deliveries must stay between zero and capacity. Closing a delivery must release exactly one slot.

## Local setup on Windows 11

Use PowerShell from the repository root with Go 1.27.4 and Docker Desktop running Linux containers. First generate local .env secrets using [Run on Windows](../README.md#run-on-windows). Use an unquoted PAYMENT_WEBHOOK_SECRET line. No Gemini or cloud account is needed. The simulation creates real synthetic records. Keep it separate from any existing work.

In a fresh shell, start a separate Compose project. Project names isolate the database volume and network. Port overrides avoid collisions with the ordinary development stack.

```powershell
$env:COMPOSE_PROJECT_NAME = 'tomato8'
$env:PORT = '18080'
$env:LOCAL_DB_PORT = '15432'
$env:EVAL_ENABLED = 'true'
$env:AI_ENABLED = 'false'
$env:PAYMENT_WEBHOOK_SECRET = ((Get-Content .env | Where-Object { $_ -like 'PAYMENT_WEBHOOK_SECRET=*' }) -split '=',2)[1]
$env:TEST_DATABASE_URL = 'postgres://tomato:tomato_dev@127.0.0.1:15432/tomato?sslmode=disable'
$env:GIN_MODE = 'release'
$base = 'http://localhost:18080'
docker compose up --build -d
curl.exe --retry 20 --retry-all-errors --retry-delay 1 -fsS "$base/ready"
curl.exe -fsS "$base/health"
curl.exe -fsS -o NUL -w "%{http_code}" "$base/docs"
```

Expect ready, database connected and PostGIS enabled. A new volume can produce temporary 503s while migrations run. The Go CLI reads only PAYMENT_WEBHOOK_SECRET for the simulation. TEST_DATABASE_URL is for the separate tests. Never paste credentials into flags. The local actor hook requires EVAL_ENABLED=true. Close the shell after the exercise to clear its overrides.

## Running the five scenarios

With the ordinary API at localhost:8080 the basic commands are `go run ./cmd/simulator --mode smoke`, `go run ./cmd/simulator --mode standard` and `go run ./cmd/simulator --mode evaluation`. Use the following with the isolated project instead.

```powershell
go run ./cmd/simulator --help
go run ./cmd/simulator --base-url $base --mode smoke --lat 13.9716
go run ./cmd/simulator --base-url $base --mode standard --lat 13.7716
go run ./cmd/simulator --base-url $base --mode evaluation --lat 13.1716
go run ./cmd/simulator --base-url $base --mode race --lat 13.5716
go run ./cmd/simulator --base-url $base --mode recovery --lat 13.3716
```

Use different centres for consecutive runs. The server sees **all** recently active riders within its configured dispatch radius. A rider from a previous run can still receive offers for 60 seconds. Wait at least that long after a successful run before reusing a centre, or choose another area beyond the dispatch radius. Use a fresh isolated project after an interrupted run if open orders remain. The CLI never edits the database to clear a workload.

| Mode | Riders | Customers | Restaurants | Orders | Window | Max drain | Tracked orders |
|---|---:|---:|---:|---:|---:|---:|---:|
| smoke | 5 | 10 | 2 | 10 | 30 s | 90 s | 5 |
| standard | 100 | 200 | 10 | 200 | 60 s | 90 s | 30 |
| evaluation | 100 | 300 | 10 | 300 | 120 s | 90 s | 50 |
| race | 2 | 6 | 1 | 6 | 2 s | 90 s | 6 |
| recovery | 3 | 2 | 1 | 2 | 4 s | 150 s | 2 |

All modes use capacity 2, five-second heartbeats, one-second inbox polls and seed 42 by default. The first order exercises signed payment failures, replay, support, duplicate creation and unauthorized tracking. Invalid or old signatures must return 401, a wrong amount 422 and a replay 409. Expected rejections have their own counter. The order must remain payable after invalid events.

- **Race** retries every creation and payment. Eight accept requests compete per offer. The second order is cancelled in parallel with acceptance. A valid outcome can have either zero winners or one winner whose assignment is then closed. The first offer for the first order is held for 31 seconds and must return OFFER_EXPIRED. Other orders compete for limited capacity.
- **Recovery** reconnects the first stream for a fresh snapshot, waits out an offer, checks that another rider takes it and stops that rider's pings for 65 seconds. Watch for rider_offline with a null ETA followed by rider_online and delivery. The production 30-second and 60-second rules are unchanged. Worker and connection restart checks remain in isolated database tests.

### Flags and repeatability

| Flags | Meaning |
|---|---|
| --mode, --base-url, --allow-remote | Defaults to smoke and http://localhost:8080. A non-loopback target requires explicit opt-in and HTTPS. Redirects are disabled. Run only against a Tomato environment you control and are authorized to load test. |
| --riders, --customers, --restaurants | Counts from 1 to 1,000. The simulator validates returned counts, unique UUIDs, tokens and rider capacities. |
| --orders, --capacity | 1–10,000 orders and 1–1,000 slots. Check the chosen workload fits the available time. |
| --duration, --drain, --timeout | Go durations such as 120s. Maximum window 45m and drain 10m. The 8s request timeout also limits stream opening. Established SSE reads use the run deadline. |
| --ping, --poll, --concurrency | Minimum interval 100ms. Up to 32 concurrent ordinary requests by default, configurable from 1 to 256. |
| --sse | Subscribe to the first N orders, capped at 500 and the order count. These connections have a separate bound. Use zero to disable for normal workloads. Race and recovery require at least two streams, two orders, two riders and concurrency two. |
| --seed, --lat, --lng, --speed | Default centre 12.9716, 77.5946. Speed in simulated km/h, default 54. Stay within ±85 latitude and ±179 longitude. |
| --report | A new JSON file, default reports/&lt;mode&gt;-&lt;run ID&gt;.json. Existing paths are never overwritten. Keep output in ignored reports/. |

The client creates independent random sequences for orders and idle riders. A seed repeats the client inputs for a fixed configuration. The server still randomizes restaurant positions, actor UUIDs and tokens. Scheduling, database load and network timing also vary. Record the configuration, host, version and competing processes when comparing results.

## What happens during a run

```mermaid
flowchart TD
  CLI[Simulator] --> Seed[Create evaluation actors via HTTP]
  Seed --> Pickup[Restaurant JWT reads own pickup point]
  Pickup --> Fleet[Initial rider pings]
  Fleet --> Scheduler[Fixed arrival schedule]
  Scheduler --> Workers[Bounded order workers]
  Workers --> Orders[Create, sign payment, accept, ready]
  Orders --> Queue[Existing durable River dispatch]
  Fleet --> Riders[Per-rider poll, movement and ping loops]
  Queue --> Inbox[HTTP rider inbox]
  Riders --> Inbox
  Inbox --> Accept[Accept offer, move, pick up, deliver]
  Workers --> Streams[Customer SSE readers]
  Accept --> Check[GET final order]
  Streams --> Report[Console and JSON]
  Check --> Report
  Report -. run identifier .-> Audit[Separate local read-only audit test]
  Audit --> DB[(PostgreSQL)]
```

The generator schedules order i at start + i × duration / count. For evaluation this means one arrival every 400 ms. A buffered channel feeds a fixed **worker pool**. Workers stop starting orders at the cutoff. Work already underway can finish during drain. Delayed creation responses count outside the window and cause a failed target. The client waits up to the configured drain and reports outstanding orders on timeout. Ctrl+C cancels work and normally leaves a partial report. A hard process kill cannot write a report.

One goroutine owns each rider's location, random generator and list of active deliveries. A **ticker** provides periodic ticks without a new goroutine for each update. A 250 ms movement tick uses actual elapsed time and the configured speed. The default 54 km/h is a benchmark acceleration of 2.7 times the tracking model's 20 km/h. The simulator never changes the backend's ETA settings. It uses small synthetic areas, local metre conversions, stop-by-stop straight lines and a speed cap. Each rider visits the exact restaurant pickup then the delivery point in order, without route optimization. Server-side pickup coordinates have random jitter, so the client looks up each actual point via authenticated GET /api/eval/pickup. Existing actor JSON remains unchanged.

A buffered channel limits short requests. One shared http.Client and transport allow **HTTP connection reuse**. The client consumes bounded JSON bodies and closes them. SSE uses a header and first-snapshot deadline followed by a separate lifetime. The parent context propagates **cancellation** to requests, timers and streams. WaitGroups join workers, drivers, late requests and stream readers before the report is written. Shared counters use a mutex. The simulator never receives a database connection.

## Automated verification

```powershell
go fmt ./...
go vet ./...
go test -count=1 ./...
go build ./...
go test -v -count=1 ./internal/httpapi -run 'TestCompetitionContract|TestLocalSupportHeader|TestTrackingLifecycle|TestTrackingAccess|TestSupportAuthorizationAndGrounding|TestPaymentVerification'
go test -v -count=1 ./internal/httpapi -run 'TestDispatchBarrierLifecycle|TestDispatchInboxAndAccept|TestDispatchContendedCapacity|TestConcurrentCreate|TestExpirationRaceAndSearchRound|TestCancelRaces|TestAcceptBlockedAcrossDeadline|TestPaymentAndStatusRaces'
$env:REDOCLY_TELEMETRY = 'off'
npx.cmd --yes @redocly/cli@2 lint internal/httpapi/openapi.yaml --extends=minimal --format=summary
```

For Linux race detection use the following from the isolated Compose shell. The container shares the **local API** network namespace so it can reach localhost:8080. The mock secret is passed by environment variable name. The smoke test uses another geographic centre. The mounted source folders are read-only. The HTTP integration tests create and remove only random test schemas.

```powershell
$apiID = docker compose ps -q api
docker run --rm --network "container:$apiID" -e SIM_LOCAL_SMOKE=1 -e PAYMENT_WEBHOOK_SECRET --mount "type=bind,src=$PWD/go.mod,dst=/src/go.mod,readonly" --mount "type=bind,src=$PWD/go.sum,dst=/src/go.sum,readonly" --mount "type=bind,src=$PWD/internal,dst=/src/internal,readonly" --mount "type=bind,src=$PWD/cmd,dst=/src/cmd,readonly" --mount "type=bind,src=$PWD/migrations,dst=/src/migrations,readonly" -w /src -e GIN_MODE=release -e TEST_DATABASE_URL=postgres://tomato:tomato_dev@db:5432/tomato?sslmode=disable golang:1.27.4-bookworm go test -race -count=1 ./...
```

To run the separate audit, set an absolute report path. Go runs a package test from its package directory.

```powershell
$env:SIM_REPORT = (Get-ChildItem reports -Filter 'evaluation-*.json' | Sort-Object LastWriteTime -Descending | Select-Object -First 1).FullName
go test -v -count=1 ./internal/httpapi -run '^TestSimulationAudit$'
Remove-Item Env:SIM_REPORT
```

With GNU Make installed, use `make smoke-test`, `make simulate`, `make load-test`, `make simulate-race`, `make recovery-test`, `make contract-test`, `make race-test` and `make audit`. Add `BASE_URL=http://localhost:18080` for the isolated project. The race-test target runs the contention tests. Use the Docker command above for Go memory race instrumentation. The audit target needs SIM_REPORT. On Windows without Make, use the Go commands above.

When finished with the isolated project, run `docker compose down` in the same shell. It keeps the volume for later review. No database credentials or JWTs belong in a report. Keep reports/ ignored.

## Reading the report

A successful run exits 0. Invalid CLI configuration or a missing secret exits 2. Incomplete work, unexpected responses, observed invariant failures or a failed report write exit 1. The console summarizes latencies. The JSON includes the nonsecret configuration, UTC start and finish, window boundaries, run ID, counts, event names, error groups, durations and endpoint breakdown. Go duration flags in Config serialize as integer nanoseconds. Latency names ending in MS use milliseconds. Empty distributions have Samples=0 and should be treated as unmeasured.

- **Throughput** is completed requests divided by wall time including setup and drain. Successful, ExpectedRejections and unexpected HTTP outcomes contribute to Requests. UnexpectedFailures also counts semantic and completion failures, so it can exceed the number of failed HTTP requests. A stream counts once when opened. Events have their own counter.
- **Mean** is total latency divided by samples. **P50** is the middle observation. **P95** means 95% of samples were at or below that value. **P99** describes the slower tail. The simulator sorts and uses the nearest rank, rounding the rank up. With ten samples P95 equals the maximum. SQL uses percentile_cont, which interpolates.
- **ReadyToObservedOffer** measures from just before the READY call to the first matching inbox observation. This includes HTTP, client scheduling, dispatch and polling delay. **ReadyToAcceptResponse** includes the accept round trip and, in the contention scenario, waiting for the competing calls. In contrast, the audit uses server event timestamps. READY to offer measures database creation time. READY to accepted_at includes rider polling and the server's acceptance decision. It is not solely worker CPU time.
- **PingToSSE** joins a rider ping response and location_updated frame by rider ID and the exact database timestamp in microseconds. The elapsed time is measured on one client clock from sending the ping to reading the complete frame. Receipt may precede the POST response. The initial assignment publishes an existing location. Count that frame but exclude it from live-ping latency. Only matching fresh event samples contribute. This cannot prove that every intermediate ping reached SSE. The separate synchronized tracking benchmark checks every expected frame.
- **ObservedOffers** counts distinct IDs seen through inboxes. ConfirmedExpiredOffers counts explicit OFFER_EXPIRED responses. The customer API cannot reveal all offers that came and went between polls. NegativeCounters, InternalCapacityViolations and ServerAssignmentLatencyMS are null in HTTP reports. An audit against PostgreSQL provides the internal evidence.
- **Accepted** means restaurant acceptance. **Assigned** means the rider accepted an offer. **DeliveredInWindow** counts final state confirmations before the cutoff. **DeliveredDuringDrain** counts confirmations afterward. A cancelled order may have had a valid assignment that was later released.

### Database evidence

The simulator places a new random run UUID in each Idempotency-Key with the form `sim:<run ID>:<index>`. TestSimulationAudit loads the report, requires a loopback database, then opens one read-only repeatable-read transaction. It selects orders by the bound run prefix. It compares order totals, paid rows, accepted assignments, final deliveries and cancellations to the report. It checks for duplicate assignments, duplicate pending offers, open reservations, expired acceptance, missing or duplicate payment effects, unpaid transitions, assignment after cancellation, incorrect closure, negative counters, capacity overflow and mismatched counters. The three live rider counter checks cover the whole local database. The historical slot reconstruction is scoped to the run.

A slot begins at offer creation. Acceptance converts a reservation into an active assignment without requiring an extra slot. An expiration event, cancellation or assignment closure ends occupancy. The SQL window sum replays those timestamps per rider. Database CHECK constraints and unique indexes enforce valid stored values during operation. The audit checks committed evidence. A final query alone cannot see speculative rolled-back updates or guarantee behavior for every possible schedule.

### Contract checklist

TestCompetitionContract compares Gin registrations with the served OpenAPI method/path pairs, runs actual handlers with real PostGIS and checks the response media types. The broader suite and simulator cover the following cases.

| Required endpoint | Expected checks |
|---|---|
| POST /api/eval/actors | Evaluation flag, valid 200 groups, counts, capacities, UUIDs and JWTs, invalid 422 |
| POST /api/orders | Customer JWT, key required, 201 with id/status/total, replay, conflicting payload and concurrent key reuse |
| POST /api/orders/:id/status | Role, legal transition, payment gate, status history, terminal rejection |
| GET /api/orders/:id | Owner or authorized role, forbidden and missing order, final state, rider and payment |
| POST /api/riders/:id/location | Own rider, coordinates, 200 updated_at and rider_id, invalid input |
| GET /api/riders/:id/offers | Rider identity, empty array, exact offer_id and order_id, overdue offer omitted |
| POST /api/riders/:id/offers/:offerId/accept | Offer ownership, expiry and eligibility, one successful assignment, 409 on conflict |
| GET /api/orders/:id/track | JWT, isolation, text/event-stream, first snapshot, status, assignment, location, ETA changes, reconnect and terminal cleanup |
| POST /api/payments/webhook | Exact raw HMAC, valid event, old timestamp or bad MAC 401, amount mismatch 422, replay 409 |
| POST /api/support/ask | Owner, rejection before inference, status, nullable ETA, delay and fallback, four representative questions |
| GET /docs | Public 200 HTML loading /docs/openapi.yaml, YAML media type, matching operations and Redocly lint |

JSON error assertions check error.code, error.message and the matching X-Request-ID. JWT failures return 401 and authorization failures 403. A validly signed payment uses its own signature authentication. The additional GET /api/eval/pickup requires the restaurant's own JWT. A request with X-Support-Mode set to fallback copies the support service with the provider disabled for that request. TestLocalSupportHeader injects a selector that would fail the test if called.

## Local results · December 25, 2026

Go 1.27.4 on Windows/386 drove the HTTP runs. Docker 29.9.3 reported Linux x86_64, 14 logical CPUs and 7,925,460,992 bytes of memory available to Docker. PostgreSQL 17 with PostGIS 3.5, River and the API ran on the same machine. These are shared local resources. Some runs overlapped other tests in separate geographic areas or schemas. This is a localhost demonstration without TLS, WAN, platform sleep or serverless database wake-up.

The final measurements below use seed 42. All scenarios finished with zero unexpected failures, zero outstanding orders, no observed cross-order frames and no unexpected stream disconnects. The smoke row is the rerun after correcting the latency measurement.

| Scenario | Created in window | Delivered in window + drain | Cancelled | Elapsed s | Requests | Expected rejections | Requests/s |
|---|---:|---:|---:|---:|---:|---:|---:|
| Smoke | 10 | 5 + 5 | 0 | 65.79 | 478 | 6 | 7.3 |
| Standard | 200 | 130 + 70 | 0 | 98.30 | 12,662 | 6 | 128.8 |
| Evaluation | 300 | 254 + 46 | 0 | 162.18 | 20,970 | 6 | 129.3 |
| Race | 6 | 0 + 5 | 1 | 50.18 | 221 | 55 | 4.4 |
| Recovery | 2 | 0 + 2 | 0 | 116.35 | 375 | 7 | 3.2 |

| Scenario | DB READY to offer p95 ms | DB READY to accept p95 ms | Client first offer p95 ms | Client acceptance p95 ms | Ping to SSE p95 ms | Matched pings |
|---|---:|---:|---:|---:|---:|---:|
| Smoke | 225.06 | 1,277.43 | 1,350.16 | 1,361.56 | 9.13 | 12 |
| Standard | 63.68 | 995.50 | 995.03 | 1,001.43 | 8.98 | 104 |
| Evaluation | 77.57 | 979.37 | 975.86 | 986.82 | 11.17 | 173 |
| Race | 14,728.15 | 28,698.25 | 19,643.62 | 30,982.26 | 10.25 | 15 |
| Recovery | 10.65 | 30,041.55 | 1,272.73 | 31,622.23 | 13.85 | 5 |

The evaluation workload reached 2.5 created orders per second during the 120-second window. All 300 completed after allowing drain. It sent 3,300 pings, opened 50 SSE subscriptions, read 891 events and verified four grounded support responses. HTTP latency was 4.79 ms mean, 3.82 ms P50, 10.34 ms P95, 19.07 ms P99 and 118.63 ms maximum. Of 223 location frames, 50 carried the assignment baseline and 173 were matched live updates. All 300 payments, deliveries and assignments appeared in PostgreSQL. Every audited run had a reconstructed peak of two slots and zero history violations. The standard and evaluation runs met the two-second dispatch and one-second tracking targets on this machine. Race intentionally saturated capacity. Recovery deliberately withheld acceptance. Both show the resulting long waits.

The first smoke report showed **4,010.82 ms tracking p95** across 17 frames, missing the one-second target. The original calculation mixed previously stored assignment points with newly sent pings. The corrected calculation excludes only that baseline timestamp, and a unit test checks this distinction. The rerun measured 9.13 ms across 12 fresh frames. The first SQL audit also failed with SQLSTATE 42803. Adding the READY event timestamp to GROUP BY fixed the aggregate query. All six reports including the initial smoke report subsequently passed the read-only audit.

The one-second polling interval accounts for much of the observed offer latency. In evaluation 14,898 requests were inbox polls. Every SSE stream consumes a connection. Rider updates fan out to subscribed orders, which compete with normal traffic for a bounded pool. Geography, arrival patterns, token lifetimes and server-side jitter limit repeatability. Free hosting has cold starts and quotas. No remote or paid load test was run. Live Gemini verification is deferred to Phase 10.

### Regression checks and scope

The native formatting, vet, uncached tests with local PostGIS and build passed. The full Docker Linux race suite passed with SIM_LOCAL_SMOKE enabled. The API image built, Redocly minimal lint passed and /docs served the 0.8.0 specification. GNU Make was unavailable on the Windows host. The eight recipes were dry-run using GNU Make in a Linux container. Verification used native Go and locally compiled executables. The optional external Gemini test stayed off.

The earlier opt-in tests passed separately. TestDispatchLoad assigned all 300 orders with no failed requests, duplicates, negative counters, late acceptance or over-capacity observations. Its database offer p95 was 661.37 ms. Its in-process three-order bursts over 100 seconds differ from the standalone HTTP arrival schedule. TestLocationBenchmark committed all 500 updates at 20/s with 100 correct final positions. TestNearestExplain passed. TestTrackingLoad delivered 1,200 of 1,200 synchronized location frames across 100 clients over 60 seconds. Its mean was 253.34 ms and p95 was 346.82 ms. There were zero unexpected disconnects, no remaining subscriptions, 38 process goroutines before and after and a peak of five out of five database connections. This synchronized workload puts more pressure on the pool than the staggered simulator.

## Implementation map

| Path | Main functions and responsibilities |
|---|---|
| cmd/simulator/main.go | options validates presets, flag overrides, coordinates and the permitted origin. main reads the secret, installs an interrupt context and sets the exit code. |
| cmd/simulator/http.go | request builds requests. call limits concurrency, applies deadlines, closes bodies and checks status and JSON. seed validates actors and reads pickup points. signature and pay sign the exact bytes and exercise negative cases. status and ask check authoritative results. |
| cmd/simulator/run.go | newSimulation sets up the shared client and run ID. run controls workers, fleet and clock. sleep observes cancellation. place creates, checks, pays and releases an order. verifyFinal checks the customer view and records the completion window. |
| cmd/simulator/rider.go | randomPoint and move produce bounded local travel. drive controls tickers. step manages pickup and delivery. ping records the timestamp. poll detects offers and schedules the late request. accept handles concurrency and checks the assignment. |
| cmd/simulator/stream.go | subscribe waits for a valid snapshot, manages recovery connections and closes terminal streams. frame parses SSE, checks order identity and freshness, then records event times. |
| cmd/simulator/report.go | record and fail protect metrics. summarize calculates nearest-rank percentiles. finish checks totals, prints endpoint summaries and exclusively creates the JSON report. |
| cmd/simulator/simulator_test.go | Presets, origin validation, deterministic movement, percentiles, bounded concurrency, blocked redirects, cancellation, privacy, event isolation and opt-in live local smoke. |
| internal/httpapi/contract_test.go | fields, TestCompetitionContract and TestLocalSupportHeader verify response shapes, methods, authentication and zero external calls. |
| internal/httpapi/dispatch_barrier_test.go | TestDispatchBarrierLifecycle combines existing simultaneous requests, real River work, final cancellation and exact counter checks. |
| internal/httpapi/simulation_audit_test.go | TestSimulationAudit reads an existing report and queries database evidence separately. |
| internal/httpapi/auth.go, internal/httpapi/support.go, internal/support/service.go | Mount registers the evaluation-only pickup handler. ask uses LocalOnly when explicitly requested. |
| internal/httpapi/openapi.yaml | Documents the optional support header and pickup route in 0.8.0. |
| Makefile, docker-compose.yml, .env.example | Reusable commands, optional local database host port and setup notes. |
| .gitignore, .dockerignore | Keep default reports and simulator binaries out of commits and simulator sources out of the API build context. |
| README.md, ARCHITECTURE.md, PROGRESS.md, AI_USAGE.md, docs/phase-08.md | Startup, design, evidence, assistance log and this learning guide. |

## Two-minute walkthrough

1. Show the API contract test. The client can only see JSON, HTTP codes and authorized event streams. Show the report fields where internal evidence is explicitly null.
2. Open [TestDispatchBarrierLifecycle](../internal/httpapi/dispatch_barrier_test.go). Release 100 copies of the same create request together. Verify one persisted order. Repeat with 100 copies of one signed payment. Verify one payment.
3. Point to the queue insert inside the READY transaction and the order lock in [dispatch.go](../internal/dispatch/dispatch.go). A worker rechecks state after waiting for that lock. A partial unique index also limits outstanding offers per order.
4. Release 100 accepts. Exactly one succeeds. In [offers.go](../internal/dispatch/offers.go) the server checks expiry after acquiring locks and atomically exchanges a reservation for an active delivery. The assignment primary key enforces one assignment per order. Competing cancellation closes the winner or prevents assignment entirely.
5. Open the evaluation report and run the audit. Compare 300 payments and terminal deliveries to the assignment records. Explain the difference between 77.57 ms for creating an offer and 975.86 ms until a client notices it. Show 254 deliveries during the window and the remaining 46 during drain.
6. Show the tracking and recovery tests. A reconnect gets a complete authorized snapshot. A stale heartbeat clears ETA. Closing streams releases their subscriptions.

## Interview practice

1. **Why keep a standalone simulator when integration tests already exist?** It checks real request encoding, transport, connection reuse, streaming and the deployed API entry point. Integration tests can also inspect internal state and deliberately arrange difficult races.
2. **What does a synchronization barrier accomplish?** All contenders wait on a channel. Closing it releases them together, increasing the opportunity to overlap. Exact CPU scheduling is still nondeterministic.
3. **How do 100 identical submissions yield one order?** A unique customer, endpoint and key tuple selects one creator. Matching retries reuse the stored response. A different payload conflicts.
4. **How do you prevent two riders winning?** Lock the order, verify the pending offer and rider, then insert an assignment whose primary key is the order ID. A competing transaction must observe the committed winner.
5. **How do reservations protect capacity?** A pending offer already occupies a slot. Acceptance transfers that slot to active work in one transaction. A constraint limits the combined count.
6. **What happens if a rider accepts just after expiry?** The locked database update checks the actual time after contention. A late attempt receives 409. The expiry path releases the reservation and queues another search exactly once.
7. **Why can a cancelled order have an assignment row?** Acceptance can commit just before cancellation. The assignment then becomes closed history. Its creation must never follow cancellation.
8. **Why run the race detector and SQL tests?** The detector finds unsynchronized accesses in executed Go code. SQL tests check transactional outcomes across separate connections and workers.
9. **What proves that a payment is authentic and idempotent?** The server verifies the signed timestamp and raw bytes. Unique event and order keys prevent duplicate success. The test repeats the exact event and counts committed payment records.
10. **Why do we separate generation and drain?** Otherwise a slower system could appear to meet the arrival target by silently extending the measurement window.
11. **Why use workers and a semaphore?** Workers bound the number of order workflows. The semaphore also limits requests from independent rider loops and competing accepts.
12. **What does a context cancel?** It signals the client, pending requests, timers and readers to stop. The program still waits for their goroutines and closes resources.
13. **Why give SSE a separate timeout?** A valid stream may last longer than a normal request. Its first snapshot must arrive promptly. Its lifetime follows cancellation or the drain deadline.
14. **How do you measure end-to-end tracking latency?** Correlate the ping and event using the database heartbeat timestamp and rider ID. Subtract client send time from client receive time. Initial saved positions are counted separately.
15. **Can p95 be low while some customers wait longer?** Yes. Up to the slowest 5% may exceed p95. Inspect p99, maximum, sample count and failures too.
16. **What is the role of a deterministic seed?** It reproduces the client's choices. It cannot fix scheduling, backend-generated positions or network load.
17. **Why did the race workload exceed the normal dispatch target?** Two riders can reserve four slots. Six competing orders and a deliberately withheld acceptance make some orders wait for eligibility.
18. **How can a harness produce a misleading pass?** It might ignore failed requests, include old timestamps, count expected conflicts as outages, or report unobserved internal counters as zero. This project separates those measurements and checks committed evidence.
19. **Why use an independent audit?** An HTTP client may miss a transient offer or a database row. A read-only snapshot can compare multiple tables to the finished workload without changing it.
20. **Can these tests guarantee a 50,000-order day on free hosting?** No. They cover a local workload and a limited set of failures. Hosting limits, cold starts, sustained demand and network latency require separate validation.

## Study for Phase 9

Review [geospatial search](../internal/locations/nearest.sql), [capacity transactions](../internal/dispatch/offers.go), [existing contention tests](../internal/httpapi/dispatch_race_test.go) and [tracking ETA](../internal/tracking/eta.go). Sketch how adding a second stop affects remaining distance, pickup order, customer isolation and delay budgets. Study token buckets, fairness under sustained demand and how to compare a proposed scheduling rule against the same baseline. Bonus implementation awaits approval.
