package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestOptions(t *testing.T) {
	for _, args := range [][]string{
		{"--base-url", "https://example.org"}, {"--base-url", "http://example.org", "--allow-remote"},
		{"--base-url", "https://user:x@localhost"}, {"--base-url", "http://localhost?key=x"},
		{"--orders", "0"}, {"--poll", "0s"}, {"--speed", "NaN"}, {"--concurrency", "0"}, {"--mode", "race", "--riders", "1"},
	} {
		if _, err := options(args); err == nil {
			t.Error("accepted", args)
		}
	}
	c, err := options([]string{"--seed", "77", "--mode", "evaluation", "--restaurants", "6"})
	if err != nil || c.Orders != 300 || c.Riders != 100 || c.Seed != 77 || c.Restaurants != 6 || c.Duration != 120*time.Second || c.Ping != 5*time.Second {
		t.Fatal(c, err)
	}
}
func TestMovementAndPercentiles(t *testing.T) {
	p, q := point{0, 0}, point{0, .001}
	if mid := move(p, q, 55.66); mid.Lng < .000499 || mid.Lng > .000501 || move(mid, q, 70) != q {
		t.Fatal(mid)
	}
	var samples []time.Duration
	for i := 100; i > 0; i-- {
		samples = append(samples, time.Duration(i)*time.Millisecond)
	}
	d := summarize(samples)
	if d.P50MS != 50 || d.P95MS != 95 || d.P99MS != 99 || d.MeanMS != 50.5 || d.MaxMS != 100 {
		t.Fatal(d)
	}
}

func TestBoundedHTTP(t *testing.T) {
	var active, peak atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect" {
			http.Redirect(w, r, "/unexpected", 302)
			return
		}
		if r.URL.Path == "/unexpected" {
			t.Error("followed redirect")
		}
		n := active.Add(1)
		defer active.Add(-1)
		for old := peak.Load(); n > old; old = peak.Load() {
			if peak.CompareAndSwap(old, n) {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte("{}"))
	}))
	defer srv.Close()
	c, _ := options([]string{"--concurrency", "2", "--base-url", srv.URL})
	s := newSimulation(c, "test-secret")
	defer s.client.CloseIdleConnections()
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { s.call(t.Context(), "example", "/", nil, nil, nil, 200) })
	}
	wg.Wait()
	if peak.Load() > 2 || s.m.Successful != 20 {
		t.Fatal("HTTP bound or request loss")
	}
	if s.call(t.Context(), "redirect", "/redirect", nil, nil, nil, 200) != 0 {
		t.Fatal("unexpected success")
	}
}

func TestCancelledRun(t *testing.T) {
	started := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-time.After(2 * time.Second):
		}
	}))
	defer srv.Close()
	c, _ := options([]string{"--base-url", srv.URL, "--report", filepath.Join(t.TempDir(), "aborted.json")})
	s := newSimulation(c, "synthetic-hidden-key")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { s.run(ctx); close(done) }()
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("request not started")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("cancellation did not release client")
	}
	if s.finish() {
		t.Fatal("cancelled simulation succeeded")
	}
	data, err := os.ReadFile(c.Report)
	if err != nil || !json.Valid(data) || strings.Contains(string(data), s.secret) {
		t.Fatal("unsafe or missing partial report")
	}
}

func TestTrackingIsolationAndBaseline(t *testing.T) {
	c, _ := options(nil)
	s := newSimulation(c, "")
	frame := func(order string, sec int) {
		txt := "event: location_updated\ndata: " + string(body(map[string]any{"order_id": order, "status": "READY", "rider_id": "rider", "location": point{}, "location_updated_at": time.Unix(int64(sec), 0).UTC()})) + "\n\n"
		baseline := time.Unix(1, 0)
		s.frame(bufio.NewScanner(strings.NewReader(txt)), &job{id: "own"}, &baseline)
	}
	frame("own", 1)
	frame("own", 2)
	frame("foreign", 3)
	if len(s.m.received) != 1 || s.m.CrossOrderEvents != 1 || s.m.TrackingEvents != 2 {
		t.Fatal("incorrect event attribution")
	}
}

// Only activated explicitly, on loopback. The Linux container can share the
// local API's network namespace to race-check the actual simulator client.
func TestLocalSimulator(t *testing.T) {
	if os.Getenv("SIM_LOCAL_SMOKE") != "1" {
		t.Skip("optional loopback simulator run")
	}
	secret := os.Getenv("PAYMENT_WEBHOOK_SECRET")
	if secret == "" {
		t.Fatal("missing local payment signing key")
	}
	c, err := options([]string{"--lat", "14.1716", "--report", filepath.Join(t.TempDir(), "run.json")})
	if err != nil {
		t.Fatal(err)
	}
	s := newSimulation(c, secret)
	s.run(t.Context())
	if !s.finish() || s.m.Delivered != 10 || s.m.SupportChecks != 4 || s.m.PingToSSE.Samples == 0 {
		t.Fatal("incomplete local smoke")
	}
}
