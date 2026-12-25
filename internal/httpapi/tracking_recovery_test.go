package httpapi

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestTrackingOfflineAndListenerRecovery(t *testing.T) {
	l := setupOrders(t)
	id := l.create(t)
	l.ready(t, id)
	l.assign(t, id)
	// Start with an almost-stale row. No more writes until the offline event.
	l.exec(t, "UPDATE rider_locations SET last_seen_at=clock_timestamp()-interval '56 seconds' WHERE rider_id=$1", l.rider.ID)
	srv, g := trackingServer(t, l.pool)
	s := openStream(t, srv, id, l.customer.Token)
	first := s.next(t, "snapshot")
	if first.Stale || first.ETASeconds == nil {
		t.Fatal(first)
	}
	stale := s.next(t, "rider_offline")
	if stale.Location == nil || stale.UpdatedAt == nil || stale.ServerTime.Sub(*stale.UpdatedAt) < time.Minute || !stale.Stale || stale.ETASeconds != nil {
		t.Fatal(stale)
	}
	s.next(t, "eta_updated")
	expect(t, request(l.api, locationPath(l.rider.ID), `{"lat":0.01,"lng":0}`, l.rider.Token), 200)
	if fresh := s.next(t, "rider_online"); fresh.Stale || fresh.ETASeconds == nil {
		t.Fatal(fresh)
	}
	s.next(t, "location_updated")
	s.next(t, "eta_updated")
	// Terminate only this test gateway's dedicated connection. Change state in the gap.
	pid := g.ListenerPID()
	var killed bool
	if err := l.pool.QueryRow(t.Context(), "SELECT pg_terminate_backend($1,2000)", pid).Scan(&killed); err != nil || !killed {
		t.Fatal("listener disconnect", err)
	}
	eventually(t, func() bool { return g.ListenerPID() == 0 })
	expect(t, request(l.api, locationPath(l.rider.ID), `{"lat":0.02,"lng":0}`, l.rider.Token), 200)
	refreshed := s.next(t, "snapshot")
	if refreshed.Location == nil || refreshed.Location.Lat != 0.02 || pid == g.ListenerPID() {
		t.Fatal("recovery missed ping", refreshed)
	}
	s.next(t, "location_updated")
	s.next(t, "eta_updated")
	expect(t, request(l.api, locationPath(l.rider.ID), `{"lat":0.03,"lng":0}`, l.rider.Token), 200)
	s.next(t, "location_updated")
	l.checkCounters(t)
}

func TestTrackingDevicesAndIsolation(t *testing.T) {
	l := setupOrders(t)
	a := l.create(t)
	l.ready(t, a)
	l.assign(t, a)
	l.customer, l.otherCustomer = l.otherCustomer, l.customer
	b := l.create(t)
	l.ready(t, b)
	l.exec(t, "UPDATE rider_locations SET position=ST_Point(0.02,0,4326)::geography WHERE rider_id=$1", l.rider.ID)
	if err := dispatchService(t, l.pool).Dispatch(t.Context(), b); err != nil {
		t.Fatal(err)
	}
	expect(t, l.accept(l.otherRider, l.pending(t, b, l.otherRider)), 200)
	srv, g := trackingServer(t, l.pool)
	s1 := openStream(t, srv, a, l.otherCustomer.Token)
	s2 := openStream(t, srv, a, l.otherCustomer.Token)
	other := openStream(t, srv, b, l.customer.Token)
	for _, s := range []*streamReader{s1, s2, other} {
		s.next(t, "snapshot")
	}
	if g.Count() != 3 {
		t.Fatal("expected three live devices")
	}
	ctx := t.Context()
	tx, err := l.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, "UPDATE rider_locations SET position=ST_Point(2,2,4326)::geography,last_seen_at=clock_timestamp() WHERE rider_id=$1", l.rider.ID); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	// The next committed event is the barrier for the rollback check.
	expect(t, request(l.api, locationPath(l.rider.ID), `{"lat":0.04,"lng":0}`, l.rider.Token), 200)
	for _, s := range []*streamReader{s1, s2} {
		got := s.next(t, "location_updated")
		if got.Location == nil || got.Location.Lat != 0.04 || *got.RiderID != l.rider.ID {
			t.Fatal(got)
		}
	}
	s1.body.Close()
	s2.body.Close()
	eventually(t, func() bool { return g.Count() == 1 })
	expect(t, request(l.api, locationPath(l.otherRider.ID), `{"lat":0.03,"lng":0}`, l.otherRider.Token), 200)
	got := other.next(t, "location_updated")
	if got.Location == nil || got.Location.Lat != 0.03 || *got.RiderID != l.otherRider.ID {
		t.Fatal(got)
	}
	other.body.Close()
	eventually(t, func() bool { return g.Count() == 0 })
	expect(t, request(l.api, locationPath(l.otherRider.ID), `{"lat":0.05,"lng":0}`, l.otherRider.Token), 200)
	again := openStream(t, srv, b, l.customer.Token)
	if point := again.next(t, "snapshot").Location; point == nil || point.Lat != 0.05 {
		t.Fatal("stale reconnect")
	}
	expect(t, l.change(b, "CANCELLED", l.restaurant.Token), 200)
	again.next(t, "status_changed")
	again.next(t, "eta_updated")
	end := again.next(t, "cancelled")
	if end.Location != nil || end.RiderID != nil || end.ETASeconds != nil {
		t.Fatal(end)
	}
	again.next(t, "EOF")
	eventually(t, func() bool { return g.Count() == 0 })
}

