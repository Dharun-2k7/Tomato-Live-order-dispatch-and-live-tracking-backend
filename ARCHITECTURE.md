# Tomato Live architecture

## Running through Phase 2

```mermaid
flowchart LR
    Client -->|HTTPS on Render| Gin
    Gin -->|GET /health| Liveness
    Gin -->|GET /ready| Pool
    Gin -->|Registration and login| Accounts
    Gin -->|Bearer token| Verification
    Verification -->|Current user| Pool
    Accounts --> Pool
    Gin -->|Evaluation mode only| Batch
    Batch --> Pool
    Startup -->|embedded migrations| Pool
    Pool -->|direct TLS on Neon| PostgreSQL
```

One stateless Go binary runs in Docker. Compose supplies local PostGIS. The Render Blueprint targets a single Free web service with Neon as the persistent store. Render terminates HTTPS. The process listens on 0.0.0.0 at PORT. The container filesystem holds no application state.

The startup goroutine retries migration failures with exponential delay capped at 30 seconds. Each attempt has a 30-second deadline. A transaction-scoped advisory lock serializes startup migrations across overlapping deploys. PostgreSQL commits each batch of schema changes and version records together. Use immutable unique filenames with three-digit prefixes. Add new files to change the schema. Only transactional SQL is supported.

Readiness checks migration completion and calls postgis_version() within three seconds. The pool replaces unusable connections on demand. A failed request can return 503 before the next succeeds. The pool opens at most five connections by default, keeps zero mandatory idle sessions and retires idle connections after two minutes. An interrupt cancels initialization, drains HTTP for up to ten seconds and closes the pool.

## Identity and access

Users have a UUID and one of four roles. Email and bcrypt hash are either both present or both absent for token-only evaluation identities. A unique normalized email prevents concurrent duplicates. A composite foreign key from each profile to the user ID and role prevents mismatched profiles. The SQL capacity check protects every writer. Seeded rider coordinates and heartbeat occupy one row per rider.

Registration writes the user and profile atomically. Login signs a one-hour HS256 token with the subject, role, issuer, audience, issue time and expiration. Authentication checks the signature, algorithm and claims. /me reloads the matching user. The role and owner middleware are exercised on a test route pending role-specific endpoints. Resource IDs that differ from the actor ID will need a database ownership lookup. Only a trusted local CLI creates test admins.

Evaluation is opt-in, unauthenticated and limited to 1,000 of each role per call. The server queues SQL with pgx.Batch in a single transaction. There is no refresh flow or automatic deletion of expired actors. Keep evaluation disabled outside the competition. See [lesson 2](docs/phase-02.md).

## Endpoint contract

Implemented routes include GET /health, GET /ready, POST /api/auth/register, POST /api/auth/login, GET /api/auth/me, POST /api/eval/actors when enabled, GET /docs and GET /docs/openapi.yaml. Order, payment, location ingestion, offers, tracking and support routes in the table are planned.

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
| GET /docs | OpenAPI documentation |

PostgreSQL will own order state, payments, assignments, capacity and River jobs. On READY, insert the job in the order transaction. Independent River workers in this process will reserve capacity and issue offers. Lock rows and enforce uniqueness in SQL. Compare deadlines to database time even when expiration processing lags. Recover durable jobs and reconcile expired offers, reservations and unassigned READY orders on restart. Riders silent for 60 seconds are ineligible.

Use bounded direct connections for River and one dedicated reconnecting LISTEN session for SSE notifications. Track total connections across pools. A subscriber receives a database snapshot on reconnection. Notifications are hints and can be lost during downtime. Never hold a database connection per stream.

For support, recheck [Gemini pricing](https://ai.google.dev/gemini-api/docs/pricing), model function calling and [project limits](https://ai.google.dev/gemini-api/docs/rate-limits) before enabling a free-only key. Gemini 3.5 Flash-Lite is a candidate. Use deterministic authorized data lookups and templates for missing credentials, throttling, errors or unsupported models. Avoid transmitting personal details.

## Free deployment limits

Public documentation reviewed December 23, 2026. Account balances and actual deployment remain unverified.

* [Render Free](https://render.com/docs/free) grants 750 instance hours per workspace each month. After 15 minutes without inbound traffic, the service may sleep. Its free instance has [512 MB and 0.1 CPU](https://render.com/docs/blueprint-spec). The API, workers and streams stop together. A cold start can exceed an offer deadline. Do not send synthetic keep-alive traffic. Check build and egress allowances before deployment.
* [Neon Free](https://neon.com/docs/introduction/plans) includes 100 CU-hours and 5 GB egress per project per month, with 1 GB storage per project subject to the account cap. Continuous 0.25 CU operation for 400 hours would exhaust that compute budget. Polling can keep the database awake. Bound retries and retention, update locations in place and monitor consumption.
* [Standard GitHub-hosted runners](https://docs.github.com/en/actions/concepts/billing-and-usage) are free for public repositories. No paid runners or cloud credentials are required for tests.

This configuration targets competition demonstrations. Sustained 50,000-order days have not been benchmarked. Free hosting cannot guarantee uninterrupted background processing or availability through January 31, 2027. Pause when quotas run out. Do not enable billing or provision paid resources.
