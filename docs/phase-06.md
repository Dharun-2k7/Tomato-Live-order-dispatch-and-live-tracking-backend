# Phase 6 · Live tracking and dynamic ETA

## Start with the problem

An order may be READY for a while before a rider accepts. A customer should see that status immediately, then see actual rider movements, then a final delivery or cancellation. A phone can lose signal at any point. The answer to “what is happening now?” must come from committed order data.

Review [JWT and role checks](phase-02.md), [order transitions](phase-03.md), [PostGIS and heartbeats](phase-04.md) and [dispatch reservations](phase-05.md). For the lab, install Go 1.27.4 and Docker Desktop with Linux containers. Use PowerShell at the project root.

**Why SSE?** A rider already sends coordinates through POST. The customer needs one-way updates over a regular HTTP GET. Server-Sent Events keep that response open and separate messages with a blank line. HTTP bearer authentication and the existing Gin routing still work. One Go handler owns the socket and writes each message in order.

## Architecture

```mermaid
flowchart LR
    Ping[Rider POST] --> Location[Latest position]
    Status[Status POST] --> Order[Order row]
    Accept[Offer acceptance] --> Order
    Location --> Trigger[Transactional PostgreSQL triggers]
    Order --> Trigger
    Trigger -->|ID after commit| Listen[One pgx LISTEN session]
    Listen --> Manager[Go subscription manager]
    Clock[Shared one-second timer] --> Manager
    Manager -->|One buffered signal| A[Phone handler]
    Manager -->|One buffered signal| B[Tablet handler]
    A --> Read[Bounded snapshot reads]
    B --> Read
    Read --> DB[(PostgreSQL and PostGIS)]
    Read --> ETA[ETA calculation]
    A -->|Flushed SSE| Phone
    B -->|Flushed SSE| Tablet
```

The diagram shows two devices watching one order. A second order has its own order topic. A rider carrying two orders can wake both sets of authorized devices. Every handler reloads only its own order. An ID in a notification grants no access.

```mermaid
sequenceDiagram
    participant C as Customer
    participant H as Gin handler
    participant M as Manager
    participant P as PostgreSQL
    C->>H: GET track with bearer token
    H->>H: Verify JWT, expiry, role and order UUID
    H->>M: Register order before reading
    H->>P: Read snapshot and check owner
    H->>M: Register assigned rider and request catch-up if needed
    H-->>C: Flush snapshot
    P-->>M: Committed change via shared listener
    M-->>H: Wake once
    H->>P: Reload current state
    H-->>C: Flush changes and ETA
    H-->>C: Flush delivered or cancelled
    H->>M: Remove subscription
```

### How a committed update reaches the customer

1. **Publish inside the transaction.** Migration 005 adds a trigger function and two row triggers. Updates to status or rider_id send `order:<uuid>`. An inserted or updated rider location sends `rider:<uuid>`. No extra tracking table is written. A losing location UPSERT does not update a row. A rollback discards the notification.
2. **Listen once per process.** The gateway opens a direct pgx connection using the application's database configuration. It issues `LISTEN tomato_tracking`. The connection is dedicated to receiving notifications, leaving the five-connection application pool available for short queries, writes and River.
3. **Find interested devices.** A mutex protects a map from topic to subscriptions. A buffered Go channel can store one unread signal. A nonblocking `select` tries to send a signal and returns immediately if one is already waiting. A slow device therefore has at most one pending refresh. The manager performs no network or SQL operations under its mutex.
4. **Read current data.** The handler consumes the signal and uses a single statement to read the order, restaurant, location and distances. There are at most two concurrent tracking reads on the default pool. Each read has a five-second budget including waiting for capacity. A stream holds no database connection while waiting for events or writing to a socket.
5. **Flush.** Go and proxies can buffer small writes. The handler writes the complete UTF-8 frame and flushes it immediately. Each write gets a five-second deadline capped at JWT expiry. Clearing the deadline after a flush allows a quiet stream to live beyond five seconds. The server has no fixed response-wide WriteTimeout. Every 15 seconds the handler flushes a comment without a database query.
6. **Clean up.** A Go context communicates cancellation to the handler and its database reads. Disconnection, JWT expiry, gateway shutdown, write failure, query failure or a terminal order ends the handler. Deferred cleanup stops timers and removes subscriptions. The manager deletes empty topics and never closes a device's wake channel while other goroutines could send to it. The unreachable channel is garbage collected.

