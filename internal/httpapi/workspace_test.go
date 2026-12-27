package httpapi

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
)

func TestSPA(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("shell"), 0600); err != nil {
		t.Fatal(err)
	}
	r := Router(nil)
	Frontend(r, dir)
	for _, path := range []string{"/", "/register", "/login", "/demo", "/customer", "/customer/orders/abc", "/restaurant", "/rider", "/admin", "/profile", "/restaurants", "/restaurant/abc", "/cart", "/checkout", "/orders", "/track/abc", "/restaurant-dashboard"} {
		w := request(r, path, "", "")
		if w.Code != 200 || w.Body.String() != "shell" {
			t.Error(path, w.Code)
		}
	}
	fields(t, request(r, "/api/no-such-route", "", ""), 404, "error")
}

func TestPrivateTours(t *testing.T) {
	l := setupOrders(t)
	const sessionPath = "/api/demo/sessions"
	expect(t, request(l.api, sessionPath, "{}", ""), 404)
	api := Router(l.pool.Ping)
	svc, err := Mount(api, l.pool, config.Config{DemoEnabled: true, JWTSecret: testKey, WebhookSecret: mockKey, WebhookToleranceSeconds: 300})
	if err != nil {
		t.Fatal(err)
	}
	create := func() map[string]auth.Actor {
		w := request(api, sessionPath, "{}", "")
		expect(t, w, 201)
		var actors map[string]auth.Actor
		if json.Unmarshal(w.Body.Bytes(), &actors) != nil || len(actors) != 3 || actors["admin"].Token != "" {
			t.Fatal("invalid roles")
		}
		return actors
	}
	group := create()
	other := create()
	buyer := group["customer"].Token
	shop := group["restaurant"]
	rider := group["rider"]
	expect(t, request(l.api, "/api/auth/me", "", buyer), 401)
	expect(t, request(api, "/api/admin/overview", "", buyer), 403)
	expect(t, request(api, "/api/admin/overview", "", l.admin), 200)
	expect(t, request(api, "/api/demo/register", `{"email":"admin2@example.test","password":"test-password","role":"admin"}`, ""), 422)
	expect(t, request(api, "/api/riders/"+rider.ID+"/activity", "", other["rider"].Token), 403)
	stores := request(api, "/api/restaurants", "", buyer)
	if !strings.Contains(stores.Body.String(), shop.ID) || strings.Contains(stores.Body.String(), other["restaurant"].ID) {
		t.Fatal("catalog leak")
	}
	input := fmt.Sprintf(`{"restaurant_id":"%s","delivery_location":{"lat":12.97,"lng":77.64},"total":7900,"items":[{"name":"Mint","quantity":2}]}`, shop.ID)
	for _, token := range []string{l.customer.Token, other["customer"].Token} {
		expect(t, sendPost(api, orderPath, input, token, "first", ""), 404)
	}
	expect(t, sendPost(api, orderPath, l.input, buyer, "first", ""), 404)
	w := sendPost(api, orderPath, input, buyer, "first", "")
	expect(t, w, 201)
	var o struct{ ID string }
	if json.Unmarshal(w.Body.Bytes(), &o) != nil || o.ID == "" {
		t.Fatal("missing order")
	}
	if sendPost(api, orderPath, input, buyer, "first", "").Body.String() != w.Body.String() {
		t.Fatal("replay")
	}
	expect(t, sendPost(api, orderPath, input, buyer, "second", ""), 404)
	if strings.Contains(request(api, orderPath, "", other["customer"].Token).Body.String(), o.ID) {
		t.Fatal("foreign order")
	}
	path := func(id string) string { return "/api/demo/orders/" + id + "/pay" }
	expect(t, request(api, path(l.create(t)), "{}", l.customer.Token), 403)
	expect(t, request(api, path(o.ID), "{}", other["customer"].Token), 403)
	expect(t, request(api, path(o.ID), "{}", buyer), 200)
	expect(t, request(api, path(o.ID), "{}", buyer), 409)
	for _, state := range []string{"ACCEPTED", "READY"} {
		expect(t, request(api, orderPath+"/"+o.ID+"/status", `{"status":"`+state+`"}`, shop.Token), 200)
	}
	// The other tour and evaluator riders are closer, but neither may reserve this order.
	for _, r := range []auth.Actor{l.rider, other["rider"]} {
		expect(t, request(api, locationPath(r.ID), `{"lat":12.9784,"lng":77.6364}`, r.Token), 200)
	}
	expect(t, request(api, locationPath(rider.ID), `{"lat":12.979,"lng":77.636}`, rider.Token), 200)
	pressure, err := svc.Dispatch.Surge(t.Context(), 12.9784, 77.6364)
	if err != nil || pressure.Waiting != 0 || pressure.Riders != 1 {
		t.Fatal(pressure, err)
	}
	if err = svc.Dispatch.Dispatch(t.Context(), o.ID); err != nil {
		t.Fatal(err)
	}
	offer := l.pending(t, o.ID, rider)
	activity := request(api, "/api/riders/"+rider.ID+"/activity", "", rider.Token)
	if !strings.Contains(activity.Body.String(), offer) || !strings.Contains(activity.Body.String(), "expires_at") {
		t.Fatal("missing deadline")
	}
	l.age(t, offer)
	l.exec(t, "UPDATE orders SET tour_until=now()-interval '1 second' WHERE id=$1", o.ID)
	for range 2 {
		if err = svc.Dispatch.Dispatch(t.Context(), o.ID); err != nil {
			t.Fatal(err)
		}
	}
	l.count(t, 0, "SELECT count(*) FROM dispatch_offers WHERE status='PENDING'")
	l.checkCounters(t)
	create()
	create()
	expect(t, request(api, sessionPath, "{}", ""), 429)
}
