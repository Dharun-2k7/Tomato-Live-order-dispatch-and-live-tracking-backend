package httpapi

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// An opt-in wall-clock exercise, independent of Go's adaptive benchmark iteration count.
func TestLocationBenchmark(t *testing.T) {
	if os.Getenv("LOCATION_BENCHMARK") != "1" {
		t.Skip("opt in with LOCATION_BENCHMARK=1")
	}
	const riders = 100
	const rounds = 5
	const interval = 5 * time.Second
	pool, router, actors := locationLab(t, riders)
	server := httptest.NewServer(router)
	defer server.Close()
	client := server.Client()
	client.Timeout = 4 * time.Second
	type result struct {
		ok      bool
		elapsed time.Duration
	}
	results := make(chan result, riders)
	var durations []time.Duration
	var total time.Duration
	expected := make(map[string]string, riders)
	for i, rider := range actors.Riders {
		expected[rider.ID] = fmt.Sprintf("%.6f,%.6f", 12.97+float64(rounds-1)/10000, 77.59+float64(i)/100000)
	}
	start := time.Now()
	for round := range rounds {
		// A synchronized burst once per interval, with at most 100 concurrent clients.
		time.Sleep(time.Until(start.Add(time.Duration(round) * interval)))
		for i, rider := range actors.Riders {
			go func() {
				body := fmt.Sprintf(`{"lat":%.6f,"lng":%.6f}`, 12.97+float64(round)/10000, 77.59+float64(i)/100000)
				req, err := http.NewRequest("POST", server.URL+locationPath(rider.ID), strings.NewReader(body))
				if err != nil {
					results <- result{}
					return
				}
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Authorization", "Bearer "+rider.Token)
				began := time.Now()
				resp, err := client.Do(req)
				if err != nil {
					results <- result{}
					return
				}
				var reply struct {
					Updated bool `json:"updated"`
				}
				err = json.NewDecoder(resp.Body).Decode(&reply)
				resp.Body.Close()
				ok := err == nil && resp.StatusCode == 200 && reply.Updated
				results <- result{ok, time.Since(began)}
			}()
		}
		for range riders {
			sample := <-results
			if sample.ok {
				durations = append(durations, sample.elapsed)
				total += sample.elapsed
			}
		}
	}
	// Include the full last five-second period so the offered load is 20/s.
	time.Sleep(time.Until(start.Add(rounds * interval)))
	elapsed := time.Since(start)
	// Compare each rider's two coordinates at the six decimal places sent over HTTP.
	var rows, atFinalPoint int
	stored, err := pool.Query(t.Context(), `
		SELECT rider_id, ST_Y(position::geometry), ST_X(position::geometry)
		FROM rider_locations`)
	if err != nil {
		t.Fatal(err)
	}
	defer stored.Close()
	for stored.Next() {
		var id string
		var lat, lng float64
		if err := stored.Scan(&id, &lat, &lng); err != nil {
			t.Fatal(err)
		}
		rows++
		if fmt.Sprintf("%.6f,%.6f", lat, lng) == expected[id] {
			atFinalPoint++
		} else {
			t.Errorf("rider %s: got %.17g,%.17g want %s", id, lat, lng, expected[id])
		}
	}
	if err := stored.Err(); err != nil {
		t.Fatal(err)
	}
	slices.Sort(durations)
	successes := len(durations)
	if successes == 0 {
		t.Fatalf("0 successful, %d failed, rows=%d", riders*rounds, rows)
	}
	p95 := durations[int(math.Ceil(0.95*float64(successes)))-1]
	t.Logf("window=%s success=%d failed=%d throughput=%.2f/s mean=%s p95=%s rows=%d final_positions=%d",
		elapsed, successes, riders*rounds-successes, float64(successes)/elapsed.Seconds(), total/time.Duration(successes), p95, rows, atFinalPoint)
	if successes != riders*rounds || rows != riders || atFinalPoint != riders {
		t.Error("unexpected write count")
	}
}

// Exercise the exact production SQL with normal planner settings, using only a test schema.
func TestNearestExplain(t *testing.T) {
	if os.Getenv("LOCATION_BENCHMARK") != "1" {
		t.Skip("opt in with LOCATION_BENCHMARK=1")
	}
	pool := testDB(t)
	ctx := t.Context()
	_, err := pool.Exec(ctx, `
 INSERT INTO users (id,role)
 SELECT lpad(to_hex(i),32,'0')::uuid,'rider' FROM generate_series(1,10000) i;
 INSERT INTO riders(id) SELECT id FROM users;
 INSERT INTO rider_locations(rider_id,position)
 SELECT lpad(to_hex(i+1),32,'0')::uuid,
 ST_SetSRID(ST_MakePoint(77.5946 + (i%100-50)*0.01,12.9716 + (i/100-50)*0.01),4326)::geography
 FROM generate_series(0,9999) i;
 ANALYZE riders;
 ANALYZE rider_locations;`)
	if err != nil {
		t.Fatal(err)
	}
	sql, err := os.ReadFile("../locations/nearest.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, radius := range []float64{5000, 100000} {
		t.Logf("radius %.0f m", radius)
		rows, err := pool.Query(ctx, "EXPLAIN (ANALYZE, BUFFERS) "+string(sql), 77.5946, 12.9716, radius, nil, 10, nil)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var line string
			if err := rows.Scan(&line); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			t.Log(line)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
}