### Why events cannot leak between customers

The bearer token must be in Authorization. The router permits only customer and admin roles. The snapshot query checks the customer's UUID against orders.customer_id on every read. The existing trusted admin role is explicitly authorized for all orders. Public registration cannot issue that role. Restaurant and rider access to the ordinary order endpoint does not grant tracking access.

The order subscription begins before the initial SELECT so a concurrent order change leaves a wake signal. The first read that discovers a rider registers the rider topic and queues a follow-up read, covering pings between SELECT and registration. No response headers or data are sent until authorization succeeds. A failed initial read returns JSON. Once streaming begins, the handler cannot replace the response with a JSON error. It closes on a database read failure so the client can reconnect.

## Wire contract

```http
GET /api/orders/{id}/track HTTP/1.1
Authorization: Bearer <customer-token>
Accept: text/event-stream
```

A successful response has Content-Type text/event-stream, Cache-Control no-cache and X-Accel-Buffering no. Use an HTTP client capable of setting Authorization. Never put a token in a URL. Missing, invalid or expired credentials return 401. A different customer, restaurant or rider gets 403. An invalid UUID gets 400, an absent order 404, and the 512-stream per-process limit returns 503 TRACKING_BUSY. Every error uses the existing error.code, error.message and error.request_id format.

These are example frames. Each data line is one compact JSON object. The blank lines below are part of SSE framing.

```text
id: 1
event: snapshot
data: {"order_id":"614eaeb1-9256-4d30-8821-4d78c4c11b80","status":"READY","rider_id":null,"location":null,"eta_seconds":null,"location_updated_at":null,"location_stale":false,"server_time":"2026-12-25T10:00:00Z"}

id: 2
event: rider_assigned
data: {"order_id":"614eaeb1-9256-4d30-8821-4d78c4c11b80","status":"READY","rider_id":"42b103fe-95b7-4bf0-86d5-28a159882118","location":{"lat":12.9716,"lng":77.5946},"eta_seconds":381,"location_updated_at":"2026-12-25T10:00:02Z","location_stale":false,"server_time":"2026-12-25T10:00:03Z"}

: heartbeat

```

All named events carry the same full snapshot. Several can describe the same database change. IDs start at 1 on each new HTTP connection. They identify frames within that connection. They cannot be used for durable replay.

| Event | Meaning and example field values |
|---|---|
| snapshot | Initial state or listener recovery. Before assignment rider_id, location, location_updated_at and eta_seconds are null. |
| status_changed | Current status changed, for example READY → PICKED_UP. |
| rider_assigned | An accepted offer linked an actual rider. Status stays READY. |
| location_updated | A newer heartbeat or point arrived. A stationary heartbeat still refreshes location_updated_at. |
| eta_updated | Remaining seconds changed, including transitions to null or zero. |
| rider_offline | Silence reached 60 seconds. location_stale is true, eta_seconds is null and any point is last known. |
| rider_online | A previously stale rider pinged again. location_stale is false and a usable point restores ETA. |
| delivered | Final DELIVERED state with eta_seconds equal to 0 and no further rider position. |
| cancelled | Final CANCELLED state with no rider, position or ETA. |

A terminal reconnect receives a snapshot and the corresponding final event, then EOF. After a network interruption reconnect with a fresh GET and a valid token. Last-Event-ID does not request playback. Intermediate status changes or coordinates can coalesce. The current state and terminal result remain recoverable.

## ETA and offline detection

PostGIS ST_Distance on geography returns distances in metres. The customer destination is the order's stored delivery point. The response exposes the rider position only. Before pickup, add the route's two legs. After pickup, remove the restaurant leg and handling time.

```text
READY and assigned    metres = rider → restaurant + restaurant → customer
PICKED_UP             metres = rider → customer
travel seconds        = ceil(metres × road multiplier × 3.6 / speed in km/h)
READY ETA             = travel seconds + pickup allowance
PICKED_UP ETA         = travel seconds
```

The factor 3.6 converts km/h to metres per second in the division. With ETA_SPEED_KMH=20, ETA_ROAD_MULTIPLIER=1.3 and ETA_PICKUP_SECONDS=120, a 1,000-metre route takes 234 seconds of travel and 354 seconds with handling. Zero metres after pickup gives zero. Zero metres before pickup retains handling. Delivery always gives zero. Cancellation, missing inputs, no assigned rider and stale locations give null. This is a distance estimate. Road layout, traffic, preparation delays and multi-stop routing are unknown. No speed smoothing or paid routing API is used.

