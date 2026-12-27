# AI assistance log

## December 27, 2026 · Submission verification

The developer chose the Go, PostGIS and River stack, supplied the competition requirements, configured Railway and Google AI Studio and tested checkout in the browser. The developer chose to keep restaurant acceptance manual and paused the proposed automatic storefront workflow.

Codex assisted with design, implementation, tests, troubleshooting and documentation. It checked the public GitHub deployment and CI records, compared the deployed OpenAPI file with commit `9f52b02` and used isolated browser contexts to open the homepage, login, demo entry and Swagger. It also checked authentication failures, zero-count actor requests, signed empty webhook validation and aggregate Neon records in read-only transactions. No hosted load test was performed.

The final local check without database settings passed 29 top-level tests and skipped 48. The separate [CI run](https://github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/actions/runs/52084641881) ran the PostGIS-backed suite with the Go race detector. The local three-minute reconciliation experiment and Neon CLI launcher are outside the submitted build. Production used 30-second recovery checks during this review.

**Limitations.** One hosted tour reached assignment without a recorded delivery. A complete hosted SSE journey, live bonus behavior and an independent Gemini provider trace remain open. A history scan found the shared competition webhook test value in an early README. Private environment files are excluded from Git. Rotate any private credentials shared during troubleshooting and never include them in reports.

**Runtime AI.** Gemini can select one allowlisted read-only tool from filtered keywords. Go verifies access and uses stored facts for the answer. The simulator and private demo deliberately use local fallback. See [support design](ARCHITECTURE.md#how-support-reads-one-consistent-order).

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

## Phase 9.5 · Frontend development and integration

For the storefront revision, Codex adapted familiar food discovery patterns from the user's Zomato and Swiggy references. The built-in image generation tool produced original food cutouts for the banner and category strip. Three additional menu photos come from Unsplash, with source links in the [artwork notes](docs/phase-09-5.md#artwork-and-map-policy). Codex added the shared FoodMenu component, category and price filters, saved dishes, cart controls and local Playwright tests. A failed test exposed a duplicate redirect after registration. The fix preserved the selected neighbourhood and dish, and the repeat order reached delivery.

Codex inspected the existing Gin, River, JWT, PostGIS, support and SSE implementations and developed the UI, scoped read APIs, synthetic checkout and local browser tests. It used Playwright with synthetic local data and reviewed screenshots at desktop and phone sizes. The review led to map refitting on resize, smaller floating controls and cancellation visibility driven by the SSE status. The first browser selector and an OpenAPI method ordering issue were corrected. See the [guide and verification notes](docs/phase-09-5.md). The landing illustration is original SVG. Source links for the sample photos, map tiles and attribution are in the guide. No Gemini request, paid service, remote load test or production deployment was required.

### Phase 9.5 · Registered delivery workflow · December 26, 2026

Codex removed the guided frontend, added restaurant publication, menu pricing and checkout validation, and connected the storefront to registered kitchens and riders. It added migration 009, separated dispatch pools, limited address visibility, preserved checkout drafts and updated the API reference and walkthrough. The local Playwright suite used separate accounts, browser-supplied GPS positions and signed mock payments. It closed the test restaurant after delivery. A JSX error and an OpenAPI indentation error were fixed before rerunning checks. See [results and limitations](docs/phase-09-5.md#storefront-redesign-checks). No live payment, public deployment or paid service was used.

### Phase 9.5 · 3D storefront revision · December 27, 2026

Codex read the revised brief and inspected the existing frontend, schema, Go contracts and queue. It designed a Three.js burger with separate layers and procedural textures, modelled a pizza, fries, drink and scooter, and linked the animation to native scroll using React Three Fiber and ScrollTrigger. The mobile still is a local render of the model. The image generation tool produced nine supplementary category illustrations. See [asset credits](ASSETS.md) for photographs, rights and unverified author names.

Codex added the restaurant and menu routes, local sample catalog, filters, favourites, delivery instructions and kitchen notes. It restored an explicitly labelled private tour using the existing isolated workspaces and signed provider path. No API keys were given to the frontend. A local browser supplied test GPS coordinates. The isolated admin test provisioned and removed a temporary login.

Type checking, ESLint, builds, OpenAPI validation, Go tests and browser workflows ran locally. Visual review led to changes in lighting, cheese shape, pizza geometry, text spacing, mobile navigation, fallback and map layout. The font import, accessible search field, demo button matching and a whitespace-sensitive JSON assertion required fixes. See [verification notes](docs/phase-09-5.md#storefront-redesign-checks). No paid resource, real charge, live Gemini call, Git push or public deployment was involved.

### Phase 9.5 checkout correction

Codex reproduced RESTAURANT_NOT_FOUND with a disposable customer from the older shared practice signup. The same menu worked with a standard login. Codex added a failing integration test, allowed older password accounts to buy from published menus and used the restaurant to select payment, dispatch, surge and history behavior. No account migration was required.

Go vet and the default Go suite passed with local PostGIS. Both account types returned the same order ID on retry. Headless Edge verified cart restoration, order creation, mock payment, cancellation and history with a practice login on the rebuilt local Docker app. The test orders on that app were cancelled. No real payments or public deployment occurred.

### Phase 9.5 checkout recovery

Codex added a customer-specific retry screen and changed the cart to preserve unavailable items until the customer removes them. It wrote a mobile Playwright test that changes a real local menu, simulates losing a submission and a committed response, then follows one order through payment, dispatch, tracking and delivery. The first run reopened the kitchen before the browser finished reloading. The test now waits for the closed state. A second visual pass placed the previous total alongside the updated bill.

The isolated checkout test and the regular storefront shopping test passed in Edge. ESLint, TypeScript, Vite, Docker, Go build, vet, the default PostGIS suite and OpenAPI validation passed locally. Vite warned about the lazy 3D bundle size. The test used mock payment, simulated GPS and disabled external AI. The main local restaurant catalog remained available.
