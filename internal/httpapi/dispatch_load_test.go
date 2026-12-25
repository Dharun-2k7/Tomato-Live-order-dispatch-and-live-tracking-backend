package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/dispatch"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
	"github.com/google/uuid"
)

// Exercise Gin in-process and a real PostgreSQL queue. No WAN or HTTP socket latency.
func TestDispatchLoad(t *testing.T) {
	if os.Getenv("DISPATCH_LOAD") != "1" {
		t.Skip("opt in with DISPATCH_LOAD=1")
	}
	pool := testDB(t)
	server, _ := trackingServer(t, pool)
	api := server.Config.Handler
	w := request(api, "/api/eval/actors", `{"riders":100,"restaurants":1,"customers":1,"near":{"lat":0,"lng":0},"rider_capacity":2}`, "")
	expect(t, w, 200)
	var a auth.Actors
	if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
		t.Fatal(err)
	}
	l := &orderLab{pool: pool, api: api, customer: a.Customers[0], restaurant: a.Restaurants[0]}
	input := fmt.Sprintf(`{"restaurant_id":"%s","total":45000,"delivery_location":{"lat":0.01,"lng":0}}`, l.restaurant.ID)
	startWorker(t, pool)
	var failed, pings, requests atomic.Int32
	check := func(w *httptest.ResponseRecorder, code int) bool {
		requests.Add(1)
		if w.Code != code {
			if failed.Add(1) <= 3 {
				t.Logf("HTTP %d: %s", w.Code, w.Body)
			}
			return false
		}
		return true
	}
	var wg sync.WaitGroup
	start := time.Now()
	until := func(d time.Duration) { time.Sleep(time.Until(start.Add(d))) }
	// Three concurrent order requests per second for 100s, then drain for 20s.
	for range 3 {
		wg.Go(func() {
			for i := range 100 {
				until(time.Duration(i) * time.Second)
				w := sendPost(api, orderPath, input, l.customer.Token, uuid.NewString(), "")
				if !check(w, 201) {
					continue
				}
				var o orders.Order
				if err := json.Unmarshal(w.Body.Bytes(), &o); err != nil {
					t.Error(err)
					return
				}
				if !check(l.pay(paymentBody(o.ID, "load-"+o.ID)), 200) {
					continue
				}
				if !check(l.change(o.ID, "ACCEPTED", l.restaurant.Token), 200) {
					continue
				}
				check(l.change(o.ID, "READY", l.restaurant.Token), 200)
			}
		})
	}
	for i, r := range a.Riders {
		wg.Go(func() {
			deliveries := make(map[string]int)
			for tick := range 120 {
				until(time.Duration(tick)*time.Second + time.Duration(i)*10*time.Millisecond)
				if tick%5 == 0 {
					point := fmt.Sprintf(`{"lat":%.6f,"lng":%.6f}`, float64(i-50)*0.0001, float64(tick-60)*0.00001)
					if check(request(api, locationPath(r.ID), point, r.Token), 200) {
						pings.Add(1)
					}
				}
				for id, due := range deliveries {
					if tick >= due {
						check(l.change(id, "DELIVERED", r.Token), 200)
						delete(deliveries, id)
					}
				}
				w := request(api, inbox(r), "", r.Token)
				if !check(w, 200) {
					continue
				}
				var data struct {
					Offers []dispatch.Offer `json:"offers"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &data); err != nil {
					t.Error(err)
					return
				}
				for _, f := range data.Offers {
					if check(l.accept(r, f.ID), 200) && check(l.change(f.OrderID, "PICKED_UP", r.Token), 200) {
						deliveries[f.OrderID] = tick + 5
					}
				}
			}
		})
	}
	var peak, violations, negative int
	for tick := range 120 {
		until(time.Duration(tick)*time.Second + 500*time.Millisecond)
		var current, over, below int
		err := pool.QueryRow(t.Context(), `SELECT max(reserved_slots+active_deliveries),
   count(*) FILTER (WHERE reserved_slots+active_deliveries>capacity),
   count(*) FILTER (WHERE reserved_slots<0 OR active_deliveries<0) FROM riders`).Scan(&current, &over, &below)
		if err != nil {
			t.Error(err)
		}
		peak = max(peak, current)
		violations += over
		negative += below
	}
	wg.Wait()
	until(120 * time.Second)
	var offers, assigned, duplicate, expired, late, unpaid, outstanding int
	var mean, p95 float64
	err := pool.QueryRow(t.Context(), `WITH latency AS (
 SELECT extract(epoch FROM min(f.created_at)-e.created_at)*1000 AS ms
 FROM order_events e JOIN dispatch_offers f ON e.order_id=f.order_id
 WHERE e.event_type='STATUS' AND e.new_status='READY' GROUP BY e.id)
 SELECT (SELECT count(*) FROM dispatch_offers),count(*),count(*)-count(DISTINCT a.order_id),
 (SELECT count(*) FROM dispatch_offers WHERE status='EXPIRED'),
 count(*) FILTER(WHERE f.accepted_at>=f.expires_at),count(*) FILTER(WHERE o.payment_status<>'PAID'),
 (SELECT count(*) FROM orders WHERE status<>'DELIVERED'),
 (SELECT avg(ms) FROM latency),(SELECT percentile_cont(0.95) WITHIN GROUP(ORDER BY ms) FROM latency)
 FROM assignments a JOIN orders o ON o.id=a.order_id JOIN dispatch_offers f ON f.id=a.offer_id`).
		Scan(&offers, &assigned, &duplicate, &expired, &late, &unpaid, &outstanding, &mean, &p95)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("elapsed=%.2fs requests=%d failed=%d pings=%d offers=%d assigned=%d duplicates=%d over_capacity=%d negative=%d expired=%d late=%d unpaid=%d outstanding=%d mean_ms=%.2f p95_ms=%.2f peak=%d",
		time.Since(start).Seconds(), requests.Load(), failed.Load(), pings.Load(), offers, assigned, duplicate, violations, negative, expired, late, unpaid, outstanding, mean, p95, peak)
	l.checkCounters(t)
	if assigned != 300 || outstanding+duplicate+violations+negative+late+unpaid != 0 || failed.Load() != 0 || pings.Load() != 2400 || peak > 2 || p95 >= 2000 {
		t.Error("dispatch load target missed")
	}
}
