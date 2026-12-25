package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/support"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

func fields(t *testing.T, w *httptest.ResponseRecorder, status int, keys ...string) map[string]json.RawMessage {
	t.Helper()
	expect(t, w, status)
	var result map[string]json.RawMessage
	if !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") || json.Unmarshal(w.Body.Bytes(), &result) != nil {
		t.Fatal("expected JSON object")
	}
	for _, key := range keys {
		if result[key] == nil {
			t.Errorf("missing %s", key)
		}
	}
	return result
}

func TestCompetitionContract(t *testing.T) {
	l := setupOrders(t)
	server, gateway := trackingServer(t, l.pool)
	api := server.Config.Handler
	docs := request(api, "/docs", "", "")
	expect(t, docs, 200)
	if !strings.HasPrefix(docs.Header().Get("Content-Type"), "text/html") || !strings.Contains(docs.Body.String(), "/docs/openapi.yaml") {
		t.Fatal("missing Swagger UI")
	}
	spec := request(api, "/docs/openapi.yaml", "", "")
	expect(t, spec, 200)
	if spec.Header().Get("Content-Type") != "application/yaml" {
		t.Fatal("spec media type")
	}
	routes := map[string]bool{}
	for _, route := range api.(*gin.Engine).Routes() {
		routes[route.Method+" "+route.Path] = true
	}
	for _, entry := range []string{
		"POST /api/eval/actors", "POST /api/orders", "POST /api/orders/:id/status", "GET /api/orders/:id",
		"POST /api/riders/:id/location", "GET /api/riders/:id/offers", "POST /api/riders/:id/offers/:offerId/accept",
		"GET /api/orders/:id/track", "POST /api/payments/webhook", "POST /api/support/ask", "GET /docs",
	} {
		method, path, _ := strings.Cut(entry, " ")
		documented := strings.NewReplacer(":id", "{id}", ":offerId", "{offerId}").Replace(path)
		if !routes[entry] || !strings.Contains(spec.Body.String(), "\n  "+documented+":\n    "+strings.ToLower(method)+":") {
			t.Errorf("missing contract %s", entry)
		}
		url := strings.NewReplacer(":id", uuid.NewString(), ":offerId", uuid.NewString()).Replace(path)
		if path != "/docs" && path != "/api/eval/actors" {
			data := ""
			if method == "POST" {
				data = "{}"
			}
			fields(t, request(api, url, data, ""), 401, "error")
		}
	}
	seed := fields(t, request(api, "/api/eval/actors", `{"riders":1,"restaurants":1,"customers":1,"near":{"lat":40,"lng":10},"rider_capacity":2}`, ""), 200, "riders", "customers", "restaurants")
	for key, v := range seed {
		var group []map[string]json.RawMessage
		size := 2
		if key == "riders" {
			size++
		}
		if json.Unmarshal(v, &group) != nil || len(group) != 1 || len(group[0]) != size || group[0]["id"] == nil || group[0]["token"] == nil || (key == "riders" && string(group[0]["capacity"]) != "2") {
			t.Fatal("actor shape", key)
		}
	}
	fields(t, request(api, "/api/eval/actors", "{}", ""), 422, "error")
	fields(t, request(api, "/api/eval/pickup", "", l.restaurant.Token), 200, "lat", "lng")
	fields(t, request(api, "/api/eval/pickup", "", l.customer.Token), 403, "error")
	fields(t, request(api, locationPath(l.rider.ID), `{"lat":91,"lng":0}`, l.rider.Token), 422, "error")
	fields(t, request(api, locationPath(l.rider.ID), `{"lat":0,"lng":0}`, l.rider.Token), 200, "rider_id", "updated", "updated_at")
	fields(t, sendPost(api, orderPath, l.input, l.customer.Token, "", ""), 400, "error")
	post := func() *httptest.ResponseRecorder {
		return sendPost(api, orderPath, l.input, l.customer.Token, "contract", "")
	}
	created := post()
	orderKeys := []string{"id", "status", "total", "payment_status", "rider_id", "eta_seconds"}
	obj := fields(t, created, 201, orderKeys...)
	if post().Body.String() != created.Body.String() || string(obj["status"]) != `"PLACED"` || string(obj["total"]) != "45000" {
		t.Fatal("create or replay")
	}
	var id string
	if json.Unmarshal(obj["id"], &id) != nil || uuid.Validate(id) != nil {
		t.Fatal("invalid order ID")
	}
	path := orderPath + "/" + id
	fields(t, request(api, path, "", l.otherCustomer.Token), 403, "error")
	fields(t, request(api, path, "", l.customer.Token), 200, orderKeys...)
	fields(t, request(api, path+"/status", `{"status":"ACCEPTED"}`, l.restaurant.Token), 409, "error")
	fields(t, request(api, askPath, supportBody(id, "Where is my order?"), l.customer.Token), 200, "order_id", "answer", "status", "eta_seconds", "delay_reason", "source")
	fields(t, request(api, askPath, supportBody(id, " "), l.customer.Token), 422, "error")
	stream := openStream(t, server, id, l.customer.Token)
	stream.next(t, "snapshot")
	payment := paymentBody(id, "contract")
	fields(t, l.pay(payment), 200, orderKeys...)
	fields(t, l.pay(payment), 409, "error")
	for _, state := range []string{"ACCEPTED", "READY"} {
		fields(t, l.change(id, state, l.restaurant.Token), 200, orderKeys...)
		if stream.next(t, "status_changed").Status != state {
			t.Fatal("wrong status")
		}
	}
	offer := l.offer(t, id)
	fields(t, request(api, inbox(l.rider), "", l.rider.Token), 200, "offers")
	fields(t, l.accept(l.rider, offer), 200, "offer_id", "order_id")
	stream.next(t, "rider_assigned")
	stream.body.Close()
	expect(t, l.change(id, "CANCELLED", l.restaurant.Token), 200)
	again := openStream(t, server, id, l.customer.Token)
	if again.next(t, "snapshot").Status != "CANCELLED" {
		t.Fatal("reconnect")
	}
	again.next(t, "cancelled")
	again.next(t, "EOF")
	eventually(t, func() bool { return gateway.Count() == 0 })
	l.checkCounters(t)
}

func TestLocalSupportHeader(t *testing.T) {
	l := setupOrders(t)
	id := l.create(t)
	api := supportRouter(t, l, fakeSelector(func(context.Context, string) ([]support.Call, error) {
		t.Fatal("fallback-only request reached provider")
		return nil, nil
	}), config.DefaultThresholds())
	req := httptest.NewRequest(http.MethodPost, askPath, strings.NewReader(supportBody(id, "Why is it late?")))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+l.customer.Token)
	req.Header.Set("X-Support-Mode", "fallback")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, req)
	if string(fields(t, w, 200, "source")["source"]) != `"fallback"` {
		t.Fatal("source")
	}
}
