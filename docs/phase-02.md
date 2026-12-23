# Phase 2 · Authentication, authorization and evaluation actors

**Goal:** Explain how a JSON request becomes a trusted identity. Read the [setup instructions](../README.md) first. You need Go, Docker Desktop running Linux containers, and a terminal. Postman is optional. No paid account is involved.

## Prepare a 20-minute walkthrough

| Time | Demonstration |
|---|---|
| 0–3 min | Show /docs and explain the difference between authentication and authorization. |
| 3–7 min | Register a restaurant. Trace validation, bcrypt and the two SQL inserts. |
| 7–11 min | Log in. Explain each signed claim, then call /me with and without a token. |
| 11–14 min | Trace the middleware test showing 401, 403 and successful ownership. |
| 14–17 min | Create actors. Relate their IDs to users, riders and locations. |
| 17–20 min | Explain the duplicate signup race, forced rollback and limitations. |

## Two different questions

**Authentication** establishes identity. Login checks a password. Later requests carry a token that the server verifies. **Authorization** decides which actions that identity can take. A valid rider token should still be denied access to another rider's private resources.

```mermaid
sequenceDiagram
    participant C as Client
    participant G as Gin
    participant A as Accounts
    participant P as PostgreSQL
    C->>G: POST /api/auth/register
    G->>A: Validated email, password and role
    A->>A: bcrypt password
    A->>P: Insert user and optional profile atomically
    P-->>C: 201 via API with safe user fields
    C->>G: POST /api/auth/login
    G->>P: Look up normalized email
    P-->>A: ID, role and hash
    A->>A: Compare password and sign JWT
    A-->>C: 200 with token and user
    C->>G: GET /api/auth/me with Bearer token
    G->>G: Verify signature and claims
    G->>P: Match subject and role
    P-->>C: Current identity via API
```

### Read the Go code in execution order

