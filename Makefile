# Set PAYMENT_WEBHOOK_SECRET in your shell. Use an isolated local service.
BASE_URL ?= http://localhost:8080
SIM = go run ./cmd/simulator --base-url $(BASE_URL)

.PHONY: smoke-test simulate load-test race-test contract-test simulate-race recovery-test audit
smoke-test:
	$(SIM) --mode smoke --lat 13.9716

simulate:
	$(SIM) --mode standard --lat 13.7716

load-test:
	$(SIM) --mode evaluation --lat 13.1716

simulate-race:
	$(SIM) --mode race --lat 13.5716

recovery-test:
	$(SIM) --mode recovery --lat 13.3716

# Never silently skip the real PostGIS assertions.
race-test contract-test audit:
	$(if $(TEST_DATABASE_URL),,$(error Set TEST_DATABASE_URL to the disposable local PostGIS database))
	$(if $(filter audit,$@),$(if $(SIM_REPORT),,$(error Set SIM_REPORT to an absolute report path)))
	go test -count=1 -v ./internal/httpapi -run "$(TEST_PATTERN)"

race-test: TEST_PATTERN = TestDispatchBarrierLifecycle|TestDispatchInboxAndAccept|TestDispatchContendedCapacity|TestConcurrentCreate|TestExpirationRaceAndSearchRound|TestCancelRaces|TestAcceptBlockedAcrossDeadline|TestPaymentAndStatusRaces
contract-test: TEST_PATTERN = TestCompetitionContract|TestLocalSupportHeader|TestTrackingLifecycle|TestTrackingAccess|TestSupportAuthorizationAndGrounding|TestPaymentVerification
audit: TEST_PATTERN = TestSimulationAudit
