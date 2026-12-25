package httpapi

import (
	"context"
	"errors"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/riverqueue/river"
)

// Use a barrier so competing operations can overlap even on a slow machine.
func raceTasks(t *testing.T, n int, run func(int) error) {
	t.Helper()
	start := make(chan struct{})
	done := make(chan error, n)
	for i := range n {
		go func() { <-start; done <- run(i) }()
	}
	close(start)
	for range n {
		if err := <-done; err != nil {
			t.Error(err)
		}
	}
}

func TestDispatchContendedCapacity(t *testing.T) {
	l := setupOrders(t)
	s := dispatchService(t, l.pool)
	ctx := t.Context()
	ids := make([]string, 50)
	for i := range ids {
		ids[i] = l.create(t)
		l.ready(t, ids[i])
	}
	l.position(t)
	l.exec(t, "UPDATE rider_locations SET last_seen_at=clock_timestamp()-interval '60 seconds' WHERE rider_id=$1", l.otherRider.ID)
	raceTasks(t, 16, func(int) error { return s.Dispatch(ctx, ids[0]) })
	l.count(t, 1, "SELECT count(*) FROM dispatch_offers")
	raceTasks(t, len(ids), func(i int) error { return s.Dispatch(ctx, ids[i]) })
	l.count(t, 2, "SELECT count(*) FROM dispatch_offers WHERE rider_id=$1 AND status='PENDING'", l.rider.ID)
	l.count(t, 48, "SELECT count(*) FROM orders WHERE dispatch_after IS NOT NULL")
	l.count(t, 48, "SELECT count(*) FROM river_job WHERE kind='dispatch_order' AND state='scheduled'")
	l.checkCounters(t)
	expect(t, l.change(ids[0], "CANCELLED", l.admin), 200)
	l.count(t, 1, "SELECT count(*) FROM dispatch_offers WHERE status='CANCELLED'")
	var next string
	if err := l.pool.QueryRow(ctx, "SELECT id FROM orders WHERE dispatch_after IS NOT NULL LIMIT 1").Scan(&next); err != nil {
		t.Fatal(err)
	}
	l.exec(t, "UPDATE orders SET dispatch_after=clock_timestamp() WHERE id=$1", next)
	if err := s.Dispatch(ctx, next); err != nil {
		t.Fatal(err)
	}
	l.pending(t, next, l.rider)
	l.checkCounters(t)
}

func TestDispatchEligibility(t *testing.T) {
	l := setupOrders(t)
	s := dispatchService(t, l.pool)
	ctx := t.Context()
	id := l.create(t)
	l.ready(t, id)
	l.position(t)
	// The nearby rider is offline. The online rider is over 5km away.
	l.exec(t, "UPDATE rider_locations SET last_seen_at=now()-interval '61 seconds' WHERE rider_id=$1", l.rider.ID)
	l.exec(t, "UPDATE rider_locations SET position=ST_Point(0.1,0,4326)::geography WHERE rider_id=$1", l.otherRider.ID)
	if err := s.Dispatch(ctx, id); err != nil {
		t.Fatal(err)
	}
	l.count(t, 0, "SELECT count(*) FROM dispatch_offers")
	l.count(t, 1, "SELECT count(*) FROM orders WHERE dispatch_backoff=1")
	l.position(t)
	l.exec(t, "UPDATE orders SET dispatch_after=NULL")
	tx, err := l.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, "SELECT id FROM riders WHERE id=$1 FOR UPDATE", l.rider.ID); err != nil {
		t.Fatal(err)
	}
	bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err = s.Dispatch(bounded, id); err != nil {
		t.Fatal(err)
	}
	l.pending(t, id, l.otherRider)
	l.checkCounters(t)
}

