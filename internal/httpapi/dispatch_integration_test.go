package httpapi

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/dispatch"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func dispatchService(t *testing.T, pool *pgxpool.Pool) *dispatch.Service {
	t.Helper()
	s, err := dispatch.New(pool, config.Config{})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func startWorker(t *testing.T, pool *pgxpool.Pool) *dispatch.Service {
	t.Helper()
	s := dispatchService(t, pool)
	if err := s.Client.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := s.Client.Stop(ctx); err != nil {
			t.Error(err)
		}
	})
	return s
}

func (l *orderLab) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := l.pool.Exec(t.Context(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func (l *orderLab) ready(t *testing.T, id string) {
	t.Helper()
	expect(t, l.pay(paymentBody(id, "event-"+id)), 200)
	expect(t, l.change(id, "ACCEPTED", l.restaurant.Token), 200)
	expect(t, l.change(id, "READY", l.restaurant.Token), 200)
}

func inbox(r auth.Actor) string { return "/api/riders/" + r.ID + "/offers" }
func (l *orderLab) accept(r auth.Actor, id string) *httptest.ResponseRecorder {
	return sendPost(l.api, inbox(r)+"/"+id+"/accept", "", r.Token, "", "")
}

func (l *orderLab) pending(t *testing.T, id string, rider auth.Actor) string {
	t.Helper()
	var offer string
	err := l.pool.QueryRow(t.Context(), `SELECT id FROM dispatch_offers WHERE order_id=$1 AND rider_id=$2
 AND status='PENDING' AND expires_at-created_at=interval '30 seconds'`, id, rider.ID).Scan(&offer)
	if err != nil {
		t.Fatal(err)
	}
	return offer
}

func (l *orderLab) position(t *testing.T) {
	t.Helper()
	l.exec(t, `UPDATE restaurants SET pickup=ST_Point(0,0,4326)::geography`)
	l.exec(t, `UPDATE rider_locations SET position=ST_Point(CASE WHEN rider_id=$1 THEN 0 ELSE 0.01 END,0,4326)::geography,last_seen_at=clock_timestamp()`, l.rider.ID)
}

func (l *orderLab) offer(t *testing.T, id string) string {
	t.Helper()
	l.position(t)
	s := dispatchService(t, l.pool)
	if err := s.Dispatch(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	return l.pending(t, id, l.rider)
}

func (l *orderLab) assign(t *testing.T, id string) {
	t.Helper()
	expect(t, l.accept(l.rider, l.offer(t, id)), 200)
}

func (l *orderLab) checkCounters(t *testing.T) {
	t.Helper()
	l.count(t, 0, `SELECT count(*) FROM riders r WHERE reserved_slots<0 OR active_deliveries<0
 OR reserved_slots+active_deliveries>capacity
 OR reserved_slots<>(SELECT count(*) FROM dispatch_offers WHERE rider_id=r.id AND status='PENDING')
 OR active_deliveries<>(SELECT count(*) FROM assignments WHERE rider_id=r.id AND status='ACTIVE')`)
	l.count(t, 0, `SELECT count(*) FROM orders o FULL JOIN assignments a ON a.order_id=o.id
 WHERE o.rider_id IS DISTINCT FROM (CASE WHEN a.status<>'CANCELLED' THEN a.rider_id END)
 OR (a.status='ACTIVE' AND o.status NOT IN ('READY','PICKED_UP'))`)
}

func TestDispatchInboxAndAccept(t *testing.T) {
	l := setupOrders(t)
	id := l.create(t)
	l.ready(t, id)
	l.count(t, 1, "SELECT count(*) FROM river_job WHERE kind='dispatch_order' AND args->>'order_id'=$1", id)
	l.count(t, 0, "SELECT count(*) FROM dispatch_offers")
	offer := l.offer(t, id)
	l.count(t, 1, "SELECT count(*) FROM river_job WHERE kind='expire_offer' AND args->>'offer_id'=$1", offer)
	path := inbox(l.rider)
	for token, code := range map[string]int{"": 401, l.customer.Token: 403, l.otherRider.Token: 403, l.admin: 403} {
		expect(t, request(l.api, path, "", token), code)
		expect(t, sendPost(l.api, path+"/"+offer+"/accept", "", token, "", ""), code)
	}
	expect(t, l.accept(l.rider, "bad"), 400)
	expect(t, l.accept(l.rider, uuid.NewString()), 404)
	expect(t, l.accept(l.otherRider, offer), 403)
	w := request(l.api, path, "", l.rider.Token)
	expect(t, w, 200)
	var data struct {
		Offers []map[string]string `json:"offers"`
	}
	if json.Unmarshal(w.Body.Bytes(), &data) != nil || len(data.Offers) != 1 || len(data.Offers[0]) != 2 || data.Offers[0]["offer_id"] != offer || data.Offers[0]["order_id"] != id {
		t.Fatal(w.Body)
	}
	expect(t, request(l.api, locationPath(l.rider.ID), `{"lat":2,"lng":3}`, l.rider.Token), 200)
	expect(t, l.accept(l.rider, offer), 409)
	l.position(t)
	requireOneWinner(t, parallelPosts(100, func(int) *httptest.ResponseRecorder { return l.accept(l.rider, offer) }))
	l.count(t, 1, "SELECT count(*) FROM assignments WHERE status='ACTIVE'")
	l.count(t, 1, "SELECT count(*) FROM orders WHERE status='READY' AND rider_id=$1", l.rider.ID)
	l.count(t, 1, "SELECT count(*) FROM order_events WHERE event_type='OFFER_ACCEPTED'")
	if request(l.api, path, "", l.rider.Token).Body.String() != `{"offers":[]}` {
		t.Fatal("expected empty array")
	}
	l.checkCounters(t)
	expect(t, l.change(id, "PICKED_UP", l.rider.Token), 200)
	requireOneWinner(t, parallelPosts(12, func(int) *httptest.ResponseRecorder { return l.change(id, "DELIVERED", l.rider.Token) }))
	l.count(t, 1, "SELECT count(*) FROM assignments WHERE status='DELIVERED' AND closed_at IS NOT NULL")
	l.checkCounters(t)
}

func (l *orderLab) age(t *testing.T, id string) {
	t.Helper()
	l.exec(t, `UPDATE dispatch_offers SET created_at=clock_timestamp()-interval '30 seconds',expires_at=clock_timestamp() WHERE id=$1`, id)
}
func expiredResponse(t *testing.T, w *httptest.ResponseRecorder) {
	t.Helper()
	expect(t, w, 409)
	if !strings.Contains(w.Body.String(), "OFFER_EXPIRED") {
		t.Fatal(w.Body)
	}
}
