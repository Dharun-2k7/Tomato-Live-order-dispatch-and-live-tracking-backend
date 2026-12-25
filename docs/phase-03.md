# Phase 3 · Orders, retries and signed payments

Start with the [README](../README.md) and [Phase 2 authentication](phase-02.md). This lesson answers three walkthrough questions. What if the customer times out? What if the payment provider retries? What if two actors change an order at the same time?

## A 20-minute walkthrough

| Minutes | Show | Explain |
|---|---|---|
| 0–3 | /docs and one order | JWT identity, pricing assumption and separate statuses |
| 3–7 | Repeat creation, then change the total | The key, canonical hash and original response |
| 7–11 | Try acceptance before payment, sign an event and replay it | Authentication of raw bytes and database uniqueness |
| 11–15 | Accept and mark ready | State machine, row lock, history and future River insertion |
| 15–18 | TestConcurrentCreate and TestPaymentCancellationRace | Which outcomes are legal, how tests count rows |
| 18–20 | Contrast creation retry with GET | Surviving restarts, current limits and next steps |

## One request, two lifecycles

The first order costs ₹450 in our example. The client sends 45000 paise. The server stores that exact amount using Go int64 and PostgreSQL bigint. This competition mock trusts the customer's price because there is no product catalogue. In a real checkout the server would calculate prices from trusted items, fees and discounts.

```mermaid
sequenceDiagram
    participant C as Customer
    participant A as Gin API
    participant DB as PostgreSQL
    participant P as Mock provider
    participant R as Restaurant
    C->>A: POST /api/orders with key K
    A->>DB: Commit key, order and initial event together
    A-->>C: 201 PLACED and PENDING
    R->>A: Request ACCEPTED
    A-->>R: 409 PAYMENT_REQUIRED
    P->>A: POST signed payment.succeeded
    A->>DB: Lock order, record success and set PAID
    A-->>P: 200 PLACED and PAID
    R->>A: Request ACCEPTED then READY
    A->>DB: Lock, authorize and record each transition
    C->>A: Retry creation with key K
    A-->>C: Original 201 PLACED and PENDING
    C->>A: GET /api/orders/{id}
    A-->>C: Current 200 READY and PAID
```

The original receipt answers what happened to the first POST. GET answers what is true now. Both are useful when a response disappears during a network timeout.

## Files and functions in execution order

### Configuration and HTTP

* [internal/config/config.go](../internal/config/config.go) requires PAYMENT_WEBHOOK_SECRET and reads PAYMENT_WEBHOOK_TOLERANCE_SECONDS. Its default is 300 and only positive signed 32-bit integer seconds are accepted. [config_test.go](../internal/config/config_test.go) checks defaults, overrides and invalid settings.
* [.env.example](../.env.example) contains empty placeholders. Your ignored .env supplies Compose values. [docker-compose.yml](../docker-compose.yml) passes both settings. [render.yaml](../render.yaml) keeps the secret as a dashboard input and declares the tolerance. Use the exact shared test secret from the brief only for evaluation. A shared competition secret provides no assurance against someone who knows it. Use distinct private keys for other environments.
* [internal/httpapi/auth.go](../internal/httpapi/auth.go) registers three JWT routes under /api/orders and a separate signed webhook. Mount reuses the same pgx pool. authenticate extracts a verified subject and role. requireRole limits creation to customers. An order UUID identifies a resource, so ownership must be checked against columns in the stored row.
* [internal/httpapi/orders.go](../internal/httpapi/orders.go) passes the subject and role from Gin into the order package. checkOrderID rejects malformed paths. validKey allows one 1–128 character visible ASCII key excluding commas and spaces. The shared JSON validator rejects unknown fields, extra JSON and bodies over 64 KiB. The creation schema has no customer_id, status, payment_status or rider_id. orderError maps known Go errors to HTTP status codes, and fail adds the existing request ID. Internal database details stay private.
* [internal/httpapi/openapi.yaml](../internal/httpapi/openapi.yaml) documents the four routes, JSON schemas, required headers, examples and errors. The existing Swagger UI embeds this file at compile time. Rebuild after editing it.

### Schema and SQL

