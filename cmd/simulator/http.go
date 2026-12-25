package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
)

type actor struct {
	ID, Token string
	Capacity  int
}
type actors struct{ Riders, Restaurants, Customers []actor }
type order struct {
	ID, Status string
	Total      int
	Payment    string `json:"payment_status"`
	Rider      string `json:"rider_id"`
}
type offer struct {
	ID    string `json:"offer_id"`
	Order string `json:"order_id"`
}
type point struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}
type headers map[string]string

func body(v any) []byte {
	data, err := json.Marshal(v)
	if err != nil {
		panic("invalid simulator payload")
	}
	return data
}
func bearer(a actor) headers { return headers{"Authorization": "Bearer " + a.Token} }
func (s *simulation) request(ctx context.Context, method, path string, h headers, data []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, s.c.BaseURL+path, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	for k, v := range h {
		req.Header.Set(k, v)
	}
	if method == "POST" {
		req.Header.Set("Content-Type", "application/json")
	}
	return s.client.Do(req)
}

// Return only verified status codes. Never log response bodies, headers or URLs.
func (s *simulation) call(ctx context.Context, name, path string, h headers, data []byte, out any, want ...int) int {
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return 0
	}
	ctx, cancel := context.WithTimeout(ctx, s.c.Timeout)
	defer cancel()
	method := "GET"
	if data != nil {
		method = "POST"
	}
	start := time.Now()
	code := 0
	valid := false
	defer func() { s.m.record(method+" "+name, start, code, valid) }()
	res, err := s.request(ctx, method, path, h, data)
	if err != nil {
		return 0
	}
	defer res.Body.Close()
	code = res.StatusCode
	payload, err := io.ReadAll(io.LimitReader(res.Body, 2<<20))
	if err != nil || !slices.Contains(want, code) || !strings.HasPrefix(res.Header.Get("Content-Type"), "application/json") {
		return 0
	}
	if code >= 400 {
		var e struct {
			Error struct {
				Code, Message string
				ID            string `json:"request_id"`
			}
		}
		if json.Unmarshal(payload, &e) != nil || e.Error.Code == "" || e.Error.Message == "" || e.Error.ID == "" || e.Error.ID != res.Header.Get("X-Request-ID") {
			return 0
		}
		if expected, ok := out.(string); ok && expected != e.Error.Code {
			return 0
		}
		if code == 429 {
			delay, err := strconv.Atoi(res.Header.Get("Retry-After"))
			if err != nil || delay <= 0 || e.Error.Code != "RATE_LIMIT_EXCEEDED" {
				return 0
			}
		}
	} else if out != nil && json.Unmarshal(payload, out) != nil {
		return 0
	}
	valid = true
	return code
}

func (s *simulation) rateCheck(ctx context.Context) {
	s.m.WindowStart = time.Now().UTC()
	poll := func(a actor, want ...int) int {
		var result struct{ Offers []offer }
		return s.call(ctx, "offers", "/api/riders/"+a.ID+"/offers", bearer(a), nil, &result, want...)
	}
	a, b := s.a.Riders[0], s.a.Riders[1]
	if poll(a, 200) == 0 {
		return
	}
	for range 100 {
		if poll(a, 200, 429) == 429 {
			break
		}
	}
	if s.m.Expected429 != 1 {
		s.m.fail("expected polling throttle")
	}
	poll(b, 200)
	if sleep(ctx, time.Second) {
		poll(a, 200)
	} else {
		s.m.fail("interrupted")
	}
	s.m.WindowEnd = time.Now().UTC()
	fmt.Println("Expected polling throttles:", s.m.Expected429)
}

