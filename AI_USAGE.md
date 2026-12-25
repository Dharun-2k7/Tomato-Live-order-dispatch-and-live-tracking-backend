# AI assistance log

## December 23, 2026 · Phase 1

The learner specified the architecture, ₹0 budget, evaluation contract and approval boundary. Codex drafted the Go application, tests, embedded migration, Docker and Render configuration, CI workflow, operating instructions and learning notes. Codex consulted provider documentation for limits and deployment settings.

Codex ran Go checks and exercised the Docker API with a real local PostGIS instance. Initial sandbox restrictions blocked module downloads, build cache and Docker access. Approved retries succeeded. The outage and restart results are in PROGRESS.md. Cloud accounts and public deployment have not been verified.

Codex published 7106f6b and verified that GitHub Actions run 51388684212 passed, including the race detector and Compose recovery checks. No hosted database or Render service was created.

Learner review pending. Trace GET /ready, reproduce the outage and explain why migrations are transactional before starting authentication. No independent learner implementation or review is claimed.

## December 24, 2026 · Phase 2

The learner supplied the role, authentication, evaluation, documentation, cost and test requirements. Codex reviewed Phase 1, explained the design and authored the migration, account and JWT code, middleware, actor seeding, test admin CLI, Swagger documentation, configuration, workflow changes, tests and walkthrough. Codex consulted the Go JWT and bcrypt package references. Key decisions include shared user/profile UUIDs, default rider capacity two, one-hour JWTs, a 1,000-per-role request ceiling and token-only evaluation identities.

Codex generated a random local signing secret in ignored .env and enabled local evaluation. No cloud credentials were supplied. Live checks created a local customer plus three example actors. Automated integration runs used disposable schemas. An initial invalid-password fixture accidentally changed the JSON key. Codex corrected the fixture, reran the tests and confirmed 401 for invalid credentials. An unsupported validator flag was removed and the specification was refined until minimal lint passed without warnings.

Go formatting, vet, tests, build, local PostGIS constraints, Linux race detection, Docker HTTP checks and recovery passed. See PROGRESS.md for outstanding checks. No hosted deployment or Phase 3 implementation was attempted. Learner review is pending. Practice the request trace, explain the concurrency test and reproduce the exercises in docs/phase-02.md.

## December 24, 2026 · Phase 3

The learner supplied the order lifecycle, payment protocol, concurrency requirements and phase boundary. Codex inspected Phases 1 and 2, explained the design, and drafted the SQL, Go code, tests, payment utility, OpenAPI entries, configuration and documentation. Reference checks used the Go HMAC documentation and PostgreSQL 17 documentation on locking and isolation. No new Go dependencies or paid services were added.

Codex used a deferred order foreign key to reserve each idempotency key first, stored the original response as JSON, used one order row lock for payments and cancellation, and marked paid cancellation REFUND_REQUIRED. Late payments for cancelled orders receive 409. Dispatch integration is a transactional callback with no worker attached. The only test assignment is an isolated SQL fixture linking an existing test rider.

PowerShell's local execution policy blocked a proposed .ps1 signer. Codex replaced it with a Go command and tested signed requests without changing the policy. The local evaluation setting is in ignored .env. The literal evaluation secret was removed from the current README, but earlier commits still contain it. It must never be reused for real payments.

Verified locally with Go checks, isolated PostgreSQL and PostGIS tests, Linux race detection, offline OpenAPI lint, a Docker build and live API restarts. The live demos left two cancelled sample orders and test accounts in the local database. Automated tests remove their own schemas. Phase 3 has no verified remote deployment or remote CI result. Learner review and Phase 4 approval remain pending.

## December 24, 2026 · Phase 4

The learner specified the rider-only ping contract, offline boundary, search, benchmark, architecture and phase limits. Codex reviewed the existing schema, authorization and actor seeding, explained the design, and implemented location writes, internal search and tracking snapshots, tests, measurements, OpenAPI and the learning guide. The existing Phase 2 geography table and index were reused. No migration, new service or Go dependency was added. Reference checks used the PostGIS ST_DWithin and ST_Distance documentation and PostgreSQL timestamp semantics.

