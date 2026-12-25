package support

import (
	"testing"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
)

// Use fixed timestamps to test boundary conditions without a real timer.
func TestDelayPrecedence(t *testing.T) {
	limits := config.DefaultThresholds()
	now := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	ready := now.Add(-limits.RiderSearch)
	f := facts{StatusAt: &ready}
	f.Status = orders.Ready
	f.ServerTime = now
	check := func(want string) {
		t.Helper()
		d := classify(f, limits)
		if d.Classification != want || d.Evidence == "" || d.Explanation == "" {
			t.Fatalf("want %s, got %+v", want, d)
		}
	}
	check(unknown)
	f.Retrying = true
	check(riderUnavailable)
	ready = ready.Add(time.Nanosecond)
	check(onTime)
	ready = ready.Add(-time.Nanosecond)
	f.ExpiredAt = &ready
	check(offerTimeout)

	assigned := now.Add(-limits.Pickup - time.Minute)
	rider := "rider"
	f.AssignedAt = &assigned
	f.RiderID = &rider
	check(unknown)
	f.UpdatedAt = &now
	check(unknown) // An assignment and a ping alone do not establish an ETA.
	eta := 120
	f.ETASeconds = &eta
	check(pickupDelay)
	if over := classify(f, limits).OverSeconds; over == nil || *over != 60 {
		t.Fatal("wrong time over threshold")
	}
	f.Stale = true
	f.ETASeconds = nil
	check(riderOffline)
	f.Status = orders.Delivered
	check(orders.Delivered)
	f.Status = orders.Cancelled
	check(orders.Cancelled)
}