A single shared one-second tick checks in-memory deadlines. Each fresh snapshot computes the remaining lifetime using the database statement time and the rider's stored timestamp. Only a due subscription wakes for a confirming read. Silence can therefore generate rider_offline without another write. Delivery ownership is unchanged. Timer granularity, network and query latency may delay observation slightly beyond 60 seconds.

## Failure and deployment notes

- Notifications are hints. A connection interruption can lose them. The listener retries after 1, 2, 4, 8, 16 and then 30 seconds. On each successful LISTEN it requests authoritative snapshots for current subscribers. An idle listener probes its connection after 45 seconds with a five-second timeout.
- Keep the direct Neon URL. The normal budget is five pooled connections plus River's listener and the tracking listener. Overlapping deploys can temporarily double that total. The 512-stream cap bounds memory. Hosted capacity has not been measured.
- Render Free can sleep, restart or cold-start. A stream may disconnect and proxies can still buffer data. Clients should reconnect with backoff and stop on a terminal result. Do not send artificial requests to prevent sleep. The existing single Docker deployment has no new provider or paid API. Continuous processing and availability through January 31, 2027 cannot be guaranteed.
- Use the existing [deployment instructions](../README.md). Verify quotas and active plans in both dashboards before deploying. The local TCP benchmark does not measure the public proxy, TLS or Neon round trips.

## Files and functions

| File | Main responsibility |
|---|---|
| migrations/005_tracking.sql | notify_tracking_change and two transactional triggers on orders and rider_locations. |
| internal/tracking/eta.go | ETA.Seconds converts the appropriate route length to whole seconds. |
| internal/tracking/snapshot.go | Gateway.Read authorizes and assembles the current state. Changes and Terminal turn differences into named events. |
| internal/tracking/manager.go | Subscribe and Close maintain the device maps. Watch associates a rider and calculates a deadline. notify, expire and refreshAll issue bounded signals. |
| internal/tracking/listener.go | Run owns shared timing and shutdown. listen reconnects and receive waits on the dedicated direct connection. |
| internal/httpapi/tracking.go | track manages the response lifetime. send creates frames. write sets deadlines and flushes. |
| internal/httpapi/auth.go and middleware.go | Mount adds the protected route and returns both services. Authentication stores verified expiry on the request. |
| cmd/api/main.go | Starts tracking after migrations and River initialization. Signal cancellation ends streams before the pool closes. |
| internal/config/config.go and config_test.go | Load and test ETA defaults, overrides and invalid values. |
| internal/tracking/tracking_test.go | ETA edge cases, bounded buffers, concurrent subscription and cleanup. |
| internal/httpapi/tracking_integration_test.go | Real TCP server, SSE parser, authorization, token timeout and full lifecycle. |
| internal/httpapi/tracking_recovery_test.go | Offline, reconnect, isolation, heartbeat, rollback and a deliberately blocked writer. |
| internal/httpapi/tracking_load_test.go | Opt-in measurement of 100 simultaneous real streams, publication, receipt and resource use. |
| internal/httpapi/integration_test.go and dispatch_load_test.go | Apply migration 005 in disposable schemas and exercise the original dispatch workload with the gateway running. |
| internal/httpapi/openapi.yaml | Version 0.6.0 documents the event stream and inline x-sse-data payload schema. |
| .env.example, docker-compose.yml, render.yaml, .github/workflows/ci.yml | Supply ETA configuration and verify the application migration count in CI. |

## PowerShell walkthrough

