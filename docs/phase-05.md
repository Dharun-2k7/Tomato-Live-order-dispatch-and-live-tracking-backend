# Phase 5 · Asynchronous rider dispatch

**Goal** — a paid order reaches READY, a nearby rider gets a timed offer, and only its owner can convert a reservation into a delivery. Try the [walkthrough](#powershell-walkthrough) before reading the SQL.

## What to know first

- Go handlers process one request. River invokes a worker separately. The two share code and a connection pool inside one binary, so the free deployment needs one web service.
- A transaction commits all writes together or rolls them back. A worker cannot see an uncommitted READY job. A row lock makes another writer wait or skip that row. A constraint makes PostgreSQL refuse an invalid final value.
- PostGIS geography measures distance on Earth in metres. Review [Phase 4](phase-04.md) for the GiST index, strict 60-second cutoff and updated coordinates. The search result can go stale while the worker tries to reserve.
- Read [Phase 3](phase-03.md) for payment, idempotency and cancellation. Restaurant ACCEPTED and rider offer ACCEPTED are separate facts. The latter leaves food status READY.
- Use Go 1.27.4, Docker Desktop with Linux containers and PowerShell. Follow [README](../README.md#run-on-windows) to generate local secrets. Enable EVAL_ENABLED=true in .env for this controlled walkthrough. Never publish .env.

## From request to delivery

```mermaid
sequenceDiagram
    participant Shop
    participant API as Gin
    participant DB as PostgreSQL + PostGIS
    participant Jobs as River worker
    participant Rider
    Shop->>API: READY
    API->>DB: Lock order, check payment and transition
    API->>DB: Commit READY + event + dispatch_order
    API-->>Shop: 200 READY
    Jobs->>DB: Read committed job, lock order, search nearest
    Jobs->>DB: Lock capacity and location, recheck
    Jobs->>DB: Commit reservation + PENDING + expire_offer
    Rider->>API: GET own offers
    API-->>Rider: offer_id and order_id
    alt Timely acceptance
        Rider->>API: POST accept
        API->>DB: Lock, check clock, commit assignment + counters + event
        Rider->>API: PICKED_UP then DELIVERED
        API->>DB: Close assignment and free active slot on delivery
    else Deadline reached
        Jobs->>DB: Expire once, release reservation, record event, queue search
    end
```

A worker can start as soon as the transaction commits, even before the client receives the HTTP response. A successful READY response promises durable work. It does not promise a rider has already accepted.

### Database relationships

| Relation | Meaning and protection |
|---|---|
| orders | dispatch_round groups candidate exclusions. dispatch_backoff caps the retry exponent. dispatch_after is the earliest next search. A partial index supports recovery. The existing rider_id references a matching assignment by order and rider. |
| dispatch_offers | Each UUID belongs to one order and rider. A partial unique index allows one PENDING row per order. Other indexes cover rider inboxes, pending deadlines and EXPIRED or REJECTED candidates. The worker creates a 30-second window from one database clock sample. An ACCEPTED timestamp must be inside that window. |
| assignments | order_id is the primary key because Phase 5 has no reassignment after acceptance. The composite foreign key ties the offer, order and rider together. ACTIVE becomes DELIVERED or CANCELLED with closed_at. The closed row retains history. |
| riders and rider_locations | Existing checks enforce nonnegative counters and a sum at most capacity. The separate location row stores one current geography point and server timestamp per rider. |
| order_events | STATUS keeps the original transition checks. OFFER_ACCEPTED names the rider and OFFER_EXPIRED has a null system actor. Both link to an offer, are unique per offer and type, and preserve READY. History stays append-only. |
| river_job and river_migration | River persists immediate and scheduled work and tracks its own version history. Completed jobs have a one-hour retention setting. Order history lives separately. |

Migration 004 expects any pre-existing non-null orders.rider_id to have a matching assignment. The original API never populated that field. If a development database contains old hand-written fixtures, inspect them before upgrading. The migration deliberately fails on unmatched references.

### One capacity-two rider

| Action | Reserved | Active | Free |
|---|---:|---:|---:|
| Rider pings | 0 | 0 | 2 |
| Offer A | 1 | 0 | 1 |
| Offer B | 2 | 0 | 0 |
| Accept A | 1 | 1 | 0 |
| B expires | 0 | 1 | 1 |
| Pick up A | 0 | 1 | 1 |
| Deliver A | 0 | 0 | 2 |

A reservation holds room while the rider decides. Requiring a spare third slot at acceptance would incorrectly reject A. A pending cancellation releases a reservation. A permitted cancellation after assignment closes the active assignment, clears orders.rider_id and flags a paid order REFUND_REQUIRED. Pickup prevents later cancellation. No refund is sent by this mock.

### Locking and transactions

Acquire only needed rows, in this order. Existing order → existing offer → rider capacity → current location → assignment changes. New rows are inserted within the owning transaction.

| Operation | Work protected by the transaction |
|---|---|
| READY | Lock the order, validate, write status and event, then use [River InsertTx](https://riverqueue.com/docs/transactional-enqueueing) on the same pgx.Tx. A rollback removes all three. |
| Dispatch | Lock a paid, unassigned READY order. An existing pending offer either blocks another offer or is expired. Search up to 100 eligible candidates by distance and UUID. FOR UPDATE SKIP LOCKED skips a busy rider. Check capacity again, lock the latest location FOR SHARE and recheck distance and age. A conditional increment, offer and [scheduled expiration](https://riverqueue.com/docs/scheduled-jobs) commit together. |
| Acceptance | A read-only lookup finds the order ID. Lock the order, offer, rider and location. Check ownership, readiness, eligibility and reservation. A single clock_timestamp() supplies both the strict deadline comparison and accepted_at. Conversion, assignment, order reference and event commit together. An eligibility failure rolls everything back. |
| Expiration | After the order lock, only an UPDATE matching PENDING and due can return a rider to release. Record expiry and queue redispatch in that transaction. An early job is snoozed. A stale job cannot change a newer offer. A late HTTP accept can perform the same cleanup and returns 409 after commit. |
| Cancellation and completion | Lock and validate the order first. Invalidate any pending offer before releasing its reservation. For accepted work, decrement active deliveries and close the one ACTIVE row atomically. Invalid duplicate transitions return 409. |
| Recovery | Collect up to 200 candidate IDs, release the connection and enqueue dispatch. Each job follows the same order-first protocol. |

A busy rider may cause a more distant eligible rider to win. Expiration or rejection excludes the rider for the current round. When no alternatives match, advance the round and wait DISPATCH_ROUND_DELAY_SECONDS, default 5. A lock conflict alone does not clear exclusions. REJECTED is supported in storage and search. There is no rejection endpoint in this phase.

### Failures and resource limits

- With no rider, store the next due time and enqueue a new search after 1, 2, 4, 8 and then 16 seconds. A temporary shortage cannot exhaust an attempt count. The schedule is approximate. The database deadline is strict.
- WithTx retries a complete transaction at most three attempts for serialization failure (40001) or deadlock (40P01). Each failed attempt has already released its locks. A network failure during commit can leave the outcome unknown. Check the order before retrying. River handles job errors and duplicate executions re-read current state.
- Startup runs embedded SQL followed by [River migrations](https://riverqueue.com/docs/migrations). Only then does River start. The elected leader schedules [reconciliation](https://riverqueue.com/docs/periodic-jobs) on startup and every 30 seconds. It finds expired offers and unassigned READY orders overdue by at least five seconds. A large backlog takes multiple passes. Committed offers always have a durable expiration job. A crash before commit leaves no reservation.
- One direct pgx pool defaults to five and three concurrent workers. The River listener takes an extra session outside that pool. Reserve room for deployment overlap and a future notification listener. Never acquire a second pool connection inside an order transaction. [Graceful shutdown](https://riverqueue.com/docs/graceful-shutdown) drains HTTP, then River, then closes the database.
- Render Free sleep pauses processing. Clients can see a cold start and an expired reservation can wait for cleanup. Neon compute, connections and storage are limited. Queue maintenance can keep a database active while the web process runs. No keep-alive, paid service or continuous availability guarantee through January 31, 2027.

## Implementation map

| File | Start here |
|---|---|
| migrations/004_dispatch.sql | Read the partial unique index and composite foreign keys first. |
| internal/dispatch/jobs.go | New registers the three typed workers. enqueue shares the caller's transaction. Reconcile repairs overdue work. |
| internal/dispatch/dispatch.go | Dispatch locks the order. findRider uses Phase 4 search. eligible locks location. reserve creates the offer. one rejects unexpected row counts. |
| internal/dispatch/offers.go | Offers filters by database time. Accept makes the assignment. Expire and expireLocked implement the shared deadline rule. |
| internal/dispatch/lifecycle.go | OnTransition handles READY, CANCELLED and DELIVERED. |
| internal/database/transaction.go | WithTx bounds retries for known database aborts. |
| internal/database/migrate.go, postgres.go and cmd/api/main.go | Run River migration, start workers after schema setup, report readiness and drain on exit. |
| internal/orders/store.go | Keep status, history, rider reference and dispatch changes in one transaction. |
| internal/httpapi/auth.go, offers.go and openapi.yaml | Mount protected routes. list returns an empty array. accept maps errors to the existing JSON envelope. |
| internal/httpapi/dispatch_integration_test.go | Fixtures, actor permissions, one winner among 100 and consistency queries. |
| internal/httpapi/dispatch_race_test.go | Contention, deadlines, cancellations, scheduled retry, restart and database connection recovery. |
| internal/httpapi/dispatch_load_test.go | Optional two-minute workload with database measurements. |
| internal/httpapi/{auth,integration,orders_integration,location_integration}_test.go | Initialize isolated queues, check router setup, replace manual rider links and verify enqueue rollback. |
| internal/config/config.go and config_test.go | Parse and validate worker count, radius and round delay. |
| go.mod, go.sum, .env.example, docker-compose.yml, render.yaml and .github/workflows/ci.yml | Pin River v0.51.3, provide configuration and verify both migration histories in CI. |

## PowerShell walkthrough

Run the README setup first, set EVAL_ENABLED=true locally and run `docker compose up -d --build`. Wait for /ready. Use a test area without other online riders. Run the block together so the offer stays fresh. The sleep below only paces the demo client.

```powershell
$ErrorActionPreference = 'Stop'
$base = 'http://localhost:8080'
$api = "$base/api"
$env:PAYMENT_WEBHOOK_SECRET = ((Get-Content .env | Where-Object { $_ -like 'PAYMENT_WEBHOOK_SECRET=*' }) -split '=',2)[1]
function Send-TomatoJson($url,$headers,$body) {
    Invoke-RestMethod -Method Post -Uri $url -Headers $headers -ContentType 'application/json' -Body $body
}
Invoke-RestMethod "$base/ready"
$seed = '{"riders":1,"customers":1,"restaurants":1,"near":{"lat":12.9716,"lng":77.5946},"rider_capacity":2}'
$a = Send-TomatoJson "$api/eval/actors" @{} $seed
$r = $a.riders[0]
$customer = @{Authorization="Bearer $($a.customers[0].token)"}
$shop = @{Authorization="Bearer $($a.restaurants[0].token)"}
$rider = @{Authorization="Bearer $($r.token)"}
$create = $customer.Clone()
$create['Idempotency-Key'] = [guid]::NewGuid().ToString()
$body = @{restaurant_id=$a.restaurants[0].id; total=45000; delivery_location=@{lat=12.98;lng=77.60}} | ConvertTo-Json -Compress
$o = Send-TomatoJson "$api/orders" $create $body
$url = "$api/orders/$($o.id)"
$o
$event = go run ./cmd/mockpayment -order $o.id -amount 45000 | ConvertFrom-Json
Send-TomatoJson "$api/payments/webhook" @{'X-Signature'=$event.signature} $event.body
Send-TomatoJson "$url/status" $shop '{"status":"ACCEPTED"}'
$inbox = "$api/riders/$($r.id)/offers"
Send-TomatoJson "$api/riders/$($r.id)/location" $rider '{"lat":12.9716,"lng":77.5946}'
Send-TomatoJson "$url/status" $shop '{"status":"READY"}'
$offer = $null
foreach ($attempt in 1..20) {
    $list = Invoke-RestMethod $inbox -Headers $rider
    $offer = $list.offers | Where-Object { $_.order_id -eq $o.id }
    if ($offer) { break }
    Start-Sleep -Milliseconds 500
}
if (!$offer) { throw 'No offer found. Check worker logs and other nearby riders.' }
$accept = "$inbox/$($offer.offer_id)/accept"
Invoke-RestMethod $accept -Method Post -Headers $rider
Invoke-RestMethod $url -Headers $customer
Send-TomatoJson "$url/status" $rider '{"status":"PICKED_UP"}'
Send-TomatoJson "$url/status" $rider '{"status":"DELIVERED"}'
Invoke-RestMethod $inbox -Headers $rider | ConvertTo-Json -Compress
```

Expect PLACED with PENDING payment, PLACED with PAID, ACCEPTED, READY, a pair of UUIDs, READY with rider_id, PICKED_UP, DELIVERED and finally `{"offers":[]}`. Repeating the accept returns 409 OFFER_UNAVAILABLE. For a timeout, repeat with a new key, pause for 31 seconds before accepting and use the saved original offer ID. Expect 409 OFFER_EXPIRED. Cancel a leftover READY demo order with the restaurant token.

```powershell
docker compose exec -T db psql -U tomato -c "SELECT kind,state,count(*) FROM river_job GROUP BY kind,state"
docker compose exec -T db psql -U tomato -c "SELECT order_id,rider_id,status,search_round,expires_at,accepted_at FROM dispatch_offers ORDER BY created_at DESC LIMIT 5"
docker compose exec -T db psql -U tomato -c "SELECT id,capacity,reserved_slots,active_deliveries FROM riders WHERE id='$($r.id)'"
```

## Postman

1. Import http://localhost:8080/docs/openapi.yaml. Use http://localhost:8080 as base. Send JSON bodies as raw application/json.
2. POST /api/eval/actors with the seed JSON above. Save the three IDs and tokens privately. Select **Bearer Token** for each role's requests. Paste just the token.
3. POST /api/orders as the customer with a fresh Idempotency-Key and `{"restaurant_id":"<restaurant UUID>","total":45000,"delivery_location":{"lat":12.98,"lng":77.60}}`. Save the order ID.
4. Set the local payment environment variable as above. In PowerShell run `$event = go run ./cmd/mockpayment -order <order UUID> -amount 45000 | ConvertFrom-Json` with the real UUID. Copy `$event.body` exactly into POST /api/payments/webhook and `$event.signature` into X-Signature. Choose No Auth. Reformatting invalidates the signature.
5. POST /api/orders/{id}/status as the restaurant with `{"status":"ACCEPTED"}`. Send the rider's location using POST /api/riders/{id}/location and the point above. Continue pings every five seconds. Send READY as the restaurant.
6. GET /api/riders/{id}/offers as that rider. Poll until the order appears. Within 30 seconds POST /api/riders/{id}/offers/{offerId}/accept with an empty body. GET the order as the customer and verify READY with the rider ID.
7. POST PICKED_UP and DELIVERED as the assigned rider using the status endpoint. Verify empty offers and zero load. Try a different rider token for a 403. Use a fresh order to test cancellation before pickup.

## Repeat verification

Use the local Compose database only. The tests create and drop randomly named schemas. The recovery test also terminates one connection it owns. Set TEST_DATABASE_URL explicitly. A skipped integration test provides no database evidence.

```powershell
$env:GIN_MODE = 'release'
$env:TEST_DATABASE_URL = 'postgres://tomato:tomato_dev@127.0.0.1:5432/tomato?sslmode=disable'
go fmt ./...
go vet ./...
go test -count=1 ./...
go build ./...
go test -v -count=1 ./internal/httpapi -run 'TestDispatch|TestExpiration|TestAcceptBlocked|TestCancelRaces|TestRiver|TestTransitionHook'
$env:DISPATCH_LOAD = '1'
go test -v -count=1 -run '^TestDispatchLoad$' ./internal/httpapi
Remove-Item Env:DISPATCH_LOAD
```

For Linux race detection from PowerShell on this Windows machine run the following from the repository root.

```powershell
$network = docker inspect (docker compose ps -q db) --format '{{range $name, $v := .NetworkSettings.Networks}}{{$name}}{{end}}'
docker run --rm --network $network --mount "type=bind,src=$PWD/go.mod,dst=/src/go.mod,readonly" --mount "type=bind,src=$PWD/go.sum,dst=/src/go.sum,readonly" --mount "type=bind,src=$PWD/internal,dst=/src/internal,readonly" --mount "type=bind,src=$PWD/cmd,dst=/src/cmd,readonly" --mount "type=bind,src=$PWD/migrations,dst=/src/migrations,readonly" -w /src -e GIN_MODE=release -e TEST_DATABASE_URL=postgres://tomato:tomato_dev@db:5432/tomato?sslmode=disable golang:1.27.4-bookworm go test -race -count=1 ./...
```

### Local results · December 24, 2026

The Go format, vet, uncached test and build commands completed successfully. The Linux Docker race run passed with PostGIS enabled. Docker built and served the updated API. Four application migrations and eight River migration records were observed. Redocly minimal lint passed and curl confirmed both routes in the served 0.5.0 document. PowerShell returned YAML as bytes, which caused a direct string comparison to fail.

An initial native and Linux test run failed TestDocsAndValidation because that test passed a nil pool and ignored a router initialization error. The corrected test provides a lazy pool and checks setup errors. Both full reruns passed. The separate Phase 4 location benchmark was not rerun. The opt-in dispatch workload ran separately.

| Test | Observed outcome |
|---|---|
| TransitionHookRollback, DispatchInboxAndAccept | READY and job committed together or both rolled back. No inline selection. Owner checks, missing IDs, moved rider, empty inbox, one of 100 concurrent accepts, one of 12 deliveries and counter agreement passed. |
| DispatchContendedCapacity | 16 calls on one order produced one pending offer. Across 50 orders and one online capacity-two rider, two held reservations and 48 were scheduled. Cancellation freed a slot for another order. |
| DispatchEligibility | Offline and distant candidates produced no offer. Locking the closest rider allowed the next rider to win. |
| ExpirationRaceAndSearchRound | Early job snoozed. Due offers disappeared from the inbox. Concurrent expiry and late acceptance released once, offered the next rider and rejected the old ID. Round reset and accepted cancellation passed. |
| AcceptBlockedAcrossDeadline | Observed the waiting database transaction before the deadline. Releasing the lock after it produced 409 OFFER_EXPIRED and zero assignments. |
| CancelRaces | Cancellation against dispatch and acceptance left no pending offers, active assignments or capacity leaks. Paid orders required refunds. |
| RiverScheduledRetryAndExpiry, RiverRecovery | Actual scheduled retry, accelerated deadline, replacement worker, missing job, overdue reservation, isolated session loss and new dispatch passed. |
| Earlier phases | Health, auth, order permissions, idempotency, payment, location and search regression suite passed. |

The live local PowerShell demo completed delivery and returned an empty inbox. A second run stopped the web process for 31 seconds during an open offer. The database showed EXPIRED after restart before the acceptance request. The saved ID returned 409 OFFER_EXPIRED. Cancelling the demo order left both rider counters at zero. These local demos left test actors, one delivered order and one cancelled order in the Compose volume.

During a separate local Compose database outage, /health returned 200 and /ready returned 503. Readiness recovered after PostgreSQL restarted. Stopping the API with a 25-second Docker grace period produced exit code 0. After restart, readiness succeeded and River completed another reconciliation.

### Workload measurements

100 moving riders with capacity two, one restaurant, one customer, three River workers and a five-connection pool. Three concurrent orders each second for 100 seconds, then 20 seconds to drain. Each rider polled every second, pinged every five seconds and delivered five ticks after pickup. Gin handlers ran in-process using httptest with real Docker PostgreSQL, PostGIS and River. This excludes TCP, HTTPS and public hosting overhead.

| Metric | First run | Final location-lock query |
|---|---:|---:|
| Measured window | 120.02 s | 120.02 s |
| Requests after seeding | 16,500 | 16,500 |
| Successful pings | 2,400 | 2,400 |
| Offers created | 300 | 300 |
| Assignments / delivered | 300 / 300 | 300 / 300 |
| Duplicate assignments | 0 | 0 |
| Capacity violations / negative counters | 0 / 0 | 0 / 0 |
| Expired offers / late assignments | 0 / 0 | 0 / 0 |
| Unpaid assignments | 0 | 0 |
| Outstanding orders / failed requests | 0 / 0 | 0 / 0 |
| Mean READY to first offer | 132.29 ms | 93.92 ms |
| p95 READY to first offer | 730.72 ms | 368.51 ms |
| Maximum sampled rider load | 2 | 2 |

Latency uses the database timestamps of the READY status event and first offer creation, including transaction and queue delays between them. Rider load was sampled every second. SQL checks apply on every write. The final audit compares counters with pending offers and active assignments. The runs had different background activity, so the change in latency cannot be attributed to one code change. This pace recycled capacity and did not require 300 simultaneous deliveries. The 50-order contention test exercises waiting separately. A fleet of 100 riders at capacity two can hold at most 200 slots. Maximum throughput remains unknown. Remote CI, Render, Neon and a manual Postman session remain unverified.

## Interview practice

1. **How do you prevent double assignment?** Lock the order before deciding. A unique partial index limits pending offers. The assignment primary key blocks a second assignment for the order.
2. **What happens if the rider accepts too late?** The database checks its wall clock after all lock waits. At or past the deadline the client gets 409 OFFER_EXPIRED. If cleanup is still due, that transaction releases the reservation and queues another search.
3. **How do location writes scale?** One conditional UPSERT replaces one point per rider. A separate capacity row avoids writes to counters on every ping. A GiST index narrows the radius search. One hundred riders pinging every five seconds average 20 writes per second. Index maintenance and hot rows still cost work.
4. **Why a durable queue?** The READY change and dispatch job commit atomically. A restarted process can recover outstanding work from PostgreSQL.
5. **How do you avoid deadlocks?** Use the same lock order, skip busy candidate rows, keep transactions short and retry only confirmed transient aborts.
6. **What if two workers pick the same rider?** One obtains the row lock. The other skips it or sees the updated capacity on a later check. The conditional update and SQL check enforce the limit.
7. **What if the app crashes after creating an offer?** If committed, the reservation and expiration job survive together. If uncommitted, PostgreSQL rolls back both.
8. **Why database constraints?** They apply to every writer including another process. A Go check alone can become stale before a write.
9. **Why avoid now() here?** It represents transaction start. A transaction can spend the remaining offer lifetime waiting on a lock.
10. **Why reserve before acceptance?** Otherwise multiple open offers could promise the last slot.
11. **Why keep READY after assignment?** The restaurant has prepared the order. Only the rider can confirm physical pickup.
12. **What makes expiry idempotent?** Only the first matching PENDING update returns a rider and triggers release. A duplicate sees no eligible row.
13. **What if cancellation wins?** A queued job sees CANCELLED. Existing reservations or active work are released in the cancellation transaction.
14. **What if acceptance wins just before cancellation?** Until pickup the restaurant or admin may close the new assignment. Both changes serialize on the order.
15. **Why use SKIP LOCKED?** It lets a second worker search other candidates instead of waiting for a single contested rider.
16. **How do you avoid offering repeatedly to one rider?** Exclude expired and rejected offers from this search round. After alternatives run out, delay the next round.
17. **What happens when all riders are busy?** The next search is durably scheduled with capped backoff. Jobs resume as slots free up.
18. **Why recheck distance?** A ping can move a rider between the spatial query and reservation. The locked location supplies a fresh decision.
19. **Why can the inbox be empty before cleanup?** Its query checks the deadline independently of the stored PENDING label.
20. **Why does the Go race detector need integration tests alongside it?** A logical database race can occur across separate processes without a Go memory race.
21. **How can the pool run out of connections?** Workers could hold every connection and each ask for another. Passing pgx.Tx down the call chain prevents this pattern.
22. **What happens while Render sleeps?** Processing pauses while database time continues. On wake, queued work and reconciliation catch up. A stale offer cannot be accepted.

## Before Phase 6

Study Go contexts and request cancellation, channels and bounded buffers, streaming HTTP responses, SSE event IDs and heartbeats, reconnect snapshots and PostgreSQL LISTEN/NOTIFY. Think about how to authorize a customer before streaming, handle a stale rider point and refresh an ETA using committed data. Tracking is still pending.
