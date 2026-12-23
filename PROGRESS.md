# Project progress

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
- [ ] Obtain Phase 3 approval.

## Upcoming phases
- [ ] 3. M2 and M6 orders, idempotency, transitions and signed payments
- [ ] 4. M3 rider locations and offline detection
- [ ] 5. M4 River dispatch, expiry, recovery, capacity and race tests
- [ ] 6. M5 SSE, snapshots, heartbeats and ETA
- [ ] 7. M7 Gemini tool calls, grounded fallback and operational classifications
- [ ] 8. Complete mandatory contract checks including /docs, integration tests and simulator
- [ ] 9. Bonus batching, surge and rate limiting
- [ ] 10. Final deployment checks and walkthrough

The only evaluation hook currently available is POST /api/eval/actors when enabled. See ARCHITECTURE.md for pending contracts.