Follow the [README setup](../README.md#run-on-windows), enable EVAL_ENABLED=true in the local .env, then run `docker compose up -d --build`. Wait for /ready. Choose a test area with no other active riders. Run this block together so the rider accepts within 30 seconds. The test uses the local secret to sign the payment and sends only its signature and body. The PowerShell job runs curl while the main shell sends rider updates.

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

# Start curl in this shell's background so rider commands can run here too.
$stream = Start-Job -ArgumentList "$url/track",$a.customers[0].token -ScriptBlock {
    param($trackUrl,$token)
    curl.exe -fsS -N --max-time 90 -H "Authorization: Bearer $token" $trackUrl
}
try {
    foreach ($attempt in 1..40) {
        if ((Receive-Job $stream -Keep) -contains 'event: snapshot') { break }
        Start-Sleep -Milliseconds 250
    }
    if (!((Receive-Job $stream -Keep) -contains 'event: snapshot')) { throw 'Missing snapshot' }
    Receive-Job $stream
    Send-TomatoJson "$api/riders/$($r.id)/location" $rider '{"lat":12.9730,"lng":77.5951}'
    Start-Sleep -Seconds 1
    Receive-Job $stream
    Send-TomatoJson "$url/status" $rider '{"status":"PICKED_UP"}'
    Start-Sleep -Seconds 1
    Receive-Job $stream
    Send-TomatoJson "$api/riders/$($r.id)/location" $rider '{"lat":12.9790,"lng":77.5990}'
    Start-Sleep -Seconds 1
    Receive-Job $stream
    Send-TomatoJson "$url/status" $rider '{"status":"DELIVERED"}'
    Wait-Job $stream -Timeout 10 | Out-Null
    Receive-Job $stream
} finally {
    Stop-Job $stream
    Remove-Job $stream
}
```

For a foreground stream on an existing order, use the following instead of the background job. Obtain a customer JWT through login or the evaluation fixture and keep it private.

```powershell
$orderId = Read-Host 'Order UUID'
$token = Read-Host 'Customer JWT'
curl.exe -N -H "Authorization: Bearer $token" "http://localhost:8080/api/orders/$orderId/track"
```

The local demo produced ten events. Its ETA was 381 seconds at assignment, 392 after the first move, 220 at pickup, 37 near the customer and 0 at delivery. Seeded restaurant coordinates vary. Expect different numbers. To practice offline recovery leave an assigned order untouched for over a minute, then send a new rider ping. To test cancellation use a separate READY order and the restaurant token before pickup.

## Postman walkthrough

1. Import http://localhost:8080/docs/openapi.yaml and set the base URL to http://localhost:8080. Use raw JSON bodies, with Bearer Token authentication for each role. Store tokens in private local variables.
2. POST /api/eval/actors with the seed JSON above. Save the rider, customer and restaurant IDs and tokens.
3. As the customer POST /api/orders with a unique Idempotency-Key and `{"restaurant_id":"<restaurant UUID>","total":45000,"delivery_location":{"lat":12.98,"lng":77.6}}`. Save the returned order ID.
4. Load PAYMENT_WEBHOOK_SECRET as in the script. Run `$event = go run ./cmd/mockpayment -order <order UUID> -amount 45000 | ConvertFrom-Json` with the actual ID. POST /api/payments/webhook with No Auth, X-Signature set to the printed value of `$event.signature` and the exact raw contents of `$event.body`. Do not reformat the signed JSON.
5. As the restaurant POST /api/orders/{id}/status with `{"status":"ACCEPTED"}`. As the rider send POST /api/riders/{id}/location with `{"lat":12.9716,"lng":77.5946}`. Repeat pings every five seconds. Mark the order READY as the restaurant.
6. GET /api/riders/{id}/offers as the rider. Find this order, then POST /api/riders/{id}/offers/{offerId}/accept with no body before the deadline.
7. Open a separate GET /api/orders/{id}/track tab using the customer bearer token. Set Accept to text/event-stream. Send and leave the response open. Expect a snapshot. Use the curl command if your client buffers the response.
8. In another tab send the changed rider point shown in the script. Look for location_updated and eta_updated when the estimate changes. POST PICKED_UP with the assigned rider's token, move toward the destination, then POST DELIVERED. Verify the final delivered frame and stream closure.

## Repeat the tests

Use only the local Compose database. Integration tests create isolated schemas, use PostGIS from public and remove their own schemas. One test disconnects its dedicated database listener. The load tests are opt-in. Run each separately after builds finish.

```powershell
$env:GIN_MODE = 'release'
$env:TEST_DATABASE_URL = 'postgres://tomato:tomato_dev@127.0.0.1:5432/tomato?sslmode=disable'
go fmt ./...
go vet ./...
go test -count=1 ./...
go build ./...
go test -count=1 -v ./internal/tracking ./internal/httpapi -run 'TestTracking|TestETA|TestBoundedSubscriptions|TestConcurrentSubscriptions'

$env:TRACKING_LOAD = '1'
go test -count=1 -v ./internal/httpapi -run '^TestTrackingLoad$'
Remove-Item Env:TRACKING_LOAD

$env:DISPATCH_LOAD = '1'
go test -count=1 -v ./internal/httpapi -run '^TestDispatchLoad$'
Remove-Item Env:DISPATCH_LOAD
```

Use Linux Docker for the race detector from this Windows workspace.

```powershell
$network = docker inspect (docker compose ps -q db) --format '{{range $name, $v := .NetworkSettings.Networks}}{{$name}}{{end}}'
docker run --rm --network $network --mount "type=bind,src=$PWD/go.mod,dst=/src/go.mod,readonly" --mount "type=bind,src=$PWD/go.sum,dst=/src/go.sum,readonly" --mount "type=bind,src=$PWD/internal,dst=/src/internal,readonly" --mount "type=bind,src=$PWD/cmd,dst=/src/cmd,readonly" --mount "type=bind,src=$PWD/migrations,dst=/src/migrations,readonly" -w /src -e GIN_MODE=release -e TEST_DATABASE_URL=postgres://tomato:tomato_dev@db:5432/tomato?sslmode=disable golang:1.27.4-bookworm go test -race -count=1 ./...
```

### Verification on December 25, 2026

The first database test hit a connection refusal because Docker Desktop was stopped. After starting Desktop and Compose PostgreSQL, the database tests ran successfully. Go formatting, vet, uncached tests, build, Linux race tests, Docker build, the local curl walkthrough and Redocly minimal lint passed. The served API included /track in version 0.6.0. Compose had five application migrations. An initial lint warning about an unused schema was resolved by documenting the payload inline.

| Coverage | Observed result |
|---|---|
| Access | Missing and expired credentials, query-only token, wrong customer, restaurant and rider rejected. Admin and owning customer streamed successfully. A short-lived token closed the stream. |
| Lifecycle | Real TCP snapshots before assignment, assignment, moving rider, ETA, pickup, delivery, cancellation, terminal EOF and reconnect passed. |
| Recovery | A 56-second-old seeded heartbeat passed 60 seconds without further writes. The rider returned online after a ping. Terminating the test listener and updating during the gap produced a fresh snapshot after re-LISTEN. |
| Isolation | Two devices received the same order. A different customer received only their assigned rider's point. A deliberately paused writer did not block the other device. |
| Reliability | A committed marker verified rolled-back order and location changes published no hints. Heartbeat comment, disconnect cleanup, concurrent subscriptions and bounded buffering passed. |
| Phase 1–5 | Existing integration and concurrency tests passed with the new triggers. The optional Phase 4 location-only benchmark was not rerun. |

### Dispatch regression

The original 100-rider, capacity-two, 300-order workload ran with the tracking listener enabled and no SSE subscribers. In 120.01 seconds all 300 orders were assigned and delivered. There were 16,500 in-process Gin requests, 2,400 pings, 300 offers and a peak rider load of two. No failed requests, duplicate assignments, capacity violations, negative counters, expired offers, late or unpaid assignments or outstanding orders were observed. Mean READY-to-offer time was 82.35 ms. P95 was 404.44 ms compared with 368.51 ms in the previous Phase 5 run. Both are below two seconds. These local runs do not isolate the cost of any single change.

### Tracking benchmark

The setup assigns one order to each of 100 riders using capacity one and 100 customer accounts. The measured minute starts after all 100 TCP streams receive their snapshots. Twelve bursts of 100 location POSTs are spaced five seconds apart. River runs alongside the listener. The client matches a distinct coordinate to each location frame and records receipt at the terminating blank line. The final harness counts server writes of location_updated independently. Heartbeats and extra ETA events are outside the location count.

Latency starts immediately before sending the HTTP location request. It includes request transit, queuing, commit, notification, snapshot retrieval and the SSE response. This is a conservative upper bound on the commit-to-receipt interval for each sample. The exact commit instant is not measured. Pool use is sampled every ten milliseconds. The goroutine count covers the entire test process, including clients and the server.

| Metric | Initial implementation | Final code during other checks | Final code in isolation |
|---|---:|---:|---:|
| Window | 60.00 s | 60.00 s | 60.00 s |
| Connected / unexpected disconnects | 100 / 0 | 100 / 0 | 100 / 0 |
| Committed location writes | 1,200 | 1,200 | 1,200 |
| Published location frames | No separate counter | 1,200 | 1,200 |
| Received location frames | 1,200 | 1,200 | 1,200 |
| Mean ping start to SSE receipt | 192.33 ms | 428.54 ms | 229.34 ms |
| P95 ping start to SSE receipt | 244.74 ms | 1,082.06 ms | 276.38 ms |
| Location API mean | 97.20 ms | 175.68 ms | 104.92 ms |
| Location API p95 | 178.60 ms | 572.35 ms | 177.66 ms |
| Peak pooled sessions in use | 5 of 5 | 5 of 5 | 5 of 5 |
| Remaining subscriptions | 0 | 0 | 0 |
| Process goroutines before → after | 37 → 44 | 37 → 37 | 37 → 38 |

After the initial run, tracking reads were capped at two and the harness added an independent frame counter plus a one-second transport cleanup interval before counting goroutines. The shared pool can still briefly reach five during bursts of writes and River activity. The concurrent run overlapped Docker and Go checks and **failed** the one-second p95 target. Repeating the same code in isolation passed. Treat the variation as a reason to measure on the actual host. Zero remaining subscriptions is directly observed. One more process goroutine at the end of the isolated run does not establish whether there is a leak.

This was a local Docker and loopback test. Remote CI, the Render proxy, Neon latency and manual Postman interaction remain unverified. No new deployment or paid service was used.

## Interview questions and answers

1. **Why SSE?** Riders use normal POSTs. Customers need a one-way stream that can use HTTP authentication and flush small updates.
2. **How can 100 streams use a five-connection database pool?** HTTP sockets stay open independently. One listener receives notifications and short queries borrow pooled connections only when needed.
3. **What does a flush do?** It asks the HTTP writer to send buffered bytes immediately. An intermediary can still introduce delay.
4. **What ends an SSE frame?** A blank line. A data line contains compact JSON and a comment line starts with a colon.
5. **Why check authorization before sending the first byte?** Once the response starts, the server cannot replace its status with a normal JSON 403 response.
6. **Why check the order's customer ID?** A valid customer JWT gives an identity. The order row determines whether that customer owns the requested order.
7. **Why keep PostgreSQL authoritative?** A notification can be missed. Reading committed state after reconnect makes the stream useful again.
8. **What happens on rollback?** The transaction's NOTIFY is discarded. The client never receives a hint for that abandoned change.
9. **How do you close the initial subscription race?** Register the order first, read the snapshot, then register the assigned rider and queue one follow-up read.
10. **How does a slow device affect another?** Each device has its own writer and one-slot signal channel. Nonblocking sends coalesce pending work.
11. **Why use a mutex?** Subscription maps can be modified by many request handlers as the listener visits them. The mutex protects that shared memory.
12. **Why avoid closing wake channels?** Removing the subscription removes its senders. Context cancellation ends the receiver and garbage collection reclaims the channel. This avoids send-on-closed-channel panics.
13. **How is a silent rider detected?** A shared ticker checks calculated deadlines. At the deadline, a fresh read confirms whether the last heartbeat is at least 60 seconds old.
14. **Why keep the assignment during silence?** Loss of GPS or connectivity does not show that a rider gave up a delivery. Dispatch ownership remains unchanged.
15. **Why can ETA increase?** A rider can move away from the next stop. Before pickup the remaining route includes the restaurant and handling allowance.
16. **What does a null ETA mean?** The order has no reliable travel estimate. A completed delivery instead has zero seconds remaining.
17. **What happens at token expiry?** The stream context expires. The handler unregisters and the client must reconnect with valid credentials.
18. **Can clients replay every missed event?** No. IDs are connection-local. Clients receive the latest committed snapshot on reconnect.
19. **How do you protect the database during a reconnect burst?** A bounded channel limits simultaneous tracking reads. A read deadline bounds the time spent waiting and querying.
20. **Why test with real TCP?** A buffered recorder cannot establish whether a client received a frame while the connection was still open.

## Before Phase 7

Study typed JSON tool inputs and outputs, server-side authorization for every lookup, deterministic responses when data is missing, rate-limit handling, and the difference between an observed fact and a possible delay reason. Practice explaining why a stale rider position cannot prove the cause of a delay. No AI provider or support endpoint is enabled in Phase 6.
