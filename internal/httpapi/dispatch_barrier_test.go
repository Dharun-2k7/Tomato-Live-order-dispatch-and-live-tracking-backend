package httpapi

import (
	"net/http/httptest"
	"testing"
)

// Exercise the barriers in sequence for one order while the real queue runs.
func TestDispatchBarrierLifecycle(t *testing.T) {
	l := setupOrders(t)
	l.position(t)
	worker := startWorker(t, l.pool)
	creates := parallelPosts(100, func(int) *httptest.ResponseRecorder {
		return sendPost(l.api, orderPath, l.input, l.customer.Token, "same-order", "")
	})
	id := orderResponse(t, creates[0], 201, "PLACED", "PENDING").ID
	for _, w := range creates {
		expect(t, w, 201)
		if w.Body.String() != creates[0].Body.String() {
			t.Fatal("inconsistent replay")
		}
	}
	l.count(t, 1, "SELECT count(*) FROM orders")
	requireOneWinner(t, parallelPosts(100, func(int) *httptest.ResponseRecorder { return l.pay(paymentBody(id, "same-payment")) }))
	l.count(t, 1, "SELECT count(*) FROM payment_events")
	expect(t, l.change(id, "ACCEPTED", l.restaurant.Token), 200)
	expect(t, l.change(id, "READY", l.restaurant.Token), 200)
	raceTasks(t, 16, func(int) error { return worker.Dispatch(t.Context(), id) })
	waitFor(t, l, "SELECT count(*)=1 FROM dispatch_offers WHERE status='PENDING'")
	l.count(t, 1, "SELECT count(*) FROM dispatch_offers")
	offer := l.pending(t, id, l.rider)
	requireOneWinner(t, parallelPosts(100, func(int) *httptest.ResponseRecorder { return l.accept(l.rider, offer) }))
	l.count(t, 1, `SELECT count(*) FROM assignments a JOIN dispatch_offers f ON a.offer_id=f.id JOIN orders o ON a.order_id=o.id
 WHERE f.accepted_at<f.expires_at AND o.payment_status='PAID' AND a.status='ACTIVE'`)
	l.checkCounters(t)
	requireOneWinner(t, parallelPosts(20, func(int) *httptest.ResponseRecorder { return l.change(id, "CANCELLED", l.restaurant.Token) }))
	raceTasks(t, 8, func(int) error { return worker.Dispatch(t.Context(), id) })
	expect(t, l.accept(l.rider, offer), 409)
	l.count(t, 1, "SELECT count(*) FROM assignments WHERE status='CANCELLED' AND closed_at IS NOT NULL")
	l.count(t, 0, "SELECT count(*) FROM riders WHERE reserved_slots<>0 OR active_deliveries<>0")
	l.count(t, 0, "SELECT count(*) FROM dispatch_offers WHERE status='PENDING'")
	l.checkCounters(t)
}