[003_orders.sql](../migrations/003_orders.sql) runs after the identity migration. Its order_status enum limits the set of status names. The Go state machine controls which moves between names are legal. PostgreSQL timestamptz represents instants and converts them for display in the session time zone. The lab shows how to inspect UTC values.

| Table | Key and integrity rules | Purpose |
|---|---|---|
| orders | UUID, customer role foreign key, restaurant and optional rider foreign keys, positive total, PostGIS destination, status checks | Current state. An order beyond PLACED and outside cancellation must be paid. Pickup and delivery require an assigned rider. |
| order_events | UUID, order and actor references, previous status, new status and timestamp | Initial NULL → PLACED and every committed status change. A trigger rejects UPDATE, DELETE and TRUNCATE. |
| idempotency_keys | Composite primary key (customer_id, endpoint, request_key), hash, unique order ID, JSON response | Durable receipt. A deferred order foreign key must be satisfied at commit. |
| payment_events | UUID, globally unique provider event ID, unique order ID, success type, positive amount | Only successful payment applications. Invalid requests and rolled-back attempts consume no event IDs. |

Indexes support customer chronology, restaurant and rider work by status, and event history by order and time. Unique constraints create indexes too. A new order has no rider or ETA. A database fixture links a real test rider to exercise pickup and delivery in a disposable schema. The running server never inserts a pretend assignment.

### Creation and idempotency

Read [internal/orders/create.go](../internal/orders/create.go) beside the migration.

1. CreateInput.Valid validates restaurant UUID syntax, positive integer total and coordinates. It normalizes UUID case and negative zero. auth.Point from Phase 2 distinguishes missing coordinates from valid zero. ST_Point receives longitude then latitude. SRID 4326 identifies Earth coordinates.
2. Marshal the validated struct in its defined field order and compute SHA-256. This is a canonical representation for this specific typed schema. Reordering JSON properties, changing whitespace or writing longitude 77.0 instead of 77 has the same meaning. Changing the amount or destination changes the digest. Monetary values must use integer JSON syntax.
3. Generate an order UUID and marshal the original response before entering the transaction. The idempotency INSERT uses ON CONFLICT (customer_id,endpoint,request_key) DO NOTHING. This single operation claims the key. The foreign key is deferred because the order is inserted just afterward.
4. A winning request inserts the order with INSERT … SELECT FROM restaurants WHERE id=$3. No matching restaurant produces zero inserted rows. Returning ErrRestaurant rolls back the key. The first history entry is inserted before commit.
5. A competing request for the same key waits on the unique constraint. If the first transaction aborts, the next can claim the key. If it commits, the losing INSERT affects zero rows. A **separate SELECT** under PostgreSQL's default [Read Committed isolation](https://www.postgresql.org/docs/17/transaction-iso.html) reads the committed receipt. Compare request_hash and return the original JSON with HTTP 201 or a conflict with HTTP 409. Each HTTP attempt has its own request ID.
6. PostgreSQL json retains the response text used by c.Data. A retry reads that saved response even after updates or an API restart. There is no cleanup policy yet. Retaining receipts forever consumes storage, so a future retention policy must specify how long retries are guaranteed.

**Why a SELECT alone fails:** two callers could both read “no order yet” before either inserts. The uniqueness check lets PostgreSQL choose a single writer even across different API processes. No Go mutex or in-memory cache participates.

### ACID and row locking

