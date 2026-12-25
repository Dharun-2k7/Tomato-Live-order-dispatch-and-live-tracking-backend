package httpapi

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/tracking"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func eventually(t *testing.T, check func() bool) {
	t.Helper()
	until := time.Now().Add(8 * time.Second)
	for time.Now().Before(until) {
		if check() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition did not become true")
}

func trackingServer(t *testing.T, pool *pgxpool.Pool) (*httptest.Server, *tracking.Gateway) {
	return serveTracking(t, pool, nil)
}

func serveTracking(t *testing.T, pool *pgxpool.Pool, wrap func(http.Handler) http.Handler) (*httptest.Server, *tracking.Gateway) {
	t.Helper()
	router := Router(pool.Ping)
	services, err := Mount(router, pool, config.Config{JWTSecret: testKey, EvalEnabled: true, WebhookSecret: mockKey, WebhookToleranceSeconds: 300, SpeedKMH: 20, RoadFactor: 1.3, PickupSeconds: 120})
	if err != nil {
		t.Fatal(err)
	}
	g := services.Tracking
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); g.Run(ctx) }()
	var handler http.Handler = router
	if wrap != nil {
		handler = wrap(handler)
	}
	srv := httptest.NewServer(handler)
	srv.Client().Transport.(*http.Transport).ResponseHeaderTimeout = 8 * time.Second
	t.Cleanup(func() { cancel(); <-done; srv.Close() })
	eventually(t, func() bool { return g.ListenerPID() != 0 })
	return srv, g
}

func trackPath(id string) string { return orderPath + "/" + id + "/track" }

type frame struct {
	kind string
	tracking.Snapshot
	at time.Time
}

type streamReader struct {
	body  io.ReadCloser
	scan  *bufio.Scanner
	seq   int
	order string
}

func openStream(t *testing.T, srv *httptest.Server, id, token string) *streamReader {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), "GET", srv.URL+trackPath(id), nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Last-Event-ID", "42")
	res, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" || res.Header.Get("Cache-Control") != "no-cache" || res.Header.Get("X-Accel-Buffering") != "no" {
		t.Fatal(res.Status, res.Header)
	}
	return &streamReader{body: res.Body, scan: bufio.NewScanner(res.Body), order: id}
}

func (s *streamReader) read() (frame, error) {
	var f frame
	for s.scan.Scan() {
		line := s.scan.Text()
		switch {
		case line == "":
			f.at = time.Now()
			if f.kind == "" || (f.kind != "heartbeat" && (f.OrderID != s.order || f.ServerTime.IsZero())) {
				return f, fmt.Errorf("wrong or incomplete event %v", f)
			}
			return f, nil
		case line == ": heartbeat":
			f.kind = "heartbeat"
		case strings.HasPrefix(line, "id: "):
			s.seq++
			if line != "id: "+strconv.Itoa(s.seq) {
				return f, fmt.Errorf("invalid sequence %q", line)
			}
		case strings.HasPrefix(line, "event: "):
			f.kind = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &f.Snapshot); err != nil {
				return f, err
			}
		default:
			return f, fmt.Errorf("invalid line %q", line)
		}
	}
	if err := s.scan.Err(); err != nil {
		return f, err
	}
	return f, io.EOF
}

func (s *streamReader) next(t *testing.T, kind string) frame {
	t.Helper()
	limit := 8 * time.Second
	if kind == "heartbeat" {
		limit = 20 * time.Second
	}
	timer := time.AfterFunc(limit, func() { s.body.Close() })
	defer timer.Stop()
	f, err := s.read()
	if kind == "EOF" && err == io.EOF {
		return f
	}
	if err != nil || f.kind != kind {
		t.Fatalf("expected %s, got %s (%v)", kind, f.kind, err)
	}
	return f
}

