package httpapi

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
)

func TestMarketCheckout(t *testing.T) {
	t.Run("standard customer", func(t *testing.T) { testMarketCheckout(t, nil) })
	t.Run("legacy customer", func(t *testing.T) {
		practice := auth.Practice
		testMarketCheckout(t, &practice)
	})
}

func testMarketCheckout(t *testing.T, buyerWorkspace *string) {
	l := setupOrders(t)
	api := Router(l.pool.Ping)
	svc, err := Mount(api, l.pool, config.Config{JWTSecret: testKey, WebhookSecret: mockKey, WebhookToleranceSeconds: 300, MockCheckout: true, DemoEnabled: true})
	if err != nil {
		t.Fatal(err)
	}
	account := func(role, name string, workspace *string) auth.Actor {
		t.Helper()
		point := 0.0
		u, err := auth.CreateAccount(t.Context(), l.pool, auth.Registration{
			Role: role, Workspace: workspace,
			Credentials: auth.Credentials{Email: name + "@example.test", Password: "test-only-password"},
			Pickup:      &auth.Point{Lat: &point, Lng: &point},
		})
		if err != nil {
			t.Fatal(err)
		}
		token, err := (auth.Tokens{Key: []byte(testKey)}).Issue(u.ID, role)
		if err != nil {
			t.Fatal(err)
		}
		return auth.Actor{ID: u.ID, Token: token}
	}
	owner := account("restaurant", "kitchen", nil)
	buyer := account("customer", "buyer", buyerWorkspace)
	other := account("customer", "other", nil)
	rider := account("rider", "courier", nil)
	practice := auth.Practice
	practiceRider := account("rider", "practice-courier", &practice)
	const edit = "/api/restaurant/menu"
	const menu = `{"name":"Udupi Kitchen","address":"12 Market Lane","accepting":true,"menu":[{"name":"Masala dosa","img":"dosa","category":"Dosa","cuisine":"South Indian","price":12000}]}`
	catalog := func() string { return request(api, "/api/catalog", "", "").Body.String() }
	if catalog() != "[]" {
		t.Fatal("unpublished accounts visible")
	}
	if buyerWorkspace != nil {
		// A legacy login may only cross into the storefront for a published menu.
		unpublished := strings.Replace(l.input, l.restaurant.ID, owner.ID, 1)
		expect(t, sendPost(api, orderPath, unpublished, buyer.Token, "unpublished", ""), 404)
	}
	expect(t, request(api, edit, menu, buyer.Token), 403)
	expect(t, request(api, edit, menu, l.restaurant.Token), 403)
	expect(t, request(api, edit, strings.Replace(menu, "12000", "0", 1), owner.Token), 422)
	expect(t, request(api, edit, strings.Replace(menu, `"price":`, `"description":"`+strings.Repeat("x", 201)+`","price":`, 1), owner.Token), 422)
	expect(t, request(api, edit, strings.Replace(menu, `"price":`, `"veg":true,"description":"With chutney","price":`, 1), owner.Token), 200)
	var shops []struct {
		Menu []struct {
			Description string
			Veg         bool
		}
		Popular map[string]int
	}
	if err := json.Unmarshal([]byte(catalog()), &shops); err != nil || len(shops) != 1 || len(shops[0].Menu) != 1 || shops[0].Menu[0].Description != "With chutney" || !shops[0].Menu[0].Veg {
		t.Fatalf("menu details missing: %v, %s", err, catalog())
	}
	expect(t, request(api, edit, menu, owner.Token), 200)
	if !strings.Contains(catalog(), owner.ID) || strings.Contains(catalog(), "@") {
		t.Fatal("invalid public catalog")
	}
	const address = "Apartment eight"
	input := fmt.Sprintf(`{"restaurant_id":"%s","delivery_location":{"lat":0.001,"lng":0.001},"delivery_address":"%s","items":[{"name":"Masala dosa","quantity":2}],"total":24000}`, owner.ID, address)
	create := func(body, key string, want int) string {
		w := sendPost(api, orderPath, body, buyer.Token, key, "")
		expect(t, w, want)
		return w.Body.String()
	}
	create(strings.Replace(input, "24000", "1", 1), "first", 409)
	create(strings.Replace(input, "Masala dosa", "Other", 1), "first", 409)
	expect(t, sendPost(api, orderPath, input, l.customer.Token, "eval", ""), 404)
	var tour map[string]auth.Actor
	session := request(api, "/api/demo/sessions", "{}", "")
	expect(t, session, 201)
	if err := json.Unmarshal(session.Body.Bytes(), &tour); err != nil {
		t.Fatal(err)
	}
	expect(t, sendPost(api, orderPath, input, tour["customer"].Token, "tour", ""), 404)
	create(strings.Replace(input, `"quantity":2`, `"quantity":2,"note":"`+strings.Repeat("a", 121)+`"`, 1), "first", 422)
	input = strings.Replace(input, `"quantity":2`, `"quantity":2,"note":"No onion"`, 1)
	response := create(input, "first", 201)
	if !strings.Contains(request(api, orderPath, "", owner.Token).Body.String(), "No onion") {
		t.Fatal("kitchen did not receive preparation request")
	}
	var order struct{ ID string }
	if json.Unmarshal([]byte(response), &order) != nil || order.ID == "" {
		t.Fatal(response)
	}
	expect(t, request(api, edit, strings.Replace(menu, "true", "false", 1), owner.Token), 200)
	if catalog() != "[]" || create(input, "first", 201) != response {
		t.Fatal("closed menu or replay")
	}
	create(input, "second", 409)
	path := orderPath + "/" + order.ID
	pay := path + "/checkout"
	expect(t, request(api, "/api/demo/orders/"+order.ID+"/pay", "{}", buyer.Token), 403)
	if !strings.Contains(request(api, orderPath, "", buyer.Token).Body.String(), `"Account"`) {
		t.Fatal("public order missing from account history")
	}
	expect(t, request(l.api, pay, "{}", buyer.Token), 404)
	expect(t, request(api, pay, "{}", other.Token), 403)
	expect(t, request(api, orderPath+"/"+l.create(t)+"/checkout", "{}", l.customer.Token), 403)
	change := func(status string, actor auth.Actor, want int) {
		expect(t, request(api, path+"/status", `{"status":"`+status+`"}`, actor.Token), want)
	}
	change("ACCEPTED", owner, 409)
	expect(t, request(api, pay, "{}", buyer.Token), 200)
	expect(t, request(api, pay, "{}", buyer.Token), 409)
	change("ACCEPTED", owner, 200)
	change("READY", owner, 200)
	pressure, err := svc.Dispatch.RegisteredSurge(t.Context(), 0, 0)
	if err != nil || pressure.Waiting != 1 {
		t.Fatal("public order missing from registered demand", pressure, err)
	}
	expect(t, request(api, locationPath(practiceRider.ID), `{"lat":0,"lng":0}`, practiceRider.Token), 200)
	expect(t, request(api, locationPath(l.rider.ID), `{"lat":0,"lng":0}`, l.rider.Token), 200)
	expect(t, request(api, locationPath(rider.ID), `{"lat":0.0001,"lng":0}`, rider.Token), 200)
	if err := svc.Dispatch.Dispatch(t.Context(), order.ID); err != nil {
		t.Fatal(err)
	}
	offer := l.pending(t, order.ID, rider)
	seen := func(a auth.Actor) bool {
		return strings.Contains(request(api, orderPath, "", a.Token).Body.String(), address)
	}
	if !seen(buyer) || seen(other) || seen(owner) || seen(rider) {
		t.Fatal("address visible outside customer account before assignment")
	}
	expect(t, request(api, "/api/riders/"+rider.ID+"/offers/"+offer+"/accept", "{}", rider.Token), 200)
	if !seen(rider) {
		t.Fatal("assigned rider missing address")
	}
	change("PICKED_UP", rider, 200)
	change("DELIVERED", rider, 200)
	if seen(rider) {
		t.Fatal("rider retained delivery address")
	}
	expect(t, request(api, edit, menu, owner.Token), 200)
	if err := json.Unmarshal([]byte(catalog()), &shops); err != nil || len(shops) != 1 || shops[0].Popular["Masala dosa"] != 2 {
		t.Fatal("delivered quantities absent")
	}
	l.checkCounters(t)
}
