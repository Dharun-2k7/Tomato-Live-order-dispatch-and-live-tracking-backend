# Tomato Live architecture

## Running through Phase 9.5

```mermaid
flowchart LR
    Client -->|HTTPS on Railway| Gin
    Gin -->|GET /health| Liveness
    Gin -->|GET /ready| Pool
    Gin -->|Registration and login| Accounts
    Gin -->|Bearer token| Verification
    Verification -->|Rider and owner| Location
    Verification -->|Order owner or admin| SSE[Tracking gateway]
    Verification -->|Order owner or admin| Support
    Verification -->|Admin only| Delays
    Support -->|Check access and reload facts| Pool
    Support -->|Optional filtered keywords| Gemini
    Gemini -->|Proposed tool and topic| Support
    Delays -->|Page of current facts| Pool
    Support --> Rules[Local classification and ETA]
    Delays --> Rules
    PostgreSQL -->|Committed ID notifications| Listener[One direct LISTEN session]
    Listener -->|Wake interested devices| SSE
    SSE -->|Short snapshot queries| Pool
    SSE -->|Flushed SSE frames| Client
    Location -->|One conditional UPSERT| Pool
    Nearest[Internal rider search] -->|Distance and eligibility| Pool
    Verification -->|Current user| Pool
    Accounts --> Pool
    Verification -->|Order endpoints| Orders
    Gin -->|Raw bytes and signature| Webhook
    Webhook -->|Verified payment| Orders
    Orders -->|Transactions| Pool
    Orders -->|READY and job in one transaction| River[(River tables)]
    River -->|Async job| Worker
    Worker --> Nearest
    Worker -->|Reserve, expire, reconcile| Pool
    Verification -->|Own inbox and acceptance| Offers
    Offers --> Pool
    Gin -->|Evaluation mode only| Batch
    Batch --> Pool
    Startup -->|embedded migrations| Pool
    Pool -->|direct TLS on Neon| PostgreSQL
```

One stateless Go binary runs in Docker. Compose supplies local PostGIS. Railway terminates HTTPS and runs one container for the API, React assets, workers and gateway. Neon holds the durable data. The Render Blueprint remains an alternative. The process listens on 0.0.0.0 at PORT. The container filesystem holds no application state.

The startup goroutine retries migration failures with exponential delay capped at 30 seconds. Each attempt has a 30-second deadline. A transaction-scoped advisory lock serializes startup migrations across overlapping deploys. PostgreSQL commits each batch of schema changes and version records together. Use immutable unique filenames with three-digit prefixes. Add new files to change the schema. Only transactional SQL is supported.

After application SQL commits, River runs its own versioned migrations. Workers start after both steps. Readiness checks database initialization and calls postgis_version() within three seconds. The tracking listener reconnects independently. Readiness alone does not prove that notifications are flowing. The pool replaces unusable connections on demand. Five pooled connections serve HTTP, River jobs, maintenance and tracking reads. Tracking can use at most two concurrently on this pool. Idle connections retire after two minutes. One direct listener each for River and tracking brings the normal maximum to seven database sessions per process. Budget for overlapping deploys. A transaction passes its own pgx.Tx to every helper. Reconciliation collects rows before inserting jobs.

Shutdown drains HTTP for up to ten seconds, allows River eight seconds to finish, requests cancellation if needed and closes the pool last. A hard stop leaves work for recovery. No paid worker or cache is needed.

## Data model

[Versioned SQL migrations](migrations) define these relationships. The diagram shows the main ownership paths. Optional links allow an order to exist before payment or assignment.

```mermaid
erDiagram
    users ||--o| restaurants : operates
    users ||--o| riders : rides
    users ||--o{ orders : places
    restaurants ||--o{ orders : prepares
    riders ||--o| rider_locations : reports
    orders ||--|| idempotency_keys : identifies
    orders ||--o| payment_events : confirms
    orders ||--|{ order_events : records
    orders ||--o{ dispatch_offers : generates
    riders ||--o{ dispatch_offers : receives
    dispatch_offers ||--o| assignments : creates
    orders ||--o| assignments : permits
    riders ||--o{ assignments : fulfills
    riders ||--o{ delivery_routes : follows
    delivery_routes ||--|{ delivery_route_stops : contains
    orders ||--o{ delivery_route_stops : requires
```