func shortToken(t *testing.T, id string, life time.Duration) string {
	t.Helper()
	c := auth.Claims{Role: "customer", RegisteredClaims: jwt.RegisteredClaims{Subject: id, Issuer: "tomato-live", Audience: jwt.ClaimStrings{"tomato-api"}, ExpiresAt: jwt.NewNumericDate(time.Now().Add(life))}}
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, c).SignedString([]byte(testKey))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestTrackingAccess(t *testing.T) {
	l := setupOrders(t)
	id := l.create(t)
	srv, g := trackingServer(t, l.pool)
	for token, code := range map[string]int{"": 401, shortToken(t, l.customer.ID, -time.Minute): 401, l.otherCustomer.Token: 403, l.restaurant.Token: 403, l.rider.Token: 403} {
		w := request(srv.Config.Handler, trackPath(id), "", token)
		expect(t, w, code)
		if !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
			t.Fatal(w.Header())
		}
	}
	expect(t, request(srv.Config.Handler, trackPath(id)+"?token="+l.customer.Token, "", ""), 401)
	expect(t, request(srv.Config.Handler, trackPath(uuid.NewString()), "", l.customer.Token), 404)
	expect(t, request(srv.Config.Handler, trackPath("invalid"), "", l.customer.Token), 400)
	admin := openStream(t, srv, id, l.admin)
	admin.next(t, "snapshot")
	admin.body.Close()
	short := openStream(t, srv, id, shortToken(t, l.customer.ID, 3*time.Second))
	short.next(t, "snapshot")
	short.next(t, "EOF")
	eventually(t, func() bool { return g.Count() == 0 })
}

func TestTrackingLifecycle(t *testing.T) {
	l := setupOrders(t)
	id := l.create(t)
	srv, g := trackingServer(t, l.pool)
	s := openStream(t, srv, id, l.customer.Token)
	first := s.next(t, "snapshot")
	if first.Status != "PLACED" || first.RiderID != nil || first.Location != nil || first.ETASeconds != nil || first.Stale {
		t.Fatal(first)
	}
	expect(t, l.pay(paymentBody(id, "tracking")), 200)
	for _, status := range []string{"ACCEPTED", "READY"} {
		expect(t, l.change(id, status, l.restaurant.Token), 200)
		if s.next(t, "status_changed").Status != status {
			t.Fatal(status)
		}
	}
	l.assign(t, id)
	assigned := s.next(t, "rider_assigned")
	if assigned.RiderID == nil || *assigned.RiderID != l.rider.ID || assigned.Status != "READY" {
		t.Fatal(assigned)
	}
	s.next(t, "location_updated")
	before := s.next(t, "eta_updated")
	expect(t, request(l.api, locationPath(l.rider.ID), `{"lat":0.01,"lng":0}`, l.rider.Token), 200)
	point := s.next(t, "location_updated")
	if point.Location == nil || point.Location.Lat != 0.01 || point.UpdatedAt == nil || point.Stale {
		t.Fatal(point)
	}
	after := s.next(t, "eta_updated")
	if before.ETASeconds == nil || after.ETASeconds == nil || *after.ETASeconds <= *before.ETASeconds {
		t.Fatal("ETA did not increase before pickup")
	}
	expect(t, l.change(id, "PICKED_UP", l.rider.Token), 200)
	if s.next(t, "status_changed").Status != "PICKED_UP" {
		t.Fatal("pickup")
	}
	s.next(t, "eta_updated")
	expect(t, l.change(id, "DELIVERED", l.rider.Token), 200)
	s.next(t, "status_changed")
	s.next(t, "eta_updated")
	end := s.next(t, "delivered")
	if end.Status != "DELIVERED" || end.Location != nil || end.ETASeconds == nil || *end.ETASeconds != 0 {
		t.Fatal(end)
	}
	s.next(t, "EOF")
	again := openStream(t, srv, id, l.customer.Token)
	again.next(t, "snapshot")
	again.next(t, "delivered")
	again.next(t, "EOF")
	eventually(t, func() bool { return g.Count() == 0 })
}
