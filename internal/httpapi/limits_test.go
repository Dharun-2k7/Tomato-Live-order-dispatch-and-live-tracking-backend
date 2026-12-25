package httpapi

import (
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
)

func TestTokenBuckets(t *testing.T) {
	r := newRegistry(config.Limits{Enabled: true, Buckets: map[string]config.Bucket{"poll": {RPM: 10, Burst: 10}, "orders": {RPM: 240, Burst: 100}}})
	now := time.Now()
	r.now = func() time.Time { return now }
	var n atomic.Int32
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			if r.wait("poll", "one") == 0 {
				n.Add(1)
			}
		})
	}
	wg.Wait()
	if n.Load() != 10 || r.wait("poll", "one") != 6 || r.wait("orders", "one") != 0 || r.wait("poll", "two") != 0 {
		t.Fatal("burst or bucket isolation")
	}
	now = now.Add(6 * time.Second)
	if r.wait("poll", "one") != 0 {
		t.Fatal("refill")
	}
	r.capacity = 3
	if r.wait("poll", "other") == 0 {
		t.Fatal("registry limit")
	}
	now = now.Add(6 * time.Minute)
	if r.wait("poll", "other") != 0 || len(r.entries) != 1 || r.recent.Len() != 1 {
		t.Fatal("idle cleanup")
	}
}
func TestLimitMiddleware(t *testing.T) {
	l := setupOrders(t)
	for _, enabled := range []bool{true, false} {
		r := Router(l.pool.Ping)
		cfg := config.Config{JWTSecret: testKey, Limits: config.Limits{Enabled: enabled, Proxies: []string{"192.0.2.10/32"}, Buckets: map[string]config.Bucket{"login": {RPM: 10, Burst: 1}, "poll": {RPM: 10, Burst: 1}}}}
		if _, err := Mount(r, l.pool, cfg); err != nil {
			t.Fatal(err)
		}
		login := func(addr, xff string) *httptest.ResponseRecorder {
			req := httptest.NewRequest("POST", "/api/auth/login", strings.NewReader("{}"))
			req.Header.Set("Content-Type", "application/json")
			req.RemoteAddr = addr + ":4567"
			req.Header.Set("X-Forwarded-For", xff)
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			return w
		}
		expect(t, login("192.0.2.9", "10.0.0.1"), 422)
		w := login("192.0.2.9", "10.0.0.2")
		if enabled {
			expect(t, w, 429)
			if w.Header().Get("Retry-After") != "6" || !strings.Contains(w.Body.String(), "RATE_LIMIT_EXCEEDED") {
				t.Fatal("invalid throttle response")
			}
		} else {
			expect(t, w, 422)
		}
		expect(t, login("192.0.2.10", "198.51.100.1"), 422)
		expect(t, login("192.0.2.10", "198.51.100.2"), 422)
		expect(t, request(r, inbox(l.rider), "", l.rider.Token), 200)
		expected := 200
		if enabled {
			expected = 429
		}
		expect(t, request(r, inbox(l.rider), "", l.rider.Token), expected)
		expect(t, request(r, inbox(l.otherRider), "", l.otherRider.Token), 200)
	}
}
