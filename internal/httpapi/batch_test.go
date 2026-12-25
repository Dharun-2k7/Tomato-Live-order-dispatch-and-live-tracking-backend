package httpapi

import (
	"encoding/json"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBatchLifecycle(t *testing.T) {
	for _, mode := range []string{"cancel", "deliver", "picked", "between", "disabled", "far", "expired", "third", "one", "two"} {
		t.Run(mode, func(t *testing.T) {
			l := setupOrders(t)
			api := Router(l.pool.Ping)
			svc, err := Mount(api, l.pool, config.Config{JWTSecret: testKey, WebhookSecret: mockKey, WebhookToleranceSeconds: 300, SpeedKMH: 20, RoadFactor: 1.3, PickupSeconds: 120, Batch: config.Batch{Enabled: mode != "disabled", Pickup: 500, Drop: 2000, Delay: 300}})
			if err != nil {
				t.Fatal(err)
			}
			l.api = api
			defer l.checkCounters(t)
			l.input = strings.Replace(l.input, `12.5,"lng":77`, `0,"lng":0.001`, 1)
			a := l.create(t)
			l.ready(t, a)
			if mode == "one" {
				l.exec(t, "UPDATE riders SET capacity=1 WHERE id=$1", l.rider.ID)
			}
			l.assign(t, a)
			if mode == "picked" {
				expect(t, l.change(a, "PICKED_UP", l.rider.Token), 200)
			}
			l.customer, l.otherCustomer = l.otherCustomer, l.customer
			lng := "0.002"
			if mode == "far" {
				lng = "0.1"
			}
			l.input = strings.Replace(l.input, "0.001", lng, 1)
			b := l.create(t)
			l.ready(t, b)
			checkFull := func(id string) {
				if err := svc.Dispatch.Dispatch(t.Context(), id); err != nil {
					t.Fatal(err)
				}
				l.pending(t, id, l.otherRider)
				l.count(t, 0, "SELECT count(*) FROM dispatch_offers WHERE order_id=$1 AND rider_id=$2", id, l.rider.ID)
			}
			if mode == "one" {
				checkFull(b)
				return
			}
			offer := l.offer(t, b)
			if mode == "between" {
				expect(t, l.change(a, "PICKED_UP", l.rider.Token), 200)
				mode = "picked"
			}
			if mode == "expired" {
				l.age(t, offer)
				expect(t, l.accept(l.rider, offer), 409)
				l.count(t, 0, "SELECT count(*) FROM delivery_routes")
				return
			}
			requireOneWinner(t, parallelPosts(10, func(int) *httptest.ResponseRecorder { return l.accept(l.rider, offer) }))
			if mode == "disabled" || mode == "far" {
				l.count(t, 0, "SELECT count(*) FROM delivery_routes")
				if mode == "far" {
					l.count(t, 1, "SELECT count(*) FROM assignments WHERE batch_rejected")
				}
				return
			}
			path := "/api/riders/" + l.rider.ID + "/route"
			expect(t, request(api, path, "", l.customer.Token), 403)
			expect(t, request(api, path, "", l.otherRider.Token), 403)
			stops := 4
			if mode == "picked" {
				stops = 3
			}
			l.count(t, stops, "SELECT count(*) FROM delivery_route_stops")
			if mode == "two" {
				c := l.create(t)
				l.ready(t, c)
				checkFull(c)
				return
			}
			if mode == "third" {
				l.exec(t, "UPDATE riders SET capacity=3 WHERE id=$1", l.rider.ID)
				c := l.create(t)
				l.ready(t, c)
				l.assign(t, c)
				l.count(t, 0, "SELECT count(*) FROM delivery_route_stops WHERE order_id=$1", c)
				return
			}
			eta := func() int {
				snap, err := svc.Tracking.Read(t.Context(), b, orders.Actor{ID: l.customer.ID, Role: "customer"})
				data, _ := json.Marshal(snap)
				if err != nil || snap.ETASeconds == nil || strings.Contains(string(data), a) {
					t.Fatal(err, string(data))
				}
				return *snap.ETASeconds
			}
			prior := eta()
			l.api = orderRouter(t, l.pool)
			worker := startWorker(t, l.pool)
			if err := worker.Reconcile(t.Context()); err != nil {
				t.Fatal(err)
			}
			if eta() != prior {
				t.Fatal("changed ETA after restart")
			}
			expect(t, request(l.api, path, "", l.rider.Token), 200)
			if mode == "cancel" {
				expect(t, l.change(a, "CANCELLED", l.restaurant.Token), 200)
			} else {
				if mode != "picked" {
					expect(t, l.change(a, "PICKED_UP", l.rider.Token), 200)
				}
				expect(t, l.change(a, "DELIVERED", l.rider.Token), 200)
			}
			if mode != "picked" && eta() >= prior {
				t.Fatal("expected one fewer handling interval")
			}
			l.count(t, 1, "SELECT count(*) FROM assignments WHERE status='ACTIVE' AND order_id=$1", b)
			expect(t, l.change(b, "PICKED_UP", l.rider.Token), 200)
			expect(t, l.change(b, "DELIVERED", l.rider.Token), 200)
			l.count(t, 1, "SELECT count(*) FROM delivery_routes WHERE closed_at IS NOT NULL AND version>1")
		})
	}
}