func TestExpirationRaceAndSearchRound(t *testing.T) {
	l := setupOrders(t)
	s := dispatchService(t, l.pool)
	ctx := t.Context()
	id := l.create(t)
	l.ready(t, id)
	offer := l.offer(t, id)
	var early *river.JobSnoozeError
	if err := s.Expire(ctx, id, offer); !errors.As(err, &early) {
		t.Fatal("early job must be rescheduled", err)
	}
	l.age(t, offer)
	if request(l.api, inbox(l.rider), "", l.rider.Token).Body.String() != `{"offers":[]}` {
		t.Fatal("stale offer visible")
	}
	var w *httptest.ResponseRecorder
	raceTasks(t, 10, func(i int) error {
		if i == 0 {
			w = l.accept(l.rider, offer)
			return nil
		}
		return s.Expire(ctx, id, offer)
	})
	expiredResponse(t, w)
	expiredResponse(t, l.accept(l.rider, offer))
	l.count(t, 1, "SELECT count(*) FROM order_events WHERE event_type='OFFER_EXPIRED' AND actor_id IS NULL")
	l.count(t, 2, "SELECT count(*) FROM river_job WHERE kind='dispatch_order'")
	l.checkCounters(t)
	if err := s.Dispatch(ctx, id); err != nil {
		t.Fatal(err)
	}
	second := l.pending(t, id, l.otherRider)
	// Both riders try their own offer for this order. Only the new one can win.
	requireOneWinner(t, parallelPosts(2, func(i int) *httptest.ResponseRecorder {
		if i == 0 {
			return l.accept(l.rider, offer)
		}
		return l.accept(l.otherRider, second)
	}))
	if err := s.Expire(ctx, id, second); err != nil {
		t.Fatal(err)
	}
	l.checkCounters(t)
	expect(t, l.change(id, "CANCELLED", l.restaurant.Token), 200)
	l.count(t, 1, "SELECT count(*) FROM assignments WHERE status='CANCELLED'")
	l.checkCounters(t)

	id = l.create(t)
	l.ready(t, id)
	offer = l.offer(t, id)
	l.age(t, offer)
	l.exec(t, "UPDATE rider_locations SET last_seen_at=now()-interval '1 hour' WHERE rider_id=$1", l.otherRider.ID)
	// Generic recovery dispatch retires the old offer before the next search.
	for range 2 {
		if err := s.Dispatch(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	l.count(t, 1, "SELECT count(*) FROM orders WHERE id=$1 AND dispatch_round=2 AND dispatch_after IS NOT NULL", id)
	l.exec(t, "UPDATE orders SET dispatch_after=NULL WHERE id=$1", id)
	if err := s.Dispatch(ctx, id); err != nil {
		t.Fatal(err)
	}
	l.pending(t, id, l.rider)
	l.checkCounters(t)
}

func TestAcceptBlockedAcrossDeadline(t *testing.T) {
	l := setupOrders(t)
	s := dispatchService(t, l.pool)
	ctx := t.Context()
	id := l.create(t)
	l.ready(t, id)
	offer := l.offer(t, id)
	tx, err := l.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, "SELECT id FROM riders WHERE id=$1 FOR UPDATE", l.rider.ID); err != nil {
		t.Fatal(err)
	}
	l.exec(t, `UPDATE dispatch_offers SET created_at=clock_timestamp()-interval '28 seconds',
 expires_at=clock_timestamp()+interval '2 seconds' WHERE id=$1`, offer)
	result := make(chan *httptest.ResponseRecorder, 1)
	go func() { result <- l.accept(l.rider, offer) }()
	// Confirm a real lock waiter before waiting for the database deadline.
	blocked := false
	for range 300 {
		var waiting, late bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity
   WHERE pg_backend_pid()=ANY(pg_blocking_pids(pid))),clock_timestamp()>=expires_at
   FROM dispatch_offers WHERE id=$1`, offer).Scan(&waiting, &late)
		if err != nil {
			t.Fatal(err)
		}
		if late {
			break
		}
		blocked = blocked || waiting
		time.Sleep(10 * time.Millisecond)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	expiredResponse(t, <-result)
	if !blocked {
		t.Fatal("did not observe a waiting transaction before deadline")
	}
	if err = s.Expire(ctx, id, offer); err != nil {
		t.Fatal(err)
	}
	l.count(t, 0, "SELECT count(*) FROM assignments")
	l.count(t, 1, "SELECT count(*) FROM dispatch_offers WHERE status='EXPIRED'")
	l.checkCounters(t)
}

func TestCancelRaces(t *testing.T) {
	l := setupOrders(t)
	s := dispatchService(t, l.pool)
	ctx := t.Context()
	for _, accept := range []bool{false, true} {
		id := l.create(t)
		l.ready(t, id)
		var offer string
		if accept {
			offer = l.offer(t, id)
		}
		var cancel, accepted *httptest.ResponseRecorder
		raceTasks(t, 2, func(i int) error {
			if i == 0 {
				cancel = l.change(id, "CANCELLED", l.admin)
				return nil
			}
			if accept {
				accepted = l.accept(l.rider, offer)
				return nil
			}
			return s.Dispatch(ctx, id)
		})
		expect(t, cancel, 200)
		if accept && accepted.Code != 200 {
			expect(t, accepted, 409)
		}
		if err := s.Dispatch(ctx, id); err != nil {
			t.Fatal(err)
		}
		l.count(t, 1, "SELECT count(*) FROM orders WHERE id=$1 AND status='CANCELLED' AND payment_status='REFUND_REQUIRED' AND rider_id IS NULL", id)
		l.count(t, 0, "SELECT count(*) FROM dispatch_offers WHERE status='PENDING'")
		l.count(t, 0, "SELECT count(*) FROM assignments WHERE status='ACTIVE'")
		l.checkCounters(t)
	}
}

func waitFor(t *testing.T, l *orderLab, sql string, args ...any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 18*time.Second)
	defer cancel()
	for ctx.Err() == nil {
		var ready bool
		if err := l.pool.QueryRow(ctx, sql, args...).Scan(&ready); err != nil {
			t.Fatal(err)
		}
		if ready {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("timed out", sql)
}

func TestRiverScheduledRetryAndExpiry(t *testing.T) {
	l := setupOrders(t)
	l.position(t)
	l.exec(t, "UPDATE rider_locations SET last_seen_at=now()-interval '1 hour'")
	startWorker(t, l.pool)
	id := l.create(t)
	l.ready(t, id)
	waitFor(t, l, "SELECT dispatch_after IS NOT NULL FROM orders WHERE id=$1", id)
	l.position(t)
	waitFor(t, l, "SELECT EXISTS(SELECT 1 FROM dispatch_offers WHERE status='PENDING' AND rider_id=$1)", l.rider.ID)
	first := l.pending(t, id, l.rider)
	// Move the durable job and deadline together. No timer goroutine is involved.
	l.age(t, first)
	l.exec(t, "UPDATE river_job SET scheduled_at=now() WHERE kind='expire_offer' AND args->>'offer_id'=$1", first)
	waitFor(t, l, "SELECT EXISTS(SELECT 1 FROM dispatch_offers WHERE status='PENDING' AND rider_id=$1)", l.otherRider.ID)
	waitFor(t, l, "SELECT state='completed' FROM river_job WHERE kind='expire_offer' AND args->>'offer_id'=$1", first)
	expiredResponse(t, l.accept(l.rider, first))
	l.checkCounters(t)
}

func TestRiverRecovery(t *testing.T) {
	l := setupOrders(t)
	l.position(t)
	ctx := t.Context()
	id := l.create(t)
	l.ready(t, id)
	worker := startWorker(t, l.pool)
	waitFor(t, l, "SELECT EXISTS(SELECT 1 FROM dispatch_offers WHERE status='PENDING' AND rider_id=$1)", l.rider.ID)
	offer := l.pending(t, id, l.rider)
	if err := worker.Client.Stop(ctx); err != nil {
		t.Fatal(err)
	}
	l.age(t, offer)
	other := l.create(t)
	l.ready(t, other)
	stranded := l.create(t)
	l.ready(t, stranded)
	l.exec(t, "DELETE FROM river_job WHERE kind='dispatch_order' AND args->>'order_id'=$1", stranded)
	l.exec(t, "UPDATE orders SET updated_at=now()-interval '1 minute' WHERE id=$1", stranded)
	l.pool.Reset()
	startWorker(t, l.pool)
	// Three pending rows can briefly include the old offer before recovery
	// expires it. Wait for the replacement as well as the other two orders.
	waitFor(t, l, `SELECT
		(SELECT count(*)=3 FROM dispatch_offers WHERE status='PENDING')
		AND EXISTS (SELECT 1 FROM dispatch_offers WHERE id=$1 AND status='EXPIRED')
		AND EXISTS (SELECT 1 FROM dispatch_offers WHERE order_id=$2 AND rider_id=$3 AND status='PENDING')`,
		offer, id, l.otherRider.ID)
	l.pending(t, id, l.otherRider)
	l.checkCounters(t)
	// Drop a connection belonging only to this test and reconnect with workers running.
	conn, err := l.pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	pid := conn.Conn().PgConn().PID()
	var killed bool
	err = l.pool.QueryRow(ctx, "SELECT pg_terminate_backend($1,2000)", pid).Scan(&killed)
	pingErr := conn.Ping(ctx)
	conn.Release()
	if err != nil || !killed || pingErr == nil {
		t.Fatal("connection loss not observed", err)
	}
	l.pool.Reset()
	last := l.create(t)
	l.ready(t, last)
	waitFor(t, l, "SELECT EXISTS(SELECT 1 FROM dispatch_offers WHERE order_id=$1 AND status='PENDING')", last)
	l.checkCounters(t)
}
