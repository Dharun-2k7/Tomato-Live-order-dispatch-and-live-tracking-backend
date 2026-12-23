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