[internal/orders/store.go](../internal/orders/store.go) holds the shared pool. scanOrder decodes a row, Get checks visibility, lockOrder adds SELECT … FOR UPDATE, and recordEvent inserts history. Transition locks the row before checking permissions and status. If another writer holds that row, PostgreSQL waits and returns the updated version after the other writer commits. The lock is released on commit or rollback. See [PostgreSQL row locks](https://www.postgresql.org/docs/17/explicit-locking.html).

| Property | What it means here |
|---|---|
| Atomicity | The order, initial event and idempotency receipt all commit together, or none do. |
| Consistency | Foreign keys, constraints and state rules keep the stored result valid. |
| Isolation | A competing writer waits before deciding about the same order. Other orders can progress independently. |
| Durability | A committed receipt survives an API restart. Durable database storage is still required. |

In Go, pgx.BeginFunc calls a function with a transaction. Returning nil asks pgx to commit. An error asks it to roll back. Use tx for every statement in the transaction. A fresh pool query would use another connection and could miss uncommitted changes.

**Future dispatch:** Store.OnTransition is an optional Go function receiving the current transaction and the before/after snapshots. It runs after writing status and history but before committing. Phase 5 can call River's transactional enqueue on READY, revoke offers on cancellation and release capacity on cancellation or delivery. The callback is nil today. TestTransitionHookRollback simulates an enqueue error and proves the previous state and history survive. Never select a rider or perform external network work inside this HTTP transaction.

### State and authorization

[internal/orders/state.go](../internal/orders/state.go) is independent of Gin and SQL. VisibleTo checks the owning customer, responsible restaurant, assigned rider or admin. CheckTransition checks visibility, terminal states, cancellation deadlines, the next legal step, role and payment. A user who may read an order does not necessarily have permission to change it.

| Current state | Next normal state | Authorized actor | Cancellation allowed |
|---|---|---|---|
| PLACED | ACCEPTED after PAID | Responsible restaurant | Customer, restaurant, admin |
| ACCEPTED | READY | Responsible restaurant | Customer, restaurant, admin |
| READY | PICKED_UP | Assigned rider | Restaurant, admin |
| PICKED_UP | DELIVERED | Assigned rider | Nobody |
| DELIVERED or CANCELLED | None | Nobody | Nobody |

Repeated status changes are conflicts. A known status requested at the wrong time gets 409. An unknown status name gets 422. An unrelated identity gets 403. For example, an admin may cancel a READY order but cannot accept it on behalf of the restaurant.

### Payments and replay protection

[internal/httpapi/webhook.go](../internal/httpapi/webhook.go) reads a bounded request body once. signedWebhook requires one X-Signature value. validSignature parses the timestamp and 64 hex characters, rejects stale or excessively future times, and calculates HMAC-SHA256 with the configured secret. The signed message is the decimal timestamp, one ASCII period, then the original bytes. The timestamp is itself authenticated. [Go's hmac.Equal](https://pkg.go.dev/crypto/hmac#Equal) compares the fixed-length tags without leaking matching-prefix timing.

The body stream is consumed by reading. bytes.NewReader and io.NopCloser provide those same bytes to the shared validator. JSON decoding and re-encoding first could change whitespace, field ordering or escapes. A signature must cover exactly what the sender signed. By contrast, the ordinary creation request intentionally hashes normalized values. Its hash checks equality, while HMAC authenticates a sender who knows the shared key.

[internal/orders/payment.go](../internal/orders/payment.go) validates the success type, non-empty provider ID of at most 255 bytes, order UUID and positive amount. ApplyPayment locks the order, checks status and exact amount, inserts the event with ON CONFLICT DO NOTHING, and marks payment PAID. The timestamp window limits old submissions. It cannot detect a replay within five minutes. The unique event ID guards against reuse even on a second order. Unique order_id and the locked payment status also prevent a different event ID from paying one order twice.

| First committed operation | Later operation | Final result |
|---|---|---|
| Payment | Restaurant accepts | ACCEPTED and PAID |
| Payment | Authorized cancellation | CANCELLED and REFUND_REQUIRED, one successful event |
| Unpaid cancellation | Late payment | 409 ORDER_CANCELLED, CANCELLED and PENDING, no payment recorded |
| Payment | Duplicate success | 409 PAYMENT_REPLAY, existing payment unchanged |

PENDING on a cancelled order means no success was applied. Cancellation is terminal. REFUND_REQUIRED records a need for reconciliation. This mock never transfers money. Real late charges need reconciliation with the provider.

[cmd/mockpayment/main.go](../cmd/mockpayment/main.go) is a local Go utility. It creates a unique event ID and Unix timestamp by default, signs the compact body, and prints a JSON object containing body and signature. It makes no network requests and never prints the signing key. Both the signer and server use Go's standard library. No new Go module or external payment service is required.

### Go syntax to point out

* `(s Store) Create` is a method accepting a small Store value. It shares the pointer to the connection pool.
* `*string` is a nullable pointer. A nil RiderID becomes JSON null. A nil previous status becomes SQL NULL. Fields tagged `json:"-"` remain available for ownership checks but never appear in JSON.
* `digest[:]` exposes a byte slice over SHA-256's fixed-length array. pgx sends that slice to a bytea column.
* `if err != nil { return err }` passes failures back to BeginFunc. errors.Is identifies specific failures for mapping to HTTP responses.
* `$1` through `$6` in SQL are bound data parameters. The SQL statement structure stays fixed.
* `go func()` starts a goroutine in the tests. Closing a shared channel lets all waiting callers start. The five-connection pool limits simultaneous database work while 100 HTTP handlers may be waiting.

## PowerShell lab

Start Docker Desktop and follow [README setup](../README.md) at the repository root. Enable EVAL_ENABLED=true in your local ignored .env for this lab. Run `docker compose up --build -d` after configuration changes. Use a dedicated local database. The exercise writes demo accounts and a cancelled order and restarts the local API. Automated tests instead use disposable schemas. Use the same PowerShell session for every block. If PowerShell only shows a status column, use `$order | Format-List *` or pipe the response you want to inspect to `Format-List *`.

### 1. Check Phase 1 and Phase 2 and get tokens

```powershell
$base = 'http://127.0.0.1:8080'
Invoke-RestMethod "$base/health"
Invoke-RestMethod "$base/ready"
(Invoke-WebRequest -UseBasicParsing "$base/docs").StatusCode
(Invoke-WebRequest -UseBasicParsing "$base/docs/openapi.yaml").StatusCode

function Send-TomatoPost($path, $headers, $json) {
    Invoke-RestMethod -Method Post -Uri "$base$path" -Headers $headers -ContentType 'application/json' -Body ([Text.Encoding]::UTF8.GetBytes($json))
}

$tag = [guid]::NewGuid().ToString()
$login = @{email="lesson-$tag@example.org";password=[guid]::NewGuid().ToString()}
$account = Send-TomatoPost '/api/auth/register' @{} (($login + @{role='customer'}) | ConvertTo-Json)
$session = Send-TomatoPost '/api/auth/login' @{} ($login | ConvertTo-Json)
$me = Invoke-RestMethod "$base/api/auth/me" -Headers @{Authorization="Bearer $($session.token)"}
$me.id -eq $account.id

$seed = '{"riders":1,"restaurants":1,"customers":2,"near":{"lat":12.9716,"lng":77.5946},"rider_capacity":2}'
$actors = Send-TomatoPost '/api/eval/actors' @{} $seed
$customer = @{Authorization="Bearer $($actors.customers[0].token)"}
$restaurant = @{Authorization="Bearer $($actors.restaurants[0].token)"}
$other = @{Authorization="Bearer $($actors.customers[1].token)"}
```

Expect ok, ready, two 200 codes and True. Registration uses random local credentials. The actor endpoint creates separate test accounts. Using the returned UUIDs avoids guessing restaurant IDs. The example tokens expire in an hour. The helper sends UTF-8 bytes and an application/json content type.

### 2. Create, repeat and test authorization

```powershell
$headers = $customer + @{'Idempotency-Key'=[guid]::NewGuid().ToString()}
$data = @{
    restaurant_id=$actors.restaurants[0].id
    total=45000
    delivery_location=@{lat=12.9716;lng=77.5946}
}
$json = $data | ConvertTo-Json -Depth 4
$order = Send-TomatoPost '/api/orders' $headers $json
$order
$path = "/api/orders/$($order.id)"
$retry = Send-TomatoPost '/api/orders' $headers $json
$retry.id -eq $order.id
Invoke-RestMethod "$base$path" -Headers $customer
try { Send-TomatoPost '/api/orders' $customer $json } catch { [int]$_.Exception.Response.StatusCode }
try { Send-TomatoPost '/api/orders' $headers ($json.Replace('45000','45001')) } catch { [int]$_.Exception.Response.StatusCode }
try { Invoke-RestMethod "$base$path" -Headers $other } catch { [int]$_.Exception.Response.StatusCode }
try { Send-TomatoPost "$path/status" $restaurant '{"status":"ACCEPTED"}' } catch { [int]$_.Exception.Response.StatusCode }
```

Expect PLACED, PENDING, null rider and ETA, and True for the matching IDs. The error cases print 400 for no key, 409 for changed input, 403 for another customer and 409 for unpaid acceptance. In between exercises, create a new key only when you want another order.

### 3. Generate, tamper with, deliver and replay a mock payment

The following reads a simple unquoted local Compose setting. For a different environment, load the matching secret privately into your terminal. Never put the signing key in a request or screenshot. A signed body and header can themselves be used during the valid window.

```powershell
$env:PAYMENT_WEBHOOK_SECRET = ((Get-Content .env | Where-Object { $_ -like 'PAYMENT_WEBHOOK_SECRET=*' }) -split '=',2)[1]
$mock = go run ./cmd/mockpayment -order $order.id -amount $order.total | ConvertFrom-Json
$signature = @{'X-Signature'=$mock.signature}
try { Send-TomatoPost '/api/payments/webhook' $signature ($mock.body + ' ') } catch { [int]$_.Exception.Response.StatusCode }
Send-TomatoPost '/api/payments/webhook' $signature $mock.body
try { Send-TomatoPost '/api/payments/webhook' $signature $mock.body } catch { [int]$_.Exception.Response.StatusCode }
```

Adding one trailing space yields 401. The untouched body succeeds with PLACED and PAID. Replay returns 409. A signed request requiring more than five minutes to prepare should be regenerated. Add `-event evt_demo_123` for an explicit ID or `-timestamp 1` to test a stale signature. A fresh signature cannot make an already processed event new.

### 4. Change state and restart

```powershell
Send-TomatoPost "$path/status" $restaurant '{"status":"ACCEPTED"}'
Send-TomatoPost "$path/status" $restaurant '{"status":"READY"}'
docker compose restart api
Start-Sleep -Seconds 3
Invoke-RestMethod "$base/ready"
(Send-TomatoPost '/api/orders' $headers $json).status
(Invoke-RestMethod "$base$path" -Headers $customer).status
try { Send-TomatoPost "$path/status" $customer '{"status":"CANCELLED"}' } catch { [int]$_.Exception.Response.StatusCode }
Send-TomatoPost "$path/status" $restaurant '{"status":"CANCELLED"}'
try { Send-TomatoPost "$path/status" $restaurant '{"status":"ACCEPTED"}' } catch { [int]$_.Exception.Response.StatusCode }
```

Look for ACCEPTED and READY. If Docker starts slowly, wait for /ready to return 200 before continuing. The POST retry prints PLACED and GET prints READY. A customer cancellation at READY returns 409. The restaurant cancellation yields CANCELLED and REFUND_REQUIRED. A terminal transition returns 409.

There is no public way to assign a rider yet. You can test that an unassigned rider is blocked using the rider token. Do not modify application data to bypass the check. The isolated integration fixture covers the legitimate assigned-rider path.

### 5. Inspect the history

Use only the server-issued order UUID from the preceding lab.

```powershell
$id = $order.id
docker compose exec -T db psql -U tomato -c "SELECT previous_status, new_status, actor_id, created_at AT TIME ZONE 'UTC' AS utc FROM order_events WHERE order_id='$id' ORDER BY created_at"
docker compose exec -T db psql -U tomato -c "SELECT event_type, amount FROM payment_events WHERE order_id='$id'"
```

There should be four transitions ending in CANCELLED, and one payment row for 45000. No retry or failed transition appends another event.

## Postman lab

1. Make a local collection with base set to http://127.0.0.1:8080. Send GET {{base}}/health and GET {{base}}/ready. Check both return 200. GET {{base}}/docs serves Swagger UI. Import {{base}}/docs/openapi.yaml into Postman for the operations. Keep tokens private.
2. To reproduce ordinary registration, POST {{base}}/api/auth/register with No Auth, Body → raw → JSON and `{"email":"phase3@example.org","password":"only-for-local-tests","role":"customer"}`. Use a new test email on each run. POST {{base}}/api/auth/login with just email and password. GET {{base}}/api/auth/me with Authorization → Bearer Token and the login token. Expect the same ID.
3. POST {{base}}/api/eval/actors with No Auth and the seed JSON from step 1 of the PowerShell lab. Set local variables customerToken, restaurantToken, otherCustomerToken and restaurantID from the response. Do not include quotes in variable values.
4. POST {{base}}/api/orders with Bearer Token {{customerToken}}. In Headers set Idempotency-Key to one fixed, unused value such as lesson-001. Do not use a dynamic GUID on every retry. Choose Body → raw → JSON and use the following body.

```json
{
  "restaurant_id": "{{restaurantID}}",
  "total": 45000,
  "delivery_location": {"lat": 12.9716, "lng": 77.5946}
}
```

5. Save the returned id as orderID. Repeat unchanged to see the same 201 and body. Change 45000 to 45001 and resend with the same key for 409. Restore the original amount. GET {{base}}/api/orders/{{orderID}} as the original customer, then with otherCustomerToken. Expect 200 and 403.
6. POST {{base}}/api/orders/{{orderID}}/status as the restaurant with `{"status":"ACCEPTED"}`. Expect 409 PAYMENT_REQUIRED.
7. In PowerShell load the secret as in lab step 3. Use the **Postman** order UUID to generate a fresh payment. The two printed values are short-lived test data.

```powershell
$postmanID = Read-Host 'Paste the Postman order UUID'
$mock = go run ./cmd/mockpayment -order $postmanID -amount 45000 | ConvertFrom-Json
$mock.body
$mock.signature
```

8. POST {{base}}/api/payments/webhook with No Auth and header X-Signature set to the second value. Use raw JSON and paste the exact first value, with no code fences, added newline or beautification. Check Content-Type is application/json. The first response is 200 with PAID and PLACED. Resend for 409. An unexpected 401 usually means the body changed, a different key was used or the timestamp is stale.
9. Repeat step 6, then send `{"status":"READY"}` as the restaurant. Both succeed. Send `{"status":"CANCELLED"}` as customer to see 409, then as restaurant to see REFUND_REQUIRED. Use GET again for the final order. A new order cancelled before payment is a separate scenario. A signed payment for that cancelled order returns 409.

## Tests and evidence

The local API demo persists records. The suite creates a separate random schema per integration fixture and removes only that schema at cleanup. TEST_DATABASE_URL must point to the local Compose instance with PostGIS enabled. With this variable absent database tests skip.

```powershell
$env:TEST_DATABASE_URL = 'postgres://tomato:tomato_dev@127.0.0.1:5432/tomato?sslmode=disable'
go fmt ./...
go vet ./...
go test ./...
go build ./...
go test -count=3 -v ./internal/httpapi -run 'TestPayment|TestCancellation|TestConcurrentCreate'
go test -v ./internal/orders
```

The installed Windows/386 Go toolchain cannot run the race detector. Run `go test -race ./...` on supported Linux with the test URL, or use this Docker command from PowerShell. It shares the Compose network and mounts only the Go inputs.

```powershell
$network = docker inspect (docker compose ps -q db) --format '{{range $name, $v := .NetworkSettings.Networks}}{{$name}}{{end}}'
docker run --rm --network $network --mount "type=bind,src=$PWD/go.mod,dst=/src/go.mod,readonly" --mount "type=bind,src=$PWD/go.sum,dst=/src/go.sum,readonly" --mount "type=bind,src=$PWD/internal,dst=/src/internal,readonly" --mount "type=bind,src=$PWD/cmd,dst=/src/cmd,readonly" --mount "type=bind,src=$PWD/migrations,dst=/src/migrations,readonly" -w /src -e GIN_MODE=release -e TEST_DATABASE_URL=postgres://tomato:tomato_dev@db:5432/tomato?sslmode=disable golang:1.27.4-bookworm go test -race -count=1 ./...
```

| File | What to demonstrate |
|---|---|
| [internal/orders/state_test.go](../internal/orders/state_test.go) | Evaluate each of the six current states against each next state for four roles. Verify unpaid and unassigned failures separately. |
| [internal/httpapi/integration_test.go](../internal/httpapi/integration_test.go) | Shared testDB now applies identity and order SQL to each isolated schema. |
| [internal/httpapi/orders_integration_test.go](../internal/httpapi/orders_integration_test.go) | Actor seeding, role checks, replay, corrected input after rollback, 100 concurrent submissions, immutable history, delivery fixture and forced transition callback failure. |
| [internal/httpapi/webhook_test.go](../internal/httpapi/webhook_test.go) | Independent signing helper, both freshness boundaries, malformed headers, changed secret and raw-body sensitivity. |
| [internal/httpapi/payments_integration_test.go](../internal/httpapi/payments_integration_test.go) | Signed amount and type checks, duplicate IDs, forced rollback, competing status changes, paid and unpaid cancellations and repeated races. |
| [.github/workflows/ci.yml](../.github/workflows/ci.yml) | Generates a disposable webhook key, runs race tests and expects three migrations after restart. |
| [README](../README.md), [architecture](../ARCHITECTURE.md), [progress](../PROGRESS.md), [AI log](../AI_USAGE.md), this guide | Setup, trade-offs, verified results, AI contribution and walkthrough practice. |

The race detector checks unsafe concurrent Go memory accesses. The integration assertions count committed SQL rows. Passing one does not establish the other. The 100 requests run through Go HTTP handlers against PostgreSQL. This is a correctness test, not a throughput benchmark for a cloud deployment.

## Interview questions and answers

1. **What is idempotency?** Repeating one logical request with the same key and input returns its original result and creates no additional order.
2. **Why scope by customer and endpoint?** Two customers can choose the same string. Two endpoints can also represent different operations. Neither should share another operation's receipt.
3. **Why include a hash?** It detects reuse of one key with a changed restaurant, amount or location. This API rejects that ambiguity with 409.
4. **Why do equivalent JSON objects yield the same order hash?** Decoding into typed fields and serializing a normalized structure removes differences such as key ordering.
5. **Why does a webhook with one added space fail?** The provider authenticated the exact byte sequence. Whitespace changes those bytes.
6. **What if the server crashes before commit?** Uncommitted writes roll back when the database session ends. A retry can claim the key.
7. **What if the server crashes just after commit?** The order and receipt are durable. A retry finds the original receipt.
8. **What happens when 100 requests use the same key?** The unique constraint admits one writer. The others can retrieve its response after commit. Our test asserts one order, one event and one receipt.
9. **Why use a deferred foreign key?** The receipt needs to claim the key before the order is inserted. The referenced order must exist by commit.
10. **What is the purpose of FOR UPDATE?** Competing changes to that row wait. A waiting transaction checks the current state after acquiring the lock.
11. **Why does the payment handler lock the same row as cancellation?** Otherwise both could act on stale state and lose the refund decision.
12. **Can an admin accept an order?** No. Admins may read and cancel before pickup. Only the responsible restaurant accepts a paid order.
13. **Why use integer minor units?** They support exact comparisons without binary floating-point rounding.
14. **Why separate order and payment status?** A successful payment does not imply that a restaurant is preparing the food.
15. **Why is a timestamp insufficient against replay?** The same request could be sent repeatedly within the time window. A unique committed provider ID detects reuse.
16. **What if the provider uses another ID for the same order?** The payment status check and unique order_id still prevent another applied success.
17. **How does HMAC differ from the order request hash?** HMAC uses a shared secret to authenticate the message. The unkeyed digest is used only for comparison of validated order data.
18. **Can you get a new status without an event?** Application status updates and event inserts share the same transaction. Either both persist or neither does.
19. **What happens when payment and cancellation race?** Cancellation first leaves no applied payment. Payment first leads to a cancellation marked REFUND_REQUIRED.
20. **How will Phase 5 avoid losing jobs?** Insert a durable job inside OnTransition using the same transaction as READY. A separate worker handles it after commit.
21. **Why is there no pickup demo through Postman yet?** The order has no assigned rider until dispatch is implemented. Bypassing ownership would invalidate the safety guarantee.
22. **What is the cost of storing receipts forever?** Tables and indexes grow. Any eventual expiration policy needs a documented retry guarantee and cleanup process.

## Before Phase 4

Study longitude versus latitude, SRID 4326, geography versus geometry, GiST spatial indexes, ST_DWithin, indexed nearest-neighbour queries, UPSERT with ON CONFLICT, and server-side heartbeat freshness. Practice explaining why a rider with no ping for 60 seconds must be excluded even if a periodic cleanup job has not run yet. Location ingestion is still pending.