func TestTrackingHeartbeat(t *testing.T) {
	l := setupOrders(t)
	id := l.create(t)
	srv, g := trackingServer(t, l.pool)
	s := openStream(t, srv, id, l.customer.Token)
	s.next(t, "snapshot")
	eventually(t, func() bool { return l.pool.Stat().AcquiredConns() == 0 })
	s.next(t, "heartbeat")
	s.body.Close()
	eventually(t, func() bool { return g.Count() == 0 })
}

func TestTrackingRollbackDoesNotNotify(t *testing.T) {
	l := setupOrders(t)
	id := l.create(t)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	listener, err := pgx.ConnectConfig(ctx, l.pool.Config().ConnConfig.Copy())
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close(context.Background())
	if _, err = listener.Exec(ctx, "LISTEN tomato_tracking"); err != nil {
		t.Fatal(err)
	}
	tx, err := l.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(context.Background())
	if _, err = tx.Exec(ctx, "UPDATE orders SET status='CANCELLED' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, "UPDATE rider_locations SET last_seen_at=clock_timestamp() WHERE rider_id=$1", l.rider.ID); err != nil {
		t.Fatal(err)
	}
	if err = tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	// A committed marker on the same channel is an ordering barrier.
	l.exec(t, "SELECT pg_notify('tomato_tracking',$1)", "marker:"+id)
	for {
		n, err := listener.WaitForNotification(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if n.Payload == "order:"+id || n.Payload == "rider:"+l.rider.ID {
			t.Fatal("rolled back hint published")
		}
		if n.Payload == "marker:"+id {
			break
		}
	}
}

type pausedWriter struct {
	http.ResponseWriter
	paused chan struct{}
	resume chan struct{}
}

func (w *pausedWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *pausedWriter) Flush()                      { w.ResponseWriter.(http.Flusher).Flush() }
func (w *pausedWriter) Write(p []byte) (int, error) {
	if w.paused != nil && bytes.Contains(p, []byte("event: location_updated")) {
		close(w.paused)
		w.paused = nil
		<-w.resume
	}
	return w.ResponseWriter.Write(p)
}

func TestTrackingSlowStream(t *testing.T) {
	l := setupOrders(t)
	id := l.create(t)
	l.ready(t, id)
	l.assign(t, id)
	paused, resume := make(chan struct{}), make(chan struct{})
	defer close(resume)
	srv, _ := serveTracking(t, l.pool, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") == "Bearer "+l.admin {
				w = &pausedWriter{w, paused, resume}
			}
			next.ServeHTTP(w, r)
		})
	})
	slow := openStream(t, srv, id, l.admin)
	fast := openStream(t, srv, id, l.customer.Token)
	slow.next(t, "snapshot")
	fast.next(t, "snapshot")
	expect(t, request(l.api, locationPath(l.rider.ID), `{"lat":0.01,"lng":0}`, l.rider.Token), 200)
	select {
	case <-paused:
	case <-time.After(5 * time.Second):
		t.Fatal("slow device did not pause")
	}
	fast.next(t, "location_updated")
	fast.next(t, "eta_updated")
	expect(t, l.change(id, "CANCELLED", l.admin), 200)
	fast.next(t, "status_changed")
	fast.next(t, "eta_updated")
	fast.next(t, "cancelled")
	fast.next(t, "EOF")
}