1. **[cmd/api/main.go](../cmd/api/main.go)** retains the Phase 1 startup and shutdown flow. It creates the router and calls Mount before the server starts. **[internal/database/postgres.go](../internal/database/postgres.go)** exposes the existing bounded pool through Pool(). Requests share it.
2. **[internal/config/config.go](../internal/config/config.go)** reads JWT_SECRET and EVAL_ENABLED. A short key prevents startup. Minimum length alone cannot guarantee randomness. Generate a random key once per installation. A switch accepts literal true, false or an empty value. Only true enables the route. **config_test.go** exercises bad settings and the defaults.
3. **[internal/httpapi/auth.go](../internal/httpapi/auth.go)** wires the pool and signer into an accounts struct. `a.login` is a method value, a function that remembers its receiver. Mount groups routes under /api and sets Cache-Control to no-store. Gin matches the method and path before running the handlers. Evaluation is absent from the router when disabled.
4. **[internal/httpapi/middleware.go](../internal/httpapi/middleware.go)** contains reusable request checks. `validate[T any]` is a generic function. The type parameter T stands for the request type inferred at each call, such as Registration. `(*auth.Registration).Valid` is a method expression taking a pointer. Passing `&body` lets Valid normalize email in the original request value. The JSON decoder rejects unknown fields and a second JSON value. `64 << 10` is 65,536 bytes. The size cap limits request memory. Bad JSON gets 400. Invalid values get 422.
5. **[internal/auth/accounts.go](../internal/auth/accounts.go)** defines Credentials, Registration and User. Embedding Credentials promotes Email and Password into Registration. The public User type has no hash or password field. A pointer like `*float64` lets JSON decoding distinguish zero (valid latitude) from a missing coordinate (nil). The short-circuit `&&` checks prevent nil dereferences. A JSON tag such as `json:"email,omitempty"` names a field and omits it when its pointer is nil.
6. Credentials.Valid trims email and converts it to lowercase. Password bytes are never trimmed. Public roles are allowlisted. Restaurants require pickup. Public riders default to capacity two. The admin role fails public validation. CreateAccount performs bcrypt work before borrowing a connection for the transaction. `$1` and `$2` are bound SQL parameters. `Scan(&user.ID)` writes the returned UUID into the Go field. pgx.BeginFunc commits on nil and rolls back on error. SQLSTATE 23505 on users_email_key maps to HTTP 409. Two requests can both pass a read-before-insert check, so the database unique constraint decides which wins.
7. Login fetches a hash by normalized email. bcrypt combines a random salt with a configurable computational cost. Two hashes of the same password usually differ. CompareHashAndPassword checks the submitted password against the stored hash. There is no decryption step. The 8–72 UTF-8 byte rule reflects our minimum and [bcrypt's input limit](https://pkg.go.dev/golang.org/x/crypto/bcrypt). A multibyte character uses more than one byte. An unknown account also incurs bcrypt work and produces the same public 401 message as a wrong password. This reduces obvious timing differences. Never log credentials or tokens.
8. **[internal/auth/token.go](../internal/auth/token.go)** signs with HS256 using the server-only key. JWTs have three dot-separated parts. The header and payload are readable Base64URL data. The signature authenticates them. Anyone with the token can use it until expiry, so use HTTPS and keep it private. Role comes from the database at login. Never trust a client-supplied role on a login request.

| Claim | Meaning | Check |
|---|---|---|
| sub | User or actor UUID | Claims.Validate checks UUID syntax |
| role | Permissions category | One of the four roles |
| iss | Issuer | tomato-live |
| aud | Intended service | Includes tomato-api |
| iat | Issued time | Recorded when signed |
| exp | Expiration | Required and must be in the future, one hour from issue |

Verify calls [ParseWithClaims](https://pkg.go.dev/github.com/golang-jwt/jwt/v5) with an explicit HS256 allowlist, issuer, audience and expiration requirement. The key callback returns the server key. The library checks the signature and calls the additional Validate method. The blank identifier `_` ignores the parsed token object because only validated claims are used. Any error discards the claims. Refresh and revocation lists are deferred. Log in again after expiry or generate fresh evaluation actors. Changing the signing key invalidates old tokens.

### Middleware execution and authorization

Gin runs the Phase 1 request-ID and recovery middleware first. authenticate expects exactly one Authorization header containing two words. On success it puts the subject and role into the request context with c.Set. c.Next runs downstream handlers. On failure the shared fail helper calls AbortWithStatusJSON. An explicit return exits the current function. The response includes the same request ID as the X-Request-ID header.

```go
// Illustration from the tests. This route is not mounted in the application.
r.GET("/test/:id", authenticate(tokens), requireRole("rider"), requireOwner("id"), handler)
```

The `...string` parameter permits several roles. Missing or invalid credentials produce 401. A valid user with a disallowed role or another owner's ID gets 403. The test-only route exercises both checks. /me is open to all authenticated roles and derives the identity exclusively from the token. Its SQL query confirms the account still exists and has that role. For a future order endpoint, load the order's customer ID before checking ownership. An order UUID identifies an order, so comparing it directly to a user UUID would be incorrect.

### Database and evaluator

**[002_identities.sql](../migrations/002_identities.sql)** is applied by the Phase 1 migration runner. Creation times are timezone-aware. No update endpoints exist yet.

```mermaid
erDiagram
    USERS ||--o| RESTAURANTS : "same id and restaurant role"
    USERS ||--o| RIDERS : "same id and rider role"
    RIDERS ||--o| RIDER_LOCATIONS : "latest position"
    USERS {
        uuid id PK
        text email UK
        text password_hash
        text role
    }
    RESTAURANTS {
        uuid id PK
        geography pickup
    }
    RIDERS {
        uuid id PK
        int capacity
        int reserved_slots
        int active_deliveries
    }
    RIDER_LOCATIONS {
        uuid rider_id PK
        geography position
        timestamptz last_seen_at
    }
```

The primary key identifies the account. A composite foreign key checks the ID and role together. A customer cannot receive a rider profile. UNIQUE(id,role) provides a matching constraint for the foreign key. A rider with capacity 2 and one active delivery can have at most one reservation. CHECK constraints reject negative counters and excessive totals. PostgreSQL unique constraints allow multiple NULL emails. Actor accounts omit both email and hash and cannot log in with passwords. Admin rows require a hash.

**[internal/auth/actors.go](../internal/auth/actors.go)** validates required counts between 0 and 1,000 per category and a positive PostgreSQL integer capacity. This per-request limit accommodates the published test. Never leave this public write route enabled outside a controlled evaluation. Repeated requests create new rows. Expiration of tokens does not delete rows.

Seed allocates slices with make, including empty slices so zero results serialize as [] instead of null. Each group holds a slice pointing to the same backing array as the output. Assigning group.actors[i] fills that output. UUIDs come from google/uuid. Only coordinate offsets use math/rand/v2. Jitter stays within 0.001° on each axis and clamps to the poles and date line. ST_Point takes longitude first. SRID 4326 represents Earth coordinates. The geography type supports distances in metres, and GiST indexes support later spatial searches. A seeded rider gets a server timestamp. Continuous heartbeats belong to Phase 4.

The batch holds parameterized SQL commands. SendBatch reduces database round trips. Close consumes results and returns errors. The transaction provides atomicity. A failure rolls everything back, including earlier user inserts. The response returns only IDs and tokens, plus capacity for riders. No role string in the input can request an admin.

### Other files and dependencies

| Path | Responsibility |
|---|---|
| cmd/admin/main.go | Local operator tool. Reads a password from the terminal without echo and creates a new test admin through CreateAccount. Existing emails are never promoted. |
| internal/httpapi/docs.go | Embeds the specification with go:embed and serves Swagger UI assets locally. External schema validation is disabled in the UI. |
| internal/httpapi/openapi.yaml | OpenAPI 3 operations, examples, error schemas and HTTP bearer security for /me. |
| internal/auth/token_test.go | Checks claim requirements, expired tokens, wrong signature and disallowed algorithm. |
| internal/httpapi/auth_test.go | Tests valid and forbidden requests, malformed inputs, disabled evaluation, Swagger HTML, CSS, JavaScript and specification. |
| internal/httpapi/integration_test.go | Uses a unique test schema, runs identity SQL against PostGIS, exercises real handlers and drops only the generated schema at cleanup. |
| go.mod and go.sum | Pin dependencies and their verification hashes. golang-jwt/jwt/v5 handles JWT signing and verification, google/uuid supplies random UUIDs and validation, x/crypto/bcrypt hashes passwords, x/term hides typed passwords, swaggo/files/v2 packages the UI. x/sys is transitive. |
| .env.example and local .env | Document placeholders and supply local values respectively. Only the example belongs in Git. |
| docker-compose.yml | Passes the signing secret and evaluation flag to the existing local API. |
| render.yaml | Generates the deployment signing key and retains the evaluation switch on one free service. |
| .github/workflows/ci.yml | Creates a temporary CI secret, starts PostGIS, runs race tests and checks two migration versions after recovery. |
| README.md and ARCHITECTURE.md | Setup, deployed settings, implemented routes, trade-offs and future contract. |
| PROGRESS.md and AI_USAGE.md | Completion evidence, limitations and authorship. |
| docs/phase-02.md | This study guide. |

## PowerShell lab

Run the [README setup](../README.md) first. Set EVAL_ENABLED=true in your ignored .env for the actor exercise. Use unique local test data and avoid pasting real secrets into terminal history.

```powershell
docker compose up --build -d
$base = 'http://localhost:8080'
Invoke-RestMethod "$base/health"
Invoke-RestMethod "$base/ready"
Start-Process "$base/docs"
(Invoke-WebRequest -UseBasicParsing "$base/docs/openapi.yaml").StatusCode

function Send-TomatoJson($path, $data) {
    Invoke-RestMethod -Method Post -Uri "$base$path" -ContentType 'application/json' -Body ($data | ConvertTo-Json -Depth 5)
}

$tag = [guid]::NewGuid().ToString()
$login = @{ email = "customer-$tag@example.org"; password = [guid]::NewGuid().ToString() }
$customer = Send-TomatoJson '/api/auth/register' ($login + @{role='customer'})
$customer
Send-TomatoJson '/api/auth/register' @{email="cafe-$tag@example.org"; password=$login.password; role='restaurant'; pickup=@{lat=12.9716;lng=77.5946}}
Send-TomatoJson '/api/auth/register' @{email="rider-$tag@example.org"; password=$login.password; role='rider'}

$session = Send-TomatoJson '/api/auth/login' $login
$headers = @{ Authorization = "Bearer $($session.token)" }
$me = Invoke-RestMethod "$base/api/auth/me" -Headers $headers
$me.id -eq $customer.id

$batch = @{ riders=100; restaurants=10; customers=200; near=@{lat=12.9716;lng=77.5946}; rider_capacity=2 }
$actors = Send-TomatoJson '/api/eval/actors' $batch
$actors.riders.Count
$actors.restaurants.Count
$actors.customers.Count
$actors.riders[0].capacity
Invoke-RestMethod "$base/api/auth/me" -Headers @{Authorization="Bearer $($actors.riders[0].token)"}
```

Expected health and readiness are ok and ready. Swagger and YAML return 200. Registration returns 201 with id, email and role. Login returns 200 with token and user. The equality check prints True. Counts print 100, 10 and 200, followed by capacity 2. The rider identity has the same ID and no email. This exercise creates persistent local data. Run automated tests for disposable data.

### Failure cases

```powershell
curl.exe -i "$base/api/auth/me"
try { Send-TomatoJson '/api/auth/register' ($login + @{role='customer'}) } catch { [int]$_.Exception.Response.StatusCode }
try { Send-TomatoJson '/api/auth/register' ($login + @{role='admin'}) } catch { [int]$_.Exception.Response.StatusCode }
try { Send-TomatoJson '/api/auth/login' @{email=$login.email;password='wrong-password'} } catch { [int]$_.Exception.Response.StatusCode }
try { Send-TomatoJson '/api/eval/actors' @{riders=-1} } catch { [int]$_.Exception.Response.StatusCode }
```

Expect 401, 409, 422, 401 and 422 in that order. The disabled actor route returns 404. To test it, edit .env, set EVAL_ENABLED=false, run `docker compose up -d api`, then retry the actor call. Leave the switch off when no evaluation is planned. A missing route and an unavailable database have different meanings. Check /ready before debugging authentication.

### Trusted local test admin

Use a terminal on a machine you control with access to your own migrated local database. Use a new email. Anyone able to write directly to this database must already be trusted.

```powershell
$env:DATABASE_URL = 'postgres://tomato:tomato_dev@127.0.0.1:5432/tomato?sslmode=disable'
go run ./cmd/admin admin@example.org
```

Enter a unique password at the hidden prompt and press Enter. Expect Created admin followed by a UUID. Use the normal login endpoint for that account. No password goes into a command argument or the registration response. The CLI is separate from the deployed API image.

### Automated checks

```powershell
$env:TEST_DATABASE_URL = 'postgres://tomato:tomato_dev@127.0.0.1:5432/tomato?sslmode=disable'
go fmt ./...
go vet ./...
go test ./...
go test -count=1 -v ./internal/httpapi -run TestIntegration
go build ./...
```

Without TEST_DATABASE_URL the integration test explicitly skips. A successful build or vet usually prints nothing. For integration tests expect PASS and no permanent test schema. Six concurrent signup attempts should yield one 201 and five 409s. A synthetic check constraint causes a forced actor insert failure. An unchanged user count proves rollback.

On supported Linux/amd64 with a C compiler run `go test -race ./...`. For Windows/386 use Docker Desktop with Compose running. From the repository root, the following command mounts the working directory read-only. Use a trusted local Go image.

```powershell
$network = docker inspect (docker compose ps -q db) --format '{{range $name, $v := .NetworkSettings.Networks}}{{$name}}{{end}}'
docker run --rm --network $network --mount "type=bind,src=$PWD,dst=/src,readonly" -w /src -e TEST_DATABASE_URL=postgres://tomato:tomato_dev@db:5432/tomato?sslmode=disable golang:1.27.4-bookworm go test -race ./...
```

The race detector checks concurrent access to Go memory. The concurrent registration test checks a database invariant. They address different bugs.

## Postman lab

1. Create a local collection named Tomato Live. Set a collection variable named base to http://localhost:8080. Keep test credentials local. Use dummy data.
2. Send GET {{base}}/health and GET {{base}}/ready. Both should return 200. Visit {{base}}/docs in a browser to see the schema or import {{base}}/docs/openapi.yaml into Postman.
3. Create POST {{base}}/api/auth/register. Select No Auth and Body → raw → JSON. Use the following body with a fresh test email. Send once for 201 and again for 409.

```json
{"email":"lesson@example.org","password":"only-for-this-demo","role":"customer"}
```

4. Change role to admin. Expect 422. Try restaurant with a fresh email and add `"pickup":{"lat":12.9716,"lng":77.5946}` to the object. Try rider with another new email and no pickup.
5. POST {{base}}/api/auth/login with just the customer email and password. Remove role and pickup. Expect 200. Copy the token value privately.
6. GET {{base}}/api/auth/me. Under Authorization choose Bearer Token and paste only the token value. Postman adds the prefix. Confirm the ID matches registration. Switch to No Auth and expect 401.
7. POST {{base}}/api/eval/actors with No Auth and the JSON below. Expect one entry in each array. Use a rider token on /me to verify identity. With evaluation disabled expect 404.

```json
{"riders":1,"restaurants":1,"customers":1,"near":{"lat":12.9716,"lng":77.5946},"rider_capacity":2}
```

8. In Swagger UI, use Try it out on login, then Authorize with the token alone. Call /me. Compare the result with Postman. Clear authorization after the exercise.

## Interview questions and answers

1. **Why separate authentication from authorization?** Identity is established once. Permission depends on the action and resource.
2. **Why hash passwords?** The database only needs enough information to verify a guess. It should never contain a reusable plaintext password.
3. **What does a bcrypt salt do?** A random salt makes equal passwords produce different hashes. bcrypt stores it alongside the cost and result.
4. **Why cap password length in bytes?** Go bcrypt supports up to 72 input bytes and UTF-8 characters can span multiple bytes.
5. **Can a JWT be read?** Yes. Its signature detects modification. Keep sensitive data out of the payload.
6. **Why pin HS256?** The server decides which algorithm to accept before it trusts claims from a submitted token.
7. **What do issuer and audience protect?** They limit acceptance to tokens issued by the expected service for this API.
8. **What happens when exp passes?** Verification fails and the bearer middleware returns 401. There is no refresh endpoint yet.
9. **What is the difference between 401 and 403?** A missing or invalid identity gets 401. A valid identity lacking permission gets 403.
10. **Can a customer register as admin?** The public role allowlist rejects it. Only the trusted operator command can request admin creation in this application.
11. **Why use pointers for coordinates?** A nil pointer represents missing input. A pointer to zero is a real coordinate.
12. **What prevents two accounts for one email?** Normalization and a unique PostgreSQL constraint. A concurrent loser receives 409.
13. **What prevents a rider profile for a customer?** A composite foreign key references the matching user UUID and role, and the profile role is constrained.
14. **Why enforce capacity in SQL?** The invariant applies to every database writer even if one code path omits an application check.
15. **Why do evaluation actors have no password?** They authenticate using signed tokens. Generating hundreds of unused password hashes would waste CPU.
16. **Why use a batch and a transaction together?** The batch reduces round trips. The transaction makes all the writes succeed or fail together.
17. **Why is longitude first in SQL?** Longitude is the horizontal X coordinate. Latitude is Y.
18. **What does c.Next do?** It runs the remainder of the Gin handler chain. Abort prevents the remaining handlers from running.
19. **How can you trace errors without leaking secrets?** Match the error request_id to X-Request-ID. Keep SQL details and credentials out of public errors.
20. **Does a passing race test prove future dispatch is safe?** No. Assignment safety will also require database locking, durable jobs and explicit invariant tests.

## Before Phase 3

Study HTTP idempotency keys, unique indexes, transaction boundaries, row locks, finite-state machines, money represented as integer minor units, and signed webhook verification over the original request bytes. Practice explaining what happens if a client retries after a database commit but before receiving the HTTP response. No order or payment code is included here.
