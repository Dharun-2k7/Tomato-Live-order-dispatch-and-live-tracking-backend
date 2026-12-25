package httpapi

import (
	"encoding/json"
	"testing"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/dispatch"
)

func TestSurgeArea(t *testing.T) {
	l := setupOrders(t)
	r := Router(l.pool.Ping)
	services, err := Mount(r, l.pool, config.Config{JWTSecret: testKey, WebhookSecret: mockKey, WebhookToleranceSeconds: 300, Surge: config.Surge{Enabled: true}})
	if err != nil {
		t.Fatal(err)
	}
	l.api = r
	s := services.Dispatch
	const path = "/api/admin/surge?lat=0&lng=0"
	for token, code := range map[string]int{"": 401, l.customer.Token: 403, l.rider.Token: 403, l.restaurant.Token: 403} {
		expect(t, request(r, path, "", token), code)
	}
	expect(t, request(r, "/api/admin/surge?lat=NaN&lng=3", "", l.admin), 400)
	check := func(wait, riders, slots int, level string) {
		t.Helper()
		w := request(r, path, "", l.admin)
		expect(t, w, 200)
		var p dispatch.Pressure
		if json.Unmarshal(w.Body.Bytes(), &p) != nil || p.Waiting != wait || p.Riders != riders || p.Slots != int64(slots) || p.Level != level || p.Radius != 5000 {
			t.Fatal(w.Body)
		}
	}
	l.position(t)
	l.exec(t, "UPDATE rider_locations SET last_seen_at=now()-interval '1 minute' WHERE rider_id=$1", l.otherRider.ID)
	check(0, 1, 2, "NORMAL")
	var ids []string
	for range 5 {
		id := l.create(t)
		l.ready(t, id)
		ids = append(ids, id)
	}
	check(5, 1, 2, "HIGH")
	send := func(id string) {
		t.Helper()
		if err := s.Dispatch(t.Context(), id); err != nil {
			t.Fatal(err)
		}
	}
	send(ids[0])
	check(4, 1, 1, "HIGH")
	send(ids[1])
	check(3, 0, 0, "NO_SUPPLY")
	l.exec(t, "UPDATE orders SET dispatch_backoff=4,updated_at=now()-interval '1 minute' WHERE id=$1", ids[2])
	send(ids[2])
	l.count(t, 1, "SELECT count(*) FROM river_job WHERE args->>'order_id'=$1 AND state='scheduled' AND priority=1 AND scheduled_at<now()+interval '2 seconds'", ids[2])
	l.count(t, 1, "SELECT count(*) FROM river_job WHERE args->>'order_id'=$1 AND priority=3", ids[2])
	l.count(t, 1, "SELECT count(*) FROM orders WHERE id=$1 AND surge_retries=1", ids[2])
	for _, id := range ids[3:] {
		expect(t, l.change(id, "CANCELLED", l.restaurant.Token), 200)
	}
	expect(t, l.accept(l.rider, l.pending(t, ids[0], l.rider)), 200)
	check(1, 0, 0, "NO_SUPPLY")
	expect(t, l.change(ids[0], "PICKED_UP", l.rider.Token), 200)
	expect(t, l.change(ids[0], "DELIVERED", l.rider.Token), 200)
	check(1, 1, 1, "MODERATE")
	expect(t, l.change(ids[1], "CANCELLED", l.restaurant.Token), 200)
	check(1, 1, 2, "NORMAL")
	l.checkCounters(t)
}
func TestSurgeRadiusAndDisabled(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		l := setupOrders(t)
		l.position(t)
		l.exec(t, "UPDATE rider_locations SET position=ST_Point(0.01,0,4326)::geography")
		id := l.create(t)
		l.ready(t, id)
		l.exec(t, "UPDATE orders SET dispatch_backoff=4 WHERE id=$1", id)
		s, err := dispatch.New(l.pool, config.Config{DispatchRadius: 500, Surge: config.Surge{Enabled: enabled}})
		if err != nil {
			t.Fatal(err)
		}
		if err = s.Dispatch(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		p, err := s.Surge(t.Context(), 0, 0)
		if err != nil || p.Radius != 500 || p.Zone != 500 || p.Slots != 0 || p.Waiting != 1 {
			t.Fatal(p, err)
		}
		l.count(t, 0, "SELECT count(*) FROM dispatch_offers")
		if enabled {
			l.count(t, 1, "SELECT count(*) FROM orders WHERE surge_retries=1 AND dispatch_after<=now()+interval '2 seconds'")
		} else {
			l.count(t, 1, "SELECT count(*) FROM orders WHERE surge_retries=0 AND dispatch_after>now()+interval '10 seconds'")
		}
	}
}
