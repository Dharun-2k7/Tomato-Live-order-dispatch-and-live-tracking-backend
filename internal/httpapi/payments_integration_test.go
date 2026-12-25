package httpapi

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
	"github.com/google/uuid"
)

func TestPaymentVerification(t *testing.T) {
	l := setupOrders(t)
	id := l.create(t)
	body := paymentBody(id, "evt_123")
	now := time.Now().Unix()
	signature := signMock(body, now)
	send := func(payload, sig string) *httptest.ResponseRecorder {
		return sendPost(l.api, webhookPath, payload, "", "", sig)
	}
	for _, bad := range []string{"", "malformed", "t=1,v1=xx", signature + ",v1=bad", signMock(body, now-301), signMock(body, now+600), signMock("another body", now)} {
		expect(t, send(body, bad), 401)
	}
	expect(t, send(body+" ", signature), 401)
	expect(t, send(strings.Replace(body, "45000", "45001", 1), signature), 401)
	expect(t, l.pay("{"), 400)
	expect(t, l.pay(strings.Replace(body, "payment.succeeded", "payment.failed", 1)), 422)
	expect(t, l.pay(strings.Replace(body, "evt_123", "", 1)), 422)
	expect(t, l.pay(strings.Replace(body, id, "bad", 1)), 422)
	expect(t, l.pay(strings.Replace(body, "45000", "45000.00", 1)), 400)
	expect(t, l.pay(strings.Replace(body, "45000", "0", 1)), 422)
	expect(t, l.pay(strings.Replace(body, "45000", "44999", 1)), 422)
	expect(t, l.pay(paymentBody(uuid.NewString(), "evt_123")), 404)
	l.count(t, 0, "SELECT count(*) FROM payment_events")
	l.count(t, 1, "SELECT count(*) FROM orders WHERE payment_status='PENDING'")
	// Noncanonical whitespace must work when it is part of the signature.
	original := "  " + body + "\n"
	orderResponse(t, l.pay(original), 200, orders.Placed, orders.Paid)
	expect(t, l.pay(original), 409)
	expect(t, l.pay(paymentBody(id, "evt_another")), 409)
	other := l.create(t)
	expect(t, l.pay(paymentBody(other, "evt_123")), 409)
	l.count(t, 1, "SELECT count(*) FROM payment_events WHERE provider_event_id='evt_123' AND order_id=$1 AND amount=45000", id)
	l.count(t, 1, "SELECT count(*) FROM orders WHERE id=$1 AND payment_status='PENDING'", other)
	l.count(t, 1, "SELECT count(*) FROM order_events WHERE order_id=$1", id)
}

func TestPaymentRollback(t *testing.T) {
	l := setupOrders(t)
	id := l.create(t)
	body := paymentBody(id, "evt_retry")
	// A database failure after the event insert must not permanently consume the event.
	if _, err := l.pool.Exec(t.Context(), "ALTER TABLE orders ADD CONSTRAINT simulate_failure CHECK (payment_status='PENDING')"); err != nil {
		t.Fatal(err)
	}
	expect(t, l.pay(body), 500)
	l.count(t, 0, "SELECT count(*) FROM payment_events")
	if _, err := l.pool.Exec(t.Context(), "ALTER TABLE orders DROP CONSTRAINT simulate_failure"); err != nil {
		t.Fatal(err)
	}
	expect(t, l.pay(body), 200)
}

func TestPaymentAndStatusRaces(t *testing.T) {
	l := setupOrders(t)
	id := l.create(t)
	requireOneWinner(t, parallelPosts(30, func(_ int) *httptest.ResponseRecorder {
		return l.pay(paymentBody(id, "evt_duplicate"))
	}))
	l.count(t, 1, "SELECT count(*) FROM payment_events")
	requireOneWinner(t, parallelPosts(20, func(_ int) *httptest.ResponseRecorder {
		return l.change(id, orders.Accepted, l.restaurant.Token)
	}))
	l.count(t, 1, "SELECT count(*) FROM order_events WHERE new_status='ACCEPTED'")
	requireOneWinner(t, parallelPosts(12, func(i int) *httptest.ResponseRecorder {
		if i%2 == 0 {
			return l.change(id, orders.Cancelled, l.customer.Token)
		}
		return l.change(id, orders.Ready, l.restaurant.Token)
	}))
	l.count(t, 3, "SELECT count(*) FROM order_events WHERE order_id=$1", id)
	second := l.create(t)
	requireOneWinner(t, parallelPosts(15, func(i int) *httptest.ResponseRecorder {
		return l.pay(paymentBody(second, fmt.Sprintf("evt_distinct_%d", i)))
	}))
	l.count(t, 1, "SELECT count(*) FROM payment_events WHERE order_id=$1", second)
}

func TestCancellation(t *testing.T) {
	l := setupOrders(t)
	for _, tc := range []struct{ name, token, from string }{
		{"customer placed", l.customer.Token, orders.Placed},
		{"customer accepted", l.customer.Token, orders.Accepted},
		{"restaurant ready", l.restaurant.Token, orders.Ready},
		{"admin ready", l.admin, orders.Ready},
	} {
		t.Run(tc.name, func(t *testing.T) {
			id := l.create(t)
			want := orders.Pending
			if tc.from != orders.Placed {
				expect(t, l.pay(paymentBody(id, "evt_"+id)), 200)
				expect(t, l.change(id, orders.Accepted, l.restaurant.Token), 200)
				want = orders.RefundRequired
			}
			if tc.from == orders.Ready {
				expect(t, l.change(id, orders.Ready, l.restaurant.Token), 200)
			}
			orderResponse(t, l.change(id, orders.Cancelled, tc.token), 200, orders.Cancelled, want)
			expect(t, l.change(id, orders.Accepted, l.restaurant.Token), 409)
			expect(t, l.change(id, orders.Cancelled, tc.token), 409)
			expect(t, l.pay(paymentBody(id, "late_"+id)), 409)
			orderResponse(t, request(l.api, orderPath+"/"+id, "", l.customer.Token), 200, orders.Cancelled, want)
		})
	}
}

func TestPaymentCancellationRace(t *testing.T) {
	l := setupOrders(t)
	for range 12 {
		id := l.create(t)
		results := parallelPosts(2, func(i int) *httptest.ResponseRecorder {
			if i == 0 {
				return l.pay(paymentBody(id, "evt_"+id))
			}
			return l.change(id, orders.Cancelled, l.customer.Token)
		})
		// Cancellation always succeeds. A committed payment requires a refund.
		successes := 0
		for _, w := range results {
			if w.Code == 200 {
				successes++
			} else {
				expect(t, w, 409)
			}
		}
		want := orders.Pending
		if successes == 2 {
			want = orders.RefundRequired
		}
		orderResponse(t, request(l.api, orderPath+"/"+id, "", l.customer.Token), 200, orders.Cancelled, want)
		l.count(t, successes-1, "SELECT count(*) FROM payment_events WHERE order_id=$1", id)
		l.count(t, 2, "SELECT count(*) FROM order_events WHERE order_id=$1", id)
	}
}