Codex used database statement time for ordering, a strict 60-second freshness cutoff, a default 5 km radius and ten candidates, with rider UUID as the distance tie-breaker. It ran real database tests in disposable schemas, a local HTTP benchmark, two EXPLAIN ANALYZE queries, Go checks and the Linux race detector. The first benchmark failed its final-coordinate assertion after comparing rounded JSON to unrounded floating-point arithmetic. The corrected test verifies both coordinates per UUID at transmitted precision. Only the corrected results appear in PROGRESS.md.

The live Compose walkthrough created two riders, one restaurant and one customer in the local database. It verified accepted pings, role and owner failures, input errors and a single final position. No hosted test, manual Postman session, Phase 5 worker or assignment implementation was attempted. Learner review and Phase 5 approval remain pending.

## December 24, 2026 · Phase 5

The user approved asynchronous dispatch only, with the same free hosting constraints. Codex inspected the order hook, authentication, location search and schema, checked River documentation and installed APIs, then added migrations, workers, rider endpoints, tests, configuration and the [Phase 5 lesson](docs/phase-05.md). No external AI runtime, paid infrastructure or tracking features were added.

Design choices include one assignment per order for this lifecycle, an order-first lock sequence, reserved capacity during a 30-second offer, a database wall-clock acceptance decision, three workers by default and bounded scheduled retries with periodic recovery. Tests use isolated PostgreSQL schemas. The old direct rider assignment fixtures now exercise acceptance.

Native and Linux runs initially failed a validation fixture that passed a nil pool and ignored route setup errors. Codex corrected the harness, made location freshness evaluation follow the lock, reran the full suites and checked the served YAML as text after a PowerShell byte-array comparison failed. Local Go, Linux race, Docker, PostGIS, restart, outage and OpenAPI checks passed. Two 120-second workloads completed 300 deliveries each. The final run measured mean 93.92 ms and p95 368.51 ms using in-process Gin requests. No hosted throughput inference is warranted.

The live Docker demos left local evaluation identities, a delivered order and a cancelled order. The database tests remove their temporary schemas. Remote CI, Render, Neon, manual Postman use and learner review remain unverified. Phase 6 requires approval.

## December 25, 2026 · Phase 6

The user approved live tracking only. Codex reviewed the JWT middleware, order and assignment transactions, PostGIS location writes, River startup and database pool. It implemented the tracking endpoint, SQL notification triggers, shared listener, bounded Go subscription manager, dynamic ETA and offline handling. The [Phase 6 lesson](docs/phase-06.md) includes the implementation map, curl and Postman walkthroughs, benchmark method and 20 interview questions.

Codex selected a configurable 120-second pickup allowance, 512 streams per process and no observed-speed smoothing. An initial benchmark showed the shared pool reaching five connections, so tracking was limited to two simultaneous reads on that pool. The listener uses a separate direct connection. No support model, frontend, batching or paid service was added.

The first integration run could not reach the stopped local database. Starting Docker Desktop and Compose restored access. A schema lint warning was resolved by moving the payload schema inline. The full Go and Linux race suites, Docker build, Redocly lint and a live local curl delivery passed. The demo left evaluation actors and one delivered order in the local volume.

All 1,200 location frames arrived on both final-code runs. During concurrent build and test activity p95 reached 1,082.06 ms, failing the target. The isolated rerun measured 276.38 ms p95, with zero subscriptions remaining and a whole-process goroutine count of 37 before and 38 after. The 300-order dispatch regression measured 404.44 ms p95 and zero duplicate assignments or capacity violations. These are local observations. Public deployment, remote CI and manual Postman interaction remain unverified. Phase 7 awaits approval.

## December 25, 2026 · Phase 7

The user requested grounded support and operational delay classification. Codex reviewed authentication, payment, dispatch, location freshness and the Phase 6 snapshot. It added the two routes, four allowlisted tools, deterministic rendering, threshold configuration, shared journey calculations, tests, OpenAPI examples and the [Phase 7 lesson](docs/phase-07.md).