| Invariant | Database enforcement |
|---|---|
| A retried submission identifies the same order | Composite primary key on customer, endpoint and request key. The stored request hash detects changed input. |
| Only one successful payment per order | Unique provider event ID and unique order ID. A failed transaction rolls back both payment and order changes. |
| One pending offer and one assignment per order | A partial unique index protects pending offers. The assignment primary key is the order ID. A composite foreign key ties it to the matching rider and offer. |
| Concurrent work cannot overfill a rider | Conditional updates and a check constraint keep reservations plus active deliveries within capacity. |
| Fresh, bounded location storage | One row per rider, conditional updates and a GiST index on the geography point. This trades GPS history for bounded storage. |

## From payment to pickup

```mermaid
sequenceDiagram
    participant P as Payment provider
    participant K as Restaurant
    participant A as Gin API
    participant D as PostgreSQL and River
    participant W as Worker
    participant R as Rider
    participant C as Customer
    P->>A: Signed payment event
    A->>D: Record payment and mark paid
    K->>A: ACCEPTED then READY
    A->>D: Commit READY and dispatch job together
    W->>D: Lock order and reserve nearest eligible rider
    W->>D: Save pending offer and scheduled expiry atomically
    R->>A: Read offers and accept
    alt Valid at database time
        A->>D: Convert reservation to active assignment
        D-->>A: Notify after commit
        A-->>C: SSE rider_assigned with current snapshot
        R->>A: GPS pings and PICKED_UP
        A->>D: Persist each authorized update
        A-->>C: SSE movement, ETA and status
    else Deadline reached
        A->>D: Release pending reservation once and enqueue retry
        A-->>R: 409 OFFER_EXPIRED
    end
```

The scheduled expiry worker handles silence even when no acceptance arrives. A late acceptance takes the same guarded expiry path if the offer is still pending. A new attempt excludes riders already tried in the round. The order remains `READY` while assigned until pickup.

## Identity and access

Users have a UUID and one of four roles. Email and bcrypt hash are either both present or both absent for token-only evaluation identities. A unique normalized email prevents concurrent duplicates. A composite foreign key from each profile to the user ID and role prevents mismatched profiles. The SQL capacity check protects every writer. Seeded rider coordinates and heartbeat occupy one row per rider.

Registration writes the user and profile atomically. Login signs a one-hour HS256 token with the subject, role, issuer, audience, issue time and expiration. Authentication checks the signature, algorithm and claims. /me reloads the matching user. The customer role middleware guards creation. Order reads and changes compare the verified subject to the order's actual participants. Comparing a user ID directly with the order ID would be incorrect. Only a trusted local CLI creates test admins.

Evaluation is opt-in, unauthenticated and limited to 1,000 of each role per call. The server queues SQL with pgx.Batch in a single transaction. There is no refresh flow or automatic deletion of expired actors. Keep evaluation disabled outside the competition. See [lesson 2](docs/phase-02.md).

## Order and payment consistency

An order and its payment progress independently. The server recomputes orders against published menus. Evaluator and legacy API orders without a menu keep the original submitted total contract. Payment must equal the stored total exactly. PostgreSQL bigint and Go int64 keep money integral. Coordinates use PostGIS geography, with longitude first in ST_Point.

```mermaid
stateDiagram-v2
    [*] --> PLACED
    PLACED --> ACCEPTED: Restaurant after payment
    ACCEPTED --> READY: Restaurant
    READY --> PICKED_UP: Assigned rider
    PICKED_UP --> DELIVERED: Assigned rider
    PLACED --> CANCELLED: Customer, restaurant or admin
    ACCEPTED --> CANCELLED: Customer, restaurant or admin
    READY --> CANCELLED: Restaurant or admin
    DELIVERED --> [*]
    CANCELLED --> [*]
```

**Create.** Hash the normalized typed request with SHA-256. A unique (customer, endpoint, key) tuple selects one writer. Store the generated order ID and original response in the same transaction as the new order and first event. A deferred order foreign key allows reservation first. With PostgreSQL READ COMMITTED, the losing INSERT waits for the competing transaction and then a separate SELECT can see the committed result. An identical retry gets the original 201 and body. Changed input gets 409. A rollback frees the key. There is no expiry policy in Phase 3.

