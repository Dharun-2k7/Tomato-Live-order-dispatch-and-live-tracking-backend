package httpapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
)

// Count successfully written location frames independently of the readers.
type countingWriter struct {
	http.ResponseWriter
	published *atomic.Int32
}

func (w countingWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w countingWriter) Flush()                      { w.ResponseWriter.(http.Flusher).Flush() }
func (w countingWriter) Write(data []byte) (int, error) {
	n, err := w.ResponseWriter.Write(data)
	if err == nil && bytes.Contains(data, []byte("\nevent: location_updated\n")) {
		w.published.Add(1)
	}
	return n, err
}

func latencyMS(samples []time.Duration) (float64, float64) {
	if len(samples) == 0 {
		return 0, 0
	}
	slices.Sort(samples)
	var sum time.Duration
	for _, d := range samples {
		sum += d
	}
	return float64(sum) / float64(len(samples)) / 1e6, float64(samples[int(math.Ceil(.95*float64(len(samples))))-1]) / 1e6
}

// One real TCP stream per assigned rider. Each round uses a distinct coordinate
// so pings can be matched to received frames even if a response arrives later.
func TestTrackingLoad(t *testing.T) {
	if os.Getenv("TRACKING_LOAD") != "1" {
		t.Skip("opt in with TRACKING_LOAD=1")
	}
	const count, rounds = 100, 12
	const interval = 5 * time.Second
	pool := testDB(t)
	var published atomic.Int32
	server, g := serveTracking(t, pool, func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if strings.HasSuffix(r.URL.Path, "/track") {
				w = countingWriter{w, &published}
			}
			next.ServeHTTP(w, r)
		})
	})
	api := server.Config.Handler
	seed := request(api, "/api/eval/actors", `{"riders":100,"customers":100,"restaurants":1,"near":{"lat":12.97,"lng":77.59},"rider_capacity":1}`, "")
	expect(t, seed, 200)
	var actors auth.Actors
	if err := json.Unmarshal(seed.Body.Bytes(), &actors); err != nil {
		t.Fatal(err)
	}
	l := orderLab{pool: pool, api: api, restaurant: actors.Restaurants[0]}
	l.input = fmt.Sprintf(`{"restaurant_id":"%s","total":45000,"delivery_location":{"lat":12.98,"lng":77.6}}`, l.restaurant.ID)
	service := dispatchService(t, pool)
	orders := make(map[string]string)
	owners := make(map[string]string)
	for _, customer := range actors.Customers {
		l.customer = customer
		id := l.create(t)
		l.ready(t, id)
		if err := service.Dispatch(t.Context(), id); err != nil {
			t.Fatal(err)
		}
		var rider, offer string
		err := pool.QueryRow(t.Context(), "SELECT rider_id,id FROM dispatch_offers WHERE order_id=$1", id).Scan(&rider, &offer)
		if err != nil {
			t.Fatal(err)
		}
		orders[rider] = id
		owners[rider] = customer.Token
		for _, a := range actors.Riders {
			if a.ID == rider {
				expect(t, l.accept(a, offer), 200)
				break
			}
		}
	}
	startWorker(t, pool)
	waitFor(t, &l, "SELECT count(*)=100 FROM assignments WHERE status='ACTIVE'")
	waitFor(t, &l, "SELECT count(*)=100 FROM river_job WHERE kind='dispatch_order' AND state='completed'")
	baseline := runtime.NumGoroutine()
	streams := make([]*streamReader, count)
	for i, r := range actors.Riders {
		streams[i] = openStream(t, server, orders[r.ID], owners[r.ID])
		s := streams[i].next(t, "snapshot")
		if s.RiderID == nil || *s.RiderID != r.ID {
			t.Fatal("wrong assignment")
		}
	}
	connected := g.Count()
	var readers sync.WaitGroup
	var closing atomic.Bool
	var disconnected atomic.Int32
	var receipt [count][rounds]time.Time
	for i, s := range streams {
		readers.Go(func() {
			for {
				f, err := s.read()
				if err != nil {
					if !closing.Load() {
						disconnected.Add(1)
					}
					return
				}
				if f.kind != "location_updated" {
					continue
				}
				if f.Location == nil || f.ETASeconds == nil || f.Stale || f.RiderID == nil || *f.RiderID != actors.Riders[i].ID {
					t.Error("bad location event")
					continue
				}
				round := int(math.Round((f.Location.Lat - 12.9701) * 10000))
				if round < 0 || round >= rounds || math.Abs(f.Location.Lng-(77.59+float64(i)/100000)) > 1e-7 || !receipt[i][round].IsZero() {
					t.Error("unexpected or duplicate sample")
					continue
				}
				receipt[i][round] = f.at
			}
		})
	}
	var began [count][rounds]time.Time
	var elapsed [count][rounds]time.Duration
	client := &http.Client{Timeout: 4 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 100}}
	var peak atomic.Int32
	stopMonitor := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(10 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-stopMonitor:
				return
			case <-tick.C:
				peak.Store(max(peak.Load(), pool.Stat().AcquiredConns()))
			}
		}
	}()
	start := time.Now()
	for round := range rounds {
		time.Sleep(time.Until(start.Add(time.Duration(round) * interval)))
		var sends sync.WaitGroup
		for i, r := range actors.Riders {
			sends.Go(func() {
				body := fmt.Sprintf(`{"lat":%.6f,"lng":%.6f}`, 12.9701+float64(round)/10000, 77.59+float64(i)/100000)
				req, err := http.NewRequest("POST", server.URL+locationPath(r.ID), strings.NewReader(body))
				if err != nil {
					t.Error(err)
					return
				}
				req.Header.Set("Authorization", "Bearer "+r.Token)
				req.Header.Set("Content-Type", "application/json")
				began[i][round] = time.Now()
				res, err := client.Do(req)
				if err != nil {
					t.Error(err)
					return
				}
				defer res.Body.Close()
				var result struct {
					Updated bool `json:"updated"`
				}
				if res.StatusCode != 200 || json.NewDecoder(res.Body).Decode(&result) != nil || !result.Updated {
					t.Error("ping failed")
					return
				}
				elapsed[i][round] = time.Since(began[i][round])
			})
		}
		sends.Wait()
	}
	time.Sleep(time.Until(start.Add(rounds * interval)))
	duration := time.Since(start)
	close(stopMonitor)
	<-done
	closing.Store(true)
	for _, s := range streams {
		s.body.Close()
	}
	client.CloseIdleConnections()
	server.Client().CloseIdleConnections()
	readers.Wait()
	eventually(t, func() bool { return g.Count() == 0 })
	// Let the client and server transports retire their closed socket goroutines.
	time.Sleep(time.Second)
	after := runtime.NumGoroutine()
	var deliveries, pings []time.Duration
	for i := range count {
		for j := range rounds {
			if elapsed[i][j] > 0 {
				pings = append(pings, elapsed[i][j])
			}
			if !receipt[i][j].IsZero() {
				deliveries = append(deliveries, receipt[i][j].Sub(began[i][j]))
			}
		}
	}
	mean, p95 := latencyMS(deliveries)
	apiMean, apiP95 := latencyMS(pings)
	t.Logf("window=%.2fs connected=%d unexpected_disconnects=%d committed_location_updates=%d received=%d start_to_SSE_mean_ms=%.2f p95_ms=%.2f ping_mean_ms=%.2f ping_p95_ms=%.2f subscriptions_after=%d peak_pool=%d/%d goroutines_before=%d after=%d",
		duration.Seconds(), connected, disconnected.Load(), len(pings), len(deliveries), mean, p95, apiMean, apiP95, g.Count(), peak.Load(), pool.Stat().MaxConns(), baseline, after)
	t.Logf("published_location_frames=%d", published.Load())
	if connected != count || disconnected.Load() != 0 || len(pings) != count*rounds || len(deliveries) != len(pings) || int(published.Load()) != len(deliveries) || p95 >= 1000 {
		t.Error("tracking target missed")
	}
	l.checkCounters(t)
}