func (s *simulation) seed(ctx context.Context) bool {
	c := s.c
	if c.Mode == "surge" {
		c.Riders = 0
	}
	data := body(map[string]any{"riders": c.Riders, "customers": c.Customers, "restaurants": c.Restaurants, "near": point{c.Lat, c.Lng}, "rider_capacity": c.Capacity})
	if s.call(ctx, "actors", "/api/eval/actors", nil, data, &s.a, 200) == 0 {
		return false
	}
	if len(s.a.Riders) != c.Riders || len(s.a.Customers) != c.Customers || len(s.a.Restaurants) != c.Restaurants {
		return false
	}
	ids := map[string]bool{}
	for _, group := range [][]actor{s.a.Riders, s.a.Customers, s.a.Restaurants} {
		for _, a := range group {
			if uuid.Validate(a.ID) != nil || a.Token == "" || ids[a.ID] {
				return false
			}
			ids[a.ID] = true
		}
	}
	for _, a := range s.a.Riders {
		if a.Capacity != c.Capacity {
			return false
		}
	}
	for _, a := range s.a.Restaurants {
		var p struct{ Lat, Lng *float64 }
		if s.call(ctx, "pickup", "/api/eval/pickup", bearer(a), nil, &p, 200) == 0 || p.Lat == nil || p.Lng == nil {
			return false
		}
		s.pickups = append(s.pickups, point{*p.Lat, *p.Lng})
	}
	return true
}

// Sign the exact bytes sent, using the same format as cmd/mockpayment.
func signature(secret string, t int64, data []byte) headers {
	mac := hmac.New(sha256.New, []byte(secret))
	fmt.Fprintf(mac, "%d.%s", t, data)
	return headers{"X-Signature": fmt.Sprintf("t=%d,v1=%x", t, mac.Sum(nil))}
}

func (s *simulation) pay(ctx context.Context, j *job) bool {
	const path = "/api/payments/webhook"
	event := func(amount int) []byte {
		return body(map[string]any{"id": "evt_" + uuid.NewString(), "type": "payment.succeeded", "data": map[string]any{"order_id": j.id, "amount": amount}})
	}
	data := event(45000)
	now := time.Now().Unix()
	h := signature(s.secret, now, data)
	if j.index == 0 {
		s.call(ctx, "webhook", path, signature(s.secret+"-invalid", now, data), data, "INVALID_SIGNATURE", 401)
		s.call(ctx, "webhook", path, signature(s.secret, 1, data), data, "INVALID_SIGNATURE", 401)
		wrong := event(45001)
		s.call(ctx, "webhook", path, signature(s.secret, now, wrong), wrong, "AMOUNT_MISMATCH", 422)
	}
	var o order
	if s.call(ctx, "webhook", path, h, data, &o, 200) == 0 || !o.matches(j, "PLACED", "PAID") {
		return false
	}
	if j.index == 0 || s.c.Mode == "race" {
		s.call(ctx, "webhook", path, h, data, "PAYMENT_REPLAY", 409)
	}
	return true
}
func (o order) matches(j *job, state, payment string) bool {
	return o.ID == j.id && o.Status == state && o.Payment == payment && o.Total == 45000
}
func (s *simulation) status(ctx context.Context, j *job, a actor, state string) bool {
	var o order
	payment := "PAID"
	if state == "CANCELLED" {
		payment = "REFUND_REQUIRED"
	}
	ok := s.call(ctx, "status", j.path()+"/status", bearer(a), body(map[string]string{"status": state}), &o, 200) != 0 && o.matches(j, state, payment)
	if state == "PICKED_UP" || state == "DELIVERED" {
		ok = ok && o.Rider == a.ID
	}
	if !ok && ctx.Err() == nil {
		s.m.fail("invalid " + state + " transition")
	}
	return ok
}

func (s *simulation) ask(ctx context.Context, j *job, question, state, reason, fragment string) {
	h := bearer(j.customer)
	h["X-Support-Mode"] = "fallback"
	var answer struct {
		ID                     string `json:"order_id"`
		Answer, Source, Status string
		Delay                  string          `json:"delay_reason"`
		ETA                    json.RawMessage `json:"eta_seconds"`
	}
	expectedETA := "null"
	if state == "DELIVERED" {
		expectedETA = "0"
	}
	if s.call(ctx, "support", "/api/support/ask", h, body(map[string]string{"order_id": j.id, "question": question}), &answer, 200) == 0 ||
		answer.Source != "fallback" || answer.ID != j.id || answer.Status != state || answer.Delay != reason || string(answer.ETA) != expectedETA ||
		!strings.Contains(strings.ToLower(answer.Answer), fragment) {
		s.m.fail("support mismatch")
		return
	}
	s.m.Lock()
	s.m.SupportChecks++
	s.m.Unlock()
}