**Update.** Payment and transitions take a FOR UPDATE lock on the same order. A trigger blocks ordinary updates, deletes and truncation of history. OnTransition runs inside the transaction. A forced failure after enqueue rolls back READY, its event and the job. Rider selection runs exclusively in the worker. Acceptance and expiry append READY → READY events linked to the offer. System expiration has no human actor.

**Payment.** The server verifies a timestamped HMAC over the original bytes before decoding. The tolerance defaults to 300 seconds in either direction. The payment table enforces unique provider event IDs and a single success per order. Only committed successes consume event IDs. PAID still requires restaurant acceptance. If cancellation commits first, a later signed success receives 409 and is not recorded. If payment commits first, cancellation records REFUND_REQUIRED. Refund execution and real payment reconciliation are outside the mock. The signing key comes from the environment and must be separate from the JWT secret.

See [Phase 3](docs/phase-03.md) for the exact request contract, SQL and walkthrough.

## Rider heartbeats and discovery

The Phase 2 table already has the required primary and foreign key rider_id, geography(Point,4326) position, timestamptz last_seen_at and rider_locations_geo GiST index. The Phase 4 API uses one statement per valid ping, updating only the latest row. PostgreSQL timestamps the statement before row-lock waits. The update requires a strictly newer timestamp. Database receipt order is the available ordering signal because the client supplies no sequence or measurement time.

The search joins locations to rider capacity, applies a strict age below 60 seconds, excludes previously offered UUIDs, and filters by ST_DWithin. The result includes geodesic distance in metres and is ordered by ST_Distance then rider UUID. The caller can supply a radius, candidate limit, exclusions and a pgx pool or transaction. A 5 km search on a synthetic 10,000-point grid used GiST, while a 100 km search covering the whole grid used other indexes and a sequential scan. See the [measurement details](docs/phase-04.md).

Reading a candidate conveys no right to its remaining capacity. The worker locks and rechecks before reserving. Location writes do not update counters. LatestForOrder reads the latest assigned position internally. Tracking uses a separate authorized query with distances and freshness. There is no public location list.

## Dispatch transactions

PostgreSQL holds both the River queue and application rows. READY inserts dispatch_order with InsertTx. A worker locks a paid, unassigned READY order and checks for a pending offer. It searches up to 100 candidates within 5 km, skips busy rider rows, rechecks capacity and locks the location before checking heartbeat age and distance. Reservation, the offer and its scheduled expire_offer job commit together. An order may have many historical offers, one pending offer and one assignment over its lifetime.

Lock the order first, an existing offer second, then rider capacity, rider location if needed and finally assignment changes. Expiration and cancellation update a pending offer conditionally. Only the winner decrements the reservation. Acceptance checks clock_timestamp() after waiting for locks. A timely acceptance moves one reserved slot to active, inserts the assignment and updates the order reference. Assigned orders stay READY. Delivery closes the assignment and releases capacity. Cancellation clears the order reference and retains assignment history.

With no candidates the default backoff is 1, 2, 4, 8 and then 16 seconds. Surge policy can shorten this delay. Exhausting alternatives starts a new round after a configurable delay. Startup and 30-second reconciliation enqueue up to 200 overdue orders per pass. Delayed or duplicated jobs recheck the database. Service suspension pauses both dispatch and tracking. See the [Phase 5 guide](docs/phase-05.md) for failure cases, locks and measured results.

## Live order tracking

Migration 005 adds two row triggers. A changed order status or rider reference publishes its order ID. A successful location write publishes its rider ID. PostgreSQL defers NOTIFY until commit. There is no second application write, external call or event table on the hot path. The shared listener routes signals by exact order and rider topic. It never writes to HTTP sockets.

Each authenticated stream registers its order before the first read. The query checks the owning customer or the explicitly permitted admin role. The handler starts streaming only after authorization. When an assignment appears, the device registers its rider topic and schedules a second read to cover pings during that handoff. Each device has one pending signal. Reading the newest database state recovers intermediate changes that coalesced. At most 512 streams run per process. A shared one-second timer wakes only due freshness checks. Heartbeats require no SQL.

After interruption, the gateway retries with a delay from one to 30 seconds, reissues LISTEN and signals a fresh snapshot to all devices. A stream that cannot reload state closes. Clients reconnect for the current state. Each write has a five-second deadline and each stream ends at JWT expiry, client disconnect, shutdown or a terminal event. The [Phase 6 guide](docs/phase-06.md) covers ETA, offline handling, event examples and local measurements.

