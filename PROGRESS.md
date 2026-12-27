# Project progress

## Submission snapshot · December 27, 2026

The checklists below record earlier phase results. This snapshot supersedes the historical hosting tasks. Railway replaced Render for the submitted service.

- [x] [Public application](https://tomato-live-production-8f855b41.up.railway.app/), [Swagger](https://tomato-live-production-8f855b41.up.railway.app/docs) and private browser checks for the landing page, login and demo entry.
- [x] Public main commit `9f52b02` matched the successful GitHub production deployment and the hosted OpenAPI schema during verification.
- [x] Neon PostGIS 3.5.7, nine application migrations, River migrations and recent reconciliation jobs confirmed.
- [x] Zero-count evaluator request, unauthorized access rejection and payment signature checks. [Detailed evidence](README.md#feature-status-and-evidence).
- [ ] Verify repository creation against the official brief unlock timestamp.
- [ ] Run an isolated hosted evaluator journey through delivery, duplicate submission, payment replay, rider movement and SSE reconnect.
- [ ] Independently confirm authenticated Gemini selection, hosted batching, surge and per-rider throttling.
- [ ] Verify a complete hosted private tour. Monitor both providers' free quotas during judging.

## Phase 1 · December 23, 2026

- [x] Public GitHub repository confirmed. Created 2026-12-21 11:45:48 UTC.
- [ ] Compare creation timestamp with competition unlock time when available.
- [x] Go build, unit tests, vet and formatting checks passed on Windows.
- [x] Docker image built and Compose started locally.
- [x] HTTP 200 for health and readiness with PostGIS 3.5.
- [x] Database outage produced 200 liveness and 503 readiness. Readiness recovered to 200 after restarting only the database.
- [x] API restart logged shutdown and left one migration record. In-flight request draining has not been stress tested.
- [x] CI workflow, Render Free Blueprint, lesson and free deployment instructions prepared.
- [x] [GitHub Actions run 51388684212](https://github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/actions/runs/51388684212) passed for 7106f6b, including Linux race tests and Compose recovery.
- [ ] Verify automatic deployment from main after connecting Render.
- [ ] Connect free Neon and Render accounts, verify remaining quotas, configure evaluator secrets and test public HTTPS.
- [x] Phase 2 approved on December 24, 2026.

## Phase 2 · December 24, 2026

- [x] Identity migration, bcrypt signup and login, signed one-hour tokens and /api/auth/me.
- [x] Verified role and owner checks on a test-only route. Apply to protected resources as they are added.
- [x] Evaluation hook verified with 100 riders, 10 restaurants and 200 customers. Verified all 310 JWTs, locations, heartbeat, capacities and rollback.
- [x] Six concurrent signups returned one 201 and five 409s. Database checks rejected invalid counters, capacity overflow and mismatched roles.
- [x] go fmt, vet, test and build completed. Windows tests used real local PostGIS. Linux Docker go test -race ./... passed.
- [x] Live HTTP smoke checks for registration, login, /me, all three actor roles, readiness, recovery and docs assets. Redocly minimal OpenAPI lint passed.
- [x] Admin creation function and login exercised in an isolated database schema. CLI compiled. Interactive prompt, Swagger browser interaction and Postman exercises remain manual checks.
- [ ] Verify the hosted API on Render and Neon. See [GitHub Actions](https://github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/actions/workflows/ci.yml) for CI results by commit.
- [x] Phase 2 CI passed on [9be364b](https://github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/actions/runs/51420380432). Phase 3 approved.

## Phase 3 · December 24, 2026

- [x] M2 implemented locally. Customer creation of orders, durable retries, participant reads, authorized transitions, cancellation and append-only history.
- [x] M6 implemented locally. Signed raw payment bytes, configurable freshness, amount validation, replay protection and independent restaurant acceptance.
- [x] Local PostGIS verified one order, one receipt and one initial event for 100 concurrent requests. Distinct customers could reuse a key. Failed writes released their keys.
- [x] Matrix tests covered 144 combinations of participant role, previous and requested status, plus unpaid and unassigned checks. A forced callback failure rolled back READY and its event.
- [x] Thirty duplicate payment requests produced one success. Twenty competing acceptances produced one success. Payment versus cancellation trials ended consistently. The targeted concurrency tests passed three consecutive runs.
- [x] go fmt, go vet, go test, go build, Linux Docker go test -race and Redocly minimal lint passed. Compose applied three migrations and returned ready.
- [x] Tested the Go signer and PowerShell lab on localhost. After an API restart, the original 201 body matched byte for byte, GET retained READY and a replay returned 409. Paid cancellation returned REFUND_REQUIRED.
- [ ] Phase 3 remote CI, cloud deployment and manual Postman or interactive Swagger testing remain unverified.
- [x] Phase 4 approved.

## Phase 4 · December 24, 2026

- [x] M3 implemented locally. The rider-only POST endpoint verifies ownership and performs one conditional PostGIS UPSERT. The existing migration 002 provides all required fields and the GiST index.
- [x] Internal search covers distance in metres, a configurable radius and limit, tie-breaking, prior exclusions, free capacity and a strict heartbeat age below 60 seconds. An assigned-order snapshot is available internally.
- [x] Controlled 59/60/61-second boundaries, reactivation, 40 concurrent updates, missing location, input errors, access control and Phase 1–3 regressions passed.
- [x] Go formatting, vet, tests, build, Linux Docker race tests, offline OpenAPI validation and local Compose smoke checks passed.
- [x] Corrected benchmark run. 100 riders, 500 successful updates, zero failures, 20.00/s over 25 seconds, mean 99.68 ms, P95 165.81 ms. Verified 100 latest rows and 100 final coordinate pairs.
- [x] EXPLAIN ANALYZE on 10,000 synthetic stationary points used GiST at 5 km and a different plan at 100 km. See [the full results](docs/phase-04.md).
- [ ] Hosted performance, 1,000 and 10,000 moving riders, remote CI and manual Postman/Swagger interaction remain unverified.
- [x] Phase 5 approved.

## Phase 5 · December 24, 2026

- [x] M4 local implementation with River v0.51.3, transactional READY, 30-second offers, acceptance, expiration, retry and reconciliation.
- [x] Application migration 004 and River migrations applied. One pending offer per order, unique assignment and database capacity checks.
- [x] Own-rider inbox and acceptance contracts at /docs. Redocly lint and served YAML verified.
- [x] Tested 100 simultaneous accepts, 50 competing orders, cross-rider attempts, late acceptance blocked on a lock, cancellation, delivery, duplicate jobs, worker restart and database recovery.
- [x] Go formatting, vet, build, uncached tests, Linux race detection and Docker build passed locally after a validation fixture fix.
- [x] Final 120.02-second local run delivered all 300 orders with 100 riders. Mean 93.92 ms, p95 368.51 ms, peak load 2, zero failed requests, duplicate assignments or capacity violations. [Method and limits](docs/phase-05.md#workload-measurements).
- [x] Local Docker delivery, restart over a real offer deadline, database outage and graceful API shutdown checked.
- [ ] Remote CI, hosted deployment, live provider performance and manual Postman verification remain open.
- [x] Phase 6 approved.

## Phase 6 · December 25, 2026

- [x] M5 implemented locally. Authenticated GET /api/orders/:id/track supports owner and admin access, all nine event types, snapshots, heartbeats, token expiry and cleanup.
- [x] Migration 005, shared PostgreSQL listener, bounded subscriber signals, two concurrent tracking reads on the default pool, stale detection and configurable PostGIS ETA.
- [x] Verified authorization, rollback, listener loss, reconnection, offline recovery, multiple devices, stream isolation and blocked-client behavior over local HTTP and PostgreSQL.
- [x] Go format, vet, uncached tests, build, Linux race tests, OpenAPI lint, Docker build and the curl walkthrough passed.
- [x] Isolated 60-second run with 100 streams delivered 1,200 of 1,200 location updates. Mean 229.34 ms and p95 276.38 ms. No unexpected disconnects or remaining subscriptions.
- [x] Dispatch regression delivered 300 orders with no failed requests, duplicate assignments or capacity violations. Mean 82.35 ms, p95 404.44 ms.
- [ ] A benchmark during other checks missed the one-second p95 target at 1,082.06 ms. See [all three measurements](docs/phase-06.md#tracking-benchmark). Hosted performance, remote CI and manual Postman use remain unverified.
- [x] Phase 7 approved.

## Phase 7 · December 25, 2026

- [x] Implemented M7 locally. POST /api/support/ask checks ownership before selection and reloads committed evidence afterward. GET /api/admin/delays provides filtered, paginated evidence without calling an external service.
- [x] Four read-only tools, shared Phase 6 ETA, configurable delay windows, bounded Gemini selection, local fallback and safe diagnostic fields. No new migration.
- [x] Local SDK tests covered quota errors, invalid responses, multiple calls, timeout and fabricated text. Real PostGIS tests covered lifecycle, access control, tool argument tampering, delay categories and changes during selection.
- [x] Docker build, /health, /ready, /docs and Redocly minimal lint passed. The local PowerShell walkthrough exercised all four tools using fallback with a blank key.
- [x] The existing 300-order regression had zero failures, duplicates or capacity violations. The 100-stream regression delivered 1,200 of 1,200 updates with p95 of 356.73 ms. See [Phase 7 measurements](docs/phase-07.md#local-measurements-on-december-25-2026).
- [x] The first Linux run caught a premature recovery assertion. Strengthened the test to require expiration and replacement. Three focused reruns passed.
- [x] Final Go format, vet, uncached tests with PostGIS, build and full Linux race rerun passed. Both unauthenticated support and admin requests returned 401. The opt-in location regression passed with 500 writes, 100 correct final positions and a spatial index scan on the 5 km search.
- [ ] Verify live Gemini with an eligible unbilled key. No key available. Render, Neon, remote CI and manual Postman use remain unverified.
- [x] Phase 8 approved.

## Phase 8 · December 25, 2026

- [x] G1 extended. Real PostgreSQL, PostGIS and River tests cover competing creation, payment, dispatch, acceptance, cancellation, expiry and slot release.
- [x] G2 implemented. Standalone HTTP and SSE simulator with five modes, configurable movement, bounded concurrency, fixed generation window, drain, console and JSON output.
- [x] Local contract checks for all 11 required endpoints, fallback-only support, OpenAPI 0.8.0, Docker builds, native Go format, vet, uncached tests and build, full Linux race run including a loopback simulator smoke test.
- [x] Smoke, standard, evaluation, contention and recovery scenarios completed. Evaluation created 300 orders in 120 seconds, delivered 254 during generation and 46 during drain. All 200 standard orders also completed.
- [x] All six local report audits passed after correcting the audit query. No duplicate assignments, negative counters, capacity violations, accepted expired offers or unpaid assignments were found. The evaluation database offer p95 was 77.57 ms. Live ping to SSE p95 was 11.17 ms for 173 matched frames.
- [x] [Full results](docs/phase-08.md#local-results--december-25-2026) include the original smoke measurement issue, rerun, deliberate contention, environment and interpretation limits.
- [x] Earlier opt-in regressions also passed. All 300 dispatches, 500 location writes and 1,200 expected tracking frames succeeded. Tracking p95 was 346.82 ms with zero subscriptions remaining.
- [ ] Hosting, remote CI and live Gemini remain unverified. No remote load testing authorized.
- [x] Phase 9 approved.

## Phase 9 · December 25, 2026
- [x] Token buckets, bounded registry, trusted proxy settings and independent switches
- [x] Geographic pressure, River retry priorities and admin statistics
- [x] Two-order plans, rider route endpoint, tracking and support ETA
- [x] [Local demonstration and interview guide](docs/phase-09.md)
- [x] Local Docker build, PostGIS tests, Linux race detector, OpenAPI lint and seven migrations verified
- [x] All 300 orders delivered, 111 routes closed, six database audits passed. Tracking p95 increased to 17.40 ms.

## Phase 9.5 · 3D storefront and delivery integration
- [x] Serve the React storefront and role dashboards through Gin with Swagger, JSON errors and SSE intact.
- [x] Keep ordinary registration, restaurant-owned menus and device location sharing separate from the bounded [private tour](docs/phase-09-5.md#private-live-demo).
- [x] Render original WebGL burger layers, pizza, fries, drink and branded scooter. Verify reverse scroll, native skip, reduced motion and no-WebGL fallback.
- [x] Add restaurant discovery, diet, time and price filters, favourites, recent kitchens, detailed menus, dish customisation and a separate bag and checkout.
- [x] Publish twelve labelled sample restaurants through local APIs. Confirm repeated setup preserves their IDs.
- [x] Complete two visual passes in Edge at seven target widths. Document [performance](docs/phase-09-5.md#visual-refinement-and-performance) and [assets](ASSETS.md).
- [x] Apply migration 009, validate server-side prices and separate registered users from evaluator dispatch.
- [x] Keep cart contents, delivery pin, address and checkout retry key through reload.
- [x] Restore public menu checkout for older customer logins and verify payment, dispatch and order history use the restaurant's pool.
- [x] [Recover interrupted checkout](docs/phase-09-5.md#checkout-recovery), retain the bag across closure, review price changes and require explicit removal of missing dishes. Verified a single delivery across request and response loss.
- [x] Verify checkout, kitchen actions, asynchronous dispatch, rider delivery, tracking, support, cancellation, history and admin access with separate accounts.
- [x] Capture [desktop and mobile screenshots](docs/phase-09-5.md#screen-gallery) and document [local verification and remaining checks](docs/phase-09-5.md#storefront-redesign-checks).
- [ ] Obtain approval before Phase 10

## Upcoming phases
- [ ] 10. Final deployment checks and walkthrough

Evaluation actors, signed mock payments, rider pings, offers, assignments, live tracking, grounded fallback and operational delay reports are available locally. Actual refunds are outside the mock payment contract. See [architecture](ARCHITECTURE.md).
