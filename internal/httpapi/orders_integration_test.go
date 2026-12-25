package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const orderPath = "/api/orders"
const webhookPath = "/api/payments/webhook"

type orderLab struct {
	pool                                                                    *pgxpool.Pool
	api                                                                     http.Handler
	customer, otherCustomer, restaurant, otherRestaurant, rider, otherRider auth.Actor
	admin                                                                   string
	input                                                                   string
}

func orderRouter(t *testing.T, pool *pgxpool.Pool) http.Handler {
	r := Router(pool.Ping)
	if _, err := Mount(r, pool, config.Config{JWTSecret: testKey, EvalEnabled: true, WebhookSecret: mockKey, WebhookToleranceSeconds: 300}); err != nil {
		t.Fatal(err)
	}
	return r
}

func setupOrders(t *testing.T) *orderLab {
	t.Helper()
	pool := testDB(t)
	r := orderRouter(t, pool)
	actors := request(r, "/api/eval/actors", `{"riders":2,"restaurants":2,"customers":2,"near":{"lat":0,"lng":0},"rider_capacity":2}`, "")
	var a auth.Actors
	if actors.Code != 200 || json.Unmarshal(actors.Body.Bytes(), &a) != nil {
		t.Fatal("cannot create actors", actors.Code)
	}
	admin, err := auth.CreateAccount(t.Context(), pool, auth.Registration{Credentials: auth.Credentials{Email: "ops@example.org", Password: "admin-test-only"}, Role: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	token, err := (auth.Tokens{Key: []byte(testKey)}).Issue(admin.ID, admin.Role)
	if err != nil {
		t.Fatal(err)
	}
	return &orderLab{pool: pool, api: r, customer: a.Customers[0], otherCustomer: a.Customers[1],
		restaurant: a.Restaurants[0], otherRestaurant: a.Restaurants[1], rider: a.Riders[0], otherRider: a.Riders[1],
		admin: token, input: fmt.Sprintf(`{"restaurant_id":"%s","total":45000,"delivery_location":{"lat":12.5,"lng":77}}`, a.Restaurants[0].ID)}
}

func sendPost(r http.Handler, path, body, token, key, signature string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	if signature != "" {
		req.Header.Set("X-Signature", signature)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func expect(t *testing.T, w *httptest.ResponseRecorder, want int) {
	t.Helper()
	if w.Code != want {
		t.Fatalf("want %d got %d: %s", want, w.Code, w.Body.String())
	}
	if want >= 400 {
		var envelope struct {
			Error struct {
				Code, Message string
				ID            string `json:"request_id"`
			}
		}
		if json.Unmarshal(w.Body.Bytes(), &envelope) != nil || envelope.Error.Code == "" || envelope.Error.Message == "" || envelope.Error.ID == "" || envelope.Error.ID != w.Header().Get("X-Request-ID") {
			t.Fatal("incorrect error envelope", w.Body.String())
		}
	}
}

func orderResponse(t *testing.T, w *httptest.ResponseRecorder, want int, status, payment string) orders.Order {
	t.Helper()
	expect(t, w, want)
	var o orders.Order
	if json.Unmarshal(w.Body.Bytes(), &o) != nil || uuid.Validate(o.ID) != nil || o.Status != status || o.PaymentStatus != payment || o.Total != 45000 {
		t.Fatal("unexpected order", w.Body.String())
	}
	return o
}

func (l *orderLab) create(t *testing.T) string {
	t.Helper()
	w := sendPost(l.api, orderPath, l.input, l.customer.Token, uuid.NewString(), "")
	return orderResponse(t, w, 201, orders.Placed, orders.Pending).ID
}

func (l *orderLab) change(id, status, token string) *httptest.ResponseRecorder {
	return request(l.api, orderPath+"/"+id+"/status", `{"status":"`+status+`"}`, token)
}

func paymentBody(id, event string) string {
	return fmt.Sprintf(`{"id":"%s","type":"payment.succeeded","data":{"order_id":"%s","amount":45000}}`, event, id)
}

func (l *orderLab) pay(body string) *httptest.ResponseRecorder {
	return sendPost(l.api, webhookPath, body, "", "", signMock(body, time.Now().Unix()))
}

func (l *orderLab) count(t *testing.T, want int, sql string, args ...any) {
	t.Helper()
	var n int
	if err := l.pool.QueryRow(t.Context(), sql, args...).Scan(&n); err != nil || n != want {
		t.Fatal(sql, "want", want, "got", n, err)
	}
}

// Release all callers together. Assert results only on the test goroutine.
func parallelPosts(n int, run func(int) *httptest.ResponseRecorder) []*httptest.ResponseRecorder {
	start := make(chan struct{})
	results := make(chan *httptest.ResponseRecorder, n)
	for i := range n {
		go func() { <-start; results <- run(i) }()
	}
	close(start)
	all := make([]*httptest.ResponseRecorder, n)
	for i := range all {
		all[i] = <-results
	}
	return all
}

func requireOneWinner(t *testing.T, results []*httptest.ResponseRecorder) {
	t.Helper()
	wins := 0
	for _, w := range results {
		if w.Code == 200 {
			wins++
		} else {
			expect(t, w, 409)
		}
	}
	if wins != 1 {
		t.Fatalf("want one winner, got %d", wins)
	}
}

func TestCreateOrders(t *testing.T) {
	l := setupOrders(t)
	post := func(body, key string) *httptest.ResponseRecorder {
		return sendPost(l.api, orderPath, body, l.customer.Token, key, "")
	}
	for _, key := range []string{"", "a b", "aa,bb", strings.Repeat("a", 129)} {
		expect(t, post(l.input, key), 400)
	}
	expect(t, sendPost(l.api, orderPath, l.input, "", "key", ""), 401)
	for _, token := range []string{l.rider.Token, l.restaurant.Token, l.admin} {
		expect(t, sendPost(l.api, orderPath, l.input, token, "key", ""), 403)
	}
	for _, bad := range []string{"0", "-1"} {
		expect(t, post(strings.Replace(l.input, "45000", bad, 1), "key"), 422)
	}
	for _, bad := range []string{"12.3", "9223372036854775808", `"45000"`} {
		expect(t, post(strings.Replace(l.input, "45000", bad, 1), "key"), 400)
	}
	for _, bad := range []string{
		strings.Replace(l.input, "12.5", "-91", 1), strings.Replace(l.input, ":77", ":181", 1),
		strings.Replace(l.input, `"lat":12.5,`, "", 1), strings.Replace(l.input, l.restaurant.ID, "bad", 1),
	} {
		expect(t, post(bad, "key"), 422)
	}
	for _, field := range []string{"status", "payment_status", "customer_id", "rider_id"} {
		expect(t, post(`{"`+field+`":"override",`+l.input[1:], "key"), 400)
	}

	// The failed insert must release its key, even for a corrected payload.
	expect(t, post(strings.Replace(l.input, l.restaurant.ID, uuid.NewString(), 1), "key"), 404)
	l.count(t, 0, "SELECT count(*) FROM idempotency_keys")
	first := post(l.input, "key")
	o := orderResponse(t, first, 201, orders.Placed, orders.Pending)
	if !strings.Contains(first.Body.String(), `"rider_id":null`) || !strings.Contains(first.Body.String(), `"eta_seconds":null`) {
		t.Fatal("missing nullable fields")
	}
	l.count(t, 1, `SELECT count(*) FROM orders WHERE id=$1 AND customer_id=$2 AND restaurant_id=$3
 AND ST_X(delivery_location::geometry)=77 AND ST_Y(delivery_location::geometry)=12.5`, o.ID, l.customer.ID, l.restaurant.ID)
	l.count(t, 1, "SELECT count(*) FROM order_events WHERE order_id=$1 AND previous_status IS NULL AND new_status='PLACED' AND actor_id=$2", o.ID, l.customer.ID)
	expect(t, post(strings.Replace(l.input, "45000", "1", 1), "key"), 409)
	expect(t, post(strings.Replace(l.input, "12.5", "12.6", 1), "key"), 409)
	expect(t, post(strings.Replace(l.input, l.restaurant.ID, l.otherRestaurant.ID, 1), "key"), 409)
	different := sendPost(l.api, orderPath, l.input, l.otherCustomer.Token, "key", "")
	if orderResponse(t, different, 201, orders.Placed, orders.Pending).ID == o.ID {
		t.Fatal("customer scope")
	}
	expect(t, l.pay(paymentBody(o.ID, "evt_first")), 200)
	expect(t, l.change(o.ID, orders.Accepted, l.restaurant.Token), 200)
	l.api = orderRouter(t, l.pool)
	reordered := fmt.Sprintf(`{ "total":45000, "delivery_location":{"lng":77.0,"lat":12.50}, "restaurant_id":"%s" }`, strings.ToUpper(l.restaurant.ID))
	retry := post(reordered, "key")
	expect(t, retry, 201)
	if retry.Body.String() != first.Body.String() {
		t.Fatal("retry did not preserve response")
	}
	l.count(t, 2, "SELECT count(*) FROM orders")
}

func TestConcurrentCreate(t *testing.T) {
	l := setupOrders(t)
	results := parallelPosts(100, func(_ int) *httptest.ResponseRecorder {
		return sendPost(l.api, orderPath, l.input, l.customer.Token, "shared", "")
	})
	for _, w := range results {
		expect(t, w, 201)
		if w.Body.String() != results[0].Body.String() {
			t.Fatal("different responses for one key")
		}
	}
	l.count(t, 1, "SELECT count(*) FROM orders")
	l.count(t, 1, "SELECT count(*) FROM order_events")
	l.count(t, 1, "SELECT count(*) FROM idempotency_keys")
}

func TestOrderPermissionsAndHistory(t *testing.T) {
	l := setupOrders(t)
	id := l.create(t)
	path := orderPath + "/" + id
	get := func(token string) *httptest.ResponseRecorder { return request(l.api, path, "", token) }
	expect(t, request(l.api, orderPath+"/bad", "", l.customer.Token), 400)
	expect(t, request(l.api, orderPath+"/"+uuid.NewString(), "", l.customer.Token), 404)
	expect(t, get(""), 401)
	for _, token := range []string{l.customer.Token, l.restaurant.Token, l.admin} {
		orderResponse(t, get(token), 200, orders.Placed, orders.Pending)
	}
	for _, token := range []string{l.otherCustomer.Token, l.otherRestaurant.Token, l.rider.Token} {
		expect(t, get(token), 403)
		expect(t, l.change(id, orders.Cancelled, token), 403)
	}
	expect(t, l.change(id, "UNKNOWN", l.restaurant.Token), 422)
	expect(t, l.change(id, orders.Accepted, l.restaurant.Token), 409)
	expect(t, l.change(id, orders.Ready, l.restaurant.Token), 409)
	orderResponse(t, l.pay(paymentBody(id, "evt_paid")), 200, orders.Placed, orders.Paid)
	for _, token := range []string{l.admin, l.customer.Token, l.otherRestaurant.Token} {
		expect(t, l.change(id, orders.Accepted, token), 403)
	}
	orderResponse(t, l.change(id, orders.Accepted, l.restaurant.Token), 200, orders.Accepted, orders.Paid)
	expect(t, l.change(id, orders.Ready, l.admin), 403)
	orderResponse(t, l.change(id, orders.Ready, l.restaurant.Token), 200, orders.Ready, orders.Paid)
	expect(t, l.change(id, orders.Cancelled, l.customer.Token), 409)
	expect(t, l.change(id, orders.PickedUp, l.rider.Token), 403)
	l.assign(t, id)
	orderResponse(t, get(l.rider.Token), 200, orders.Ready, orders.Paid)
	expect(t, get(l.otherRider.Token), 403)
	expect(t, l.change(id, orders.PickedUp, l.otherRider.Token), 403)
	expect(t, l.change(id, orders.PickedUp, l.restaurant.Token), 403)
	orderResponse(t, l.change(id, orders.PickedUp, l.rider.Token), 200, orders.PickedUp, orders.Paid)
	expect(t, l.change(id, orders.Cancelled, l.admin), 409)
	expect(t, l.change(id, orders.Delivered, l.otherRider.Token), 403)
	orderResponse(t, l.change(id, orders.Delivered, l.rider.Token), 200, orders.Delivered, orders.Paid)
	expect(t, l.change(id, orders.Delivered, l.rider.Token), 409)
	expect(t, l.change(id, orders.Cancelled, l.restaurant.Token), 409)

	l.count(t, 5, "SELECT count(*) FROM order_events WHERE order_id=$1 AND event_type='STATUS'", id)
	l.count(t, 1, "SELECT count(*) FROM order_events WHERE order_id=$1 AND previous_status='READY' AND new_status='PICKED_UP' AND actor_id=$2", id, l.rider.ID)
	for _, sql := range []string{"DELETE FROM order_events WHERE order_id=$1", "UPDATE order_events SET actor_id=actor_id WHERE order_id=$1"} {
		if _, err := l.pool.Exec(t.Context(), sql, id); err == nil {
			t.Fatal("mutable history")
		}
	}
}

func TestTransitionHookRollback(t *testing.T) {
	l := setupOrders(t)
	id := l.create(t)
	expect(t, l.pay(paymentBody(id, "evt_hook")), 200)
	expect(t, l.change(id, orders.Accepted, l.restaurant.Token), 200)
	stop := errors.New("abort after enqueue")
	service := dispatchService(t, l.pool)
	store := orders.Store{Pool: l.pool, OnTransition: func(ctx context.Context, tx pgx.Tx, before, after orders.Order) error {
		var status string
		if err := tx.QueryRow(ctx, "SELECT status FROM orders WHERE id=$1", id).Scan(&status); err != nil {
			return err
		}
		if before.Status != orders.Accepted || after.Status != orders.Ready || status != orders.Ready {
			t.Fatal("hook outside transaction")
		}
		if err := service.OnTransition(ctx, tx, before, after); err != nil {
			return err
		}
		return stop
	}}
	_, err := store.Transition(t.Context(), id, orders.Actor{ID: l.restaurant.ID, Role: "restaurant"}, orders.Ready)
	if !errors.Is(err, stop) {
		t.Fatal("hook did not abort transition", err)
	}
	l.count(t, 1, "SELECT count(*) FROM orders WHERE id=$1 AND status='ACCEPTED'", id)
	l.count(t, 2, "SELECT count(*) FROM order_events WHERE order_id=$1", id)
	l.count(t, 0, "SELECT count(*) FROM river_job")
}