Codex checked Google's model, pricing and SDK documentation. It chose one Gemini 3.5 Flash-Lite tool selection at most, two concurrent calls per process and a local fallback. Only a filtered question and tool instructions are sent when a provider is enabled. The default operational windows are 20 minutes for each restaurant stage, two minutes for search, ten minutes for pickup and 45 minutes for transit. These are project assumptions. There is no promised delivery deadline in the database.

An injected selector and the official SDK pointed at a local HTTP test server exercised failure, false model prose and hostile argument handling. No Gemini key was available. The opt-in live test skipped. No live Gemini quota, billing or paid hosting was used. The Docker walkthrough created a synthetic customer, restaurant and cancelled mock order in the local volume. All four answers used fallback. Database integration tests use disposable schemas.

The first Linux race suite failed TestRiverRecovery while waiting for a replacement. A row count could include the original pending offer. Codex tightened the test to verify expiry and replacement in the same observation, leaving the worker unchanged. Three focused reruns passed. The dispatch and tracking regressions recorded zero duplicate assignments and all 1,200 SSE updates. The hosted service, live provider and manual Postman steps remain unverified. Phase 8 is pending approval.

Final formatting, vet, uncached Go tests with PostGIS, build and the full Linux Docker race rerun passed. All 500 location writes and the query-plan checks passed. Redocly validated the OpenAPI document. Local /health, /ready, /docs and /docs/openapi.yaml returned HTTP 200. Both new routes returned 401 without a JWT.

## December 25, 2026 · Phase 8

The user requested the standalone simulator, contract verification, dispatch races and local measurements. Codex reviewed the existing phase tests, payment signing, actor generation, authorization, tracking frames, support selector and database constraints. It implemented cmd/simulator, extended the integration suite, added a separate read-only audit and wrote the [Phase 8 guide](docs/phase-08.md).

The actor JSON deliberately omits pickup coordinates. Codex added an evaluation-only, restaurant-authenticated lookup to allow accurate movement without changing that JSON contract. It also added an optional request-local fallback header to avoid model calls and tested that the selector was never invoked. Dispatch deadlines, silence thresholds, database schema and assignment logic stayed unchanged. Default client movement is accelerated to 54 km/h. The standard 200-order window is 60 seconds. HTTP concurrency defaults to 32, with separately bounded SSE readers.

Codex ran a separate local Compose project named tomato8 on ports 18080 and 15432 with AI disabled. Five modes produced six retained local reports including the first smoke run. The first smoke p95 was 4,010.82 ms because the initial stored point was being timed as a new ping. Codex separated that baseline, added a regression test and measured 9.13 ms on the repeat. The first audit failed on a missing GROUP BY timestamp. After the SQL fix all six reports passed. The evaluation workload created 300 orders during the fixed 120 seconds and confirmed 254 deliveries inside that window plus 46 during drain.

Native Go verification, Docker builds, OpenAPI lint and Linux race detection including a live loopback smoke client passed. GNU Make was unavailable on the Windows host. Codex dry-ran the Make recipes in a Linux container and used native Go commands and compiled simulator binaries for verification. No remote load testing, external Gemini requests, paid resources, deployment or Phase 9 work was performed. Local reports and executable files are excluded from version control.

The previous opt-in dispatch, location, query plan and tracking checks were also rerun. All 300 dispatches, 500 position writes and 1,200 synchronized tracking updates succeeded. The 100-stream p95 was 346.82 ms, with zero subscriptions after teardown. The local database volume and six ignored reports retain the demonstration evidence.

## Phase 9 · December 25, 2026

Codex assisted with the three bonus designs, Go middleware, SQL migrations, priority and route calculations, simulator, regression and database checks, OpenAPI and learning guide. It used the existing Go, Gin, River, PostGIS and Docker environment and added golang.org/x/time/rate. The [verification notes](docs/phase-09.md#verification-notes) document failed attempts and measured local results. Benchmarks use synthetic actors and deterministic support fallback. No live AI key, paid infrastructure or remote load test was used. Review thresholds, proxy trust, ETA assumptions and shared-host trade-offs before deployment.