## Endpoint contract

Implemented routes include GET /health, GET /ready, POST /api/auth/register, POST /api/auth/login, GET /api/auth/me, POST /api/eval/actors when enabled, GET /docs and GET /docs/openapi.yaml. The [published schema](https://tomato-live-production-8f855b41.up.railway.app/docs/openapi.yaml) documents the following routes. See the [verification table](README.md#feature-status-and-evidence) for the checks completed on Railway.

| Method and path | Required behavior |
|---|---|
| POST /api/eval/actors | Enabled by EVAL_ENABLED. Accept riders, restaurants, customers counts, near {lat,lng} and rider_capacity. Return riders [{id,token,capacity}], restaurants [{id,token}], customers [{id,token}] |
| POST /api/orders | Customer JWT and Idempotency-Key. Order JSON includes id, status and total |
| POST /api/orders/:id/status | Authorized legal transitions, payment required for ACCEPTED |
| GET /api/orders/:id | Authorized order snapshot |
| POST /api/riders/:id/location | Update latest coordinates and heartbeat |
| GET /api/riders/:id/offers | Return {"offers":[{"offer_id":"...","order_id":"..."}]} |
| POST /api/riders/:id/offers/:offerId/accept | Transactional acceptance within 30 seconds |
| GET /api/orders/:id/track | Authorized customer SSE with snapshots, heartbeats, position, status and ETA |
| POST /api/payments/webhook | id, type payment.succeeded, data {order_id,amount}. Verify X-Signature t=<unix seconds>,v1=<hex HMAC-SHA256(secret, t + "." + raw body)> and deduplicate |
| POST /api/support/ask | Grounded order answers and delay classification |
| GET /api/admin/delays | Admin-only evidence and timestamps, filterable by classification with keyset pagination |
| GET /docs | OpenAPI documentation |
| GET /api/eval/pickup | Evaluation only. Restaurant JWT reads its own pickup coordinates. Actor JSON remains unchanged. |

## Simulator and independent checks

The [Phase 8 simulator](docs/phase-08.md) runs as a separate client on the developer machine. It needs no database connection or cloud provider. The CLI creates evaluation actors and uses the restaurant's signed identity to obtain its actual pickup coordinates. It calls support with `X-Support-Mode: fallback` to bypass inference while retaining authentication, ownership checks and the normal tools. The header is optional for all existing clients.

A bounded channel feeds order workers. Rider loops move and poll independently, while a semaphore limits concurrent short requests. A separate cap controls customer streams. The client correlates pings with SSE frames by rider ID and database heartbeat timestamp. A fixed generation cutoff, explicit drain and shutdown joins keep incomplete work visible. The service keeps the same River queue, locks, constraints, deadlines, migrations and deployment footprint.

Reports contain a random run UUID also embedded in the idempotency keys. The optional local TestSimulationAudit reads one repeatable-read, read-only PostgreSQL snapshot. It checks payments, terminal states, assignment timing and slot occupancy against the report. Client latency includes polling. Server event timestamps provide a separate measure of dispatch. In-process race tests use dedicated schemas and can exercise rollback, row locking and worker recovery beyond the visibility of a public client.

## How support reads one consistent order

Gin checks identity, role and JSON. The service checks ownership before using any quota, releases the pool connection and passes only recognized question words to an optional selector. Two simultaneous calls per process, a single attempt and an eight-second default deadline bound external work. A busy, missing, unavailable or invalid provider takes the local path. Neither health endpoint depends on Gemini.

The four tool schemas take only a topic. The server pins the order and actor, validates one tool and discards model prose. A fresh SQL statement reads order, active assignment, dispatch history, payment and events together, rechecking ownership before rendering. The Phase 6 tracking query supplies distances and heartbeat time. Its Estimate method clears stale estimates. A status transition during selection is visible if committed before the final statement starts. Later changes appear on the next request or SSE stream.

Go derives the classification and answer locally. The admin route uses the same rules, omits the timeline aggregation and skips the provider. UUID keyset scans bound work per page. Filtered pages may be empty with a continuation cursor. Each page reflects its own read time. No extra table, queue, connection pool or stored model answers are needed.

Use only a project without billing. Recheck [Gemini pricing](https://ai.google.dev/gemini-api/docs/pricing#gemini-3.5-flash-lite), [function calling support](https://ai.google.dev/gemini-api/docs/models/gemini-3.5-flash-lite) and [project limits](https://ai.google.dev/gemini-api/docs/rate-limits) before enabling a key. The server allows only the reviewed model and cannot inspect a project's billing status. See the [pipeline, thresholds and trade-offs](docs/phase-07.md).

## Free deployment limits

The December 27 deployment used Railway in US East and Neon in Singapore. Cross-region round trips add latency to multi-statement transactions. Reproduce the local load test separately before drawing conclusions about hosted throughput.

* [Railway Free](https://docs.railway.com/pricing/free-plan) includes a monthly usage grant of $5. Exhaustion pauses service until renewal. River queue traffic, 30-second recovery jobs and tracking listener probes after 45 seconds of inactivity can prevent sleep even without visitors. A single process keeps deployment simple but workers, streams and HTTP share resources and restart together.
* [Neon Free](https://neon.com/docs/introduction/plans) includes 100 CU-hours and 5 GB egress per project per month, with 1 GB storage per project subject to the account cap. Continuous 0.25 CU operation for 400 hours would exhaust that compute budget. Polling can keep the database awake. Bound retries and retention, update locations in place and monitor consumption.
* [Standard GitHub-hosted runners](https://docs.github.com/en/actions/concepts/billing-and-usage) are free for public repositories. No paid runners or cloud credentials are required for tests.

This configuration targets competition demonstrations. Sustained 50,000-order days have not been benchmarked. Free hosting cannot guarantee uninterrupted background processing or availability through January 31, 2027. Pause when quotas run out. Do not enable billing or provision paid resources.

## Phase 9 · Demand and shared delivery routes

The [implementation guide](docs/phase-09.md) covers configuration, queries and limitations. No extra process or service is required. Gin uses per-category process-local token buckets for validated peer IPs or authenticated subjects. Restarts reset limits. Trust only verified proxy CIDRs. Payment callbacks and open streams stay outside this middleware.

River uses local PostGIS demand and remaining rider slots after unsuccessful nearest-rider searches. Pressure and waiting age influence durable retry timing and priority. The existing rider row still controls capacity. A score cannot reserve a slot.

Acceptance, assignment and optional plan creation commit together. Order → offer when applicable → rider → location when needed → route is the lock order. Partner state is read under rider serialization. Migration 006 adds demand indexing and retry counts. Migration 007 ties one open route to a rider and two assignments, storing ordered stops and their outcomes. Disabling creation does not disable stop maintenance. Stop updates notify both order channels on commit. SSE and support use the pending route prefix through the authorized order's drop. The ordered list is rider-only. A slow or sleeping process delays retries, while restart recovery reads persisted state.

## Phase 9.5 · Registered customers, kitchens and delivery partners

The [UI guide](docs/phase-09-5.md) describes the modules and local tests. The Node stage runs npm ci, type checks and builds the frontend. The Go stage compiles the API. The scratch image contains the API, CA roots and frontend/dist. Gin serves the SPA on explicit page paths. /api, /docs, /ready and /health keep their original handlers. The browser sends same-origin bearer requests. No separate runtime, CORS proxy or additional paid service is required.

A signed-in user can read orders through a role-specific SQL predicate. The rider activity projection adds the database clock, current offer deadlines, capacity and last heartbeat. The mandatory offer list stays unchanged. The admin projection reads fleet totals, counts and averages from PostgreSQL. Its all-time aggregates may scan substantial history. Results include synthetic records and the ledger identifies their source. The operations dashboard reads /api/admin/live-surge for registered riders. The existing /api/admin/surge endpoint retains the evaluation pool.

Migration 009 adds a public name, address, open flag and menu to each restaurant. A menu contains up to 20 dishes. Its JSONB representation keeps publication atomic. Only the restaurant owner can update it. The public catalog returns at most 60 open restaurants with registered logins and no legacy workspace. The storefront sorts these kitchens by distance to the selected pin. On an empty database the owner must publish before customers can order.

Order creation claims the idempotency key before looking up prices. Replays return the original result even after a menu change. On a fresh request, a shared PostgreSQL row lock prevents a price edit from racing checkout. The API validates the exact item names, positive quantities, address and integer total against current prices. The order stores the restaurant name, pickup address and delivery address. Text delivery instructions in the list response are visible only to the buyer and the assigned rider during delivery. Existing order coordinates remain available to authorized participants.

The restaurant determines an order's dispatch pool, surge demand, history label and checkout path. PostgreSQL derives that pool from the restaurant account and its optional workspace. The older storefront created password logins in a shared practice workspace. These customers can order from a registered restaurant with a published menu while retaining access to their practice orders. A public order always goes to the registered fleet. Evaluator and private tour accounts remain confined to their own pools. When DEMO_ENABLED is true, /demo can create a separate private customer, restaurant and rider. Simulated pings are confined to that delivery. The registered rider dashboard reads browser geolocation.

The competition payment provider is a mock. Local Compose enables a customer checkout button that signs the authenticated customer's stored order ID and total inside Go. The existing signed webhook middleware, amount checks and payment transaction still run. Storefront checkout rejects evaluator, practice and tour orders. The demo payment endpoint rejects public orders, including those placed by older customers. Standalone and Render configuration leave storefront checkout off unless explicitly enabled. There is no money transfer or automatic refund.

### Checkout recovery

The browser treats a rejected order differently from a lost response. A menu change or missing restaurant triggers a fresh catalog read. The customer reviews new prices and explicitly removes unavailable dishes. A kitchen going offline leaves the bag in the same browser tab.

Before sending an order, `frontend/src/checkout.ts` saves the body and idempotency key together in session storage for the signed-in customer. If the response is lost, **Retry same order** resends the saved request only when the customer chooses it. Rebuilding the body from a newer menu could change the total or item order and break idempotency. The server first looks up the key for this customer and endpoint. A matching committed request returns its original receipt even if the kitchen has since closed. A new request still has to pass menu validation. Success clears the bag and saved attempt. Logout clears this private data as well.

### Rendering and routing

React Router covers /, /restaurants, /restaurant/:id, /cart, /checkout, /orders, /track/:id, /login, /register, /profile, /customer, /customer/orders/:id, /restaurant, /restaurant-dashboard, /rider, /admin and /demo. Gin serves the static shell for these explicit paths. Other API paths retain JSON errors. The protected routes check the session for presentation and Go independently enforces identity and ownership.

The landing story starts with a local poster. On capable displays the browser imports React Three Fiber, Drei, GSAP and the Three.js meshes in a separate chunk. ScrollTrigger maps native scroll to a progress value. React owns the text, while useFrame applies camera and mesh transforms. A single canvas stays inside the story and stops rendering off screen. Other routes do not require it. Leaflet maps and Recharts are separate lazy imports. Motion handles ordinary UI transitions. See the [scene guide](docs/phase-09-5.md#the-3d-story).

### Menu and delivery data

Menu JSONB now also stores an optional vegetarian flag and dish description. Only a menu with every item explicitly marked vegetarian enters the pure vegetarian filter. The catalog aggregates quantities by current dish name over at most 100 recent delivered orders per listed shop. This bounded query uses the restaurant and status index but may still sort a busy restaurant's history. Sort order and estimated discovery times are client calculations. Discovery assumes 15 minutes plus four minutes per straight-line kilometre. Live ETA comes exclusively from authenticated order snapshots.

A kitchen request belongs to the existing item JSON and idempotency hash. Delivery instructions are joined with the private address before submission. The restaurant sees preparation requests. The buyer and current assigned rider receive the delivery address and instructions through the scoped order list. The price check holds a shared restaurant lock until commit. There is no extra fee, tax or coupon engine.

### Separating the two local workflows

The catalog script only contacts localhost or 127.0.0.1 with redirects disabled and requires mock checkout. It registers deterministic local restaurant emails and uses a random ignored password file. It refuses to overwrite a renamed restaurant. Sample restaurants have ordinary login accounts in the local registered fleet. They are marked Sample on screen and counted in the local operations dashboard. Review operations only with that context. They are never created on app start.

Each /demo session is a different workspace containing three synthetic actors. No admin token is issued. The server limits creation per IP and process and checks the 500-session lifetime ceiling under an advisory transaction lock. Private tokens last 15 minutes. A unique index permits one order per private session. The order deadline bounds dispatch retries, and expired reservations still release capacity. The browser holds private tokens only in memory and uses ordinary authenticated requests, including the rider inbox, offer acceptance and SSE. Leaving stops future automated actions. Committed rows remain in PostgreSQL. The original evaluator payloads and payment signing contract are unchanged.
