package httpapi

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/locations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func locationLab(t *testing.T, n int) (*pgxpool.Pool, http.Handler, auth.Actors) {
	t.Helper()
	pool := testDB(t)
	router := orderRouter(t, pool)
	raw := fmt.Sprintf(`{"riders":%d,"restaurants":1,"customers":1,"near":{"lat":12.9716,"lng":77.5946},"rider_capacity":2}`, n)
	w := request(router, "/api/eval/actors", raw, "")
	expect(t, w, 200)
	var actors auth.Actors
	if err := json.Unmarshal(w.Body.Bytes(), &actors); err != nil || len(actors.Riders) != n {
		t.Fatal("seed failed", err)
	}
	return pool, router, actors
}

func locationPath(id string) string { return "/api/riders/" + id + "/location" }

func TestLocationEndpoint(t *testing.T) {
	pool, r, a := locationLab(t, 2)
	rider := a.Riders[0]
	path := locationPath(rider.ID)
	const valid = `{"lat":12.9716,"lng":77.5946}`
	expect(t, request(r, path, valid, ""), 401)
	expect(t, request(r, path, valid, "expired-or-invalid"), 401)
	for _, token := range []string{a.Customers[0].Token, a.Restaurants[0].Token, a.Riders[1].Token} {
		expect(t, request(r, path, valid, token), 403)
	}
	expect(t, request(r, locationPath(a.Customers[0].ID), valid, a.Customers[0].Token), 403)
	missing := uuid.NewString()
	token, err := (auth.Tokens{Key: []byte(testKey)}).Issue(missing, "rider")
	if err != nil {
		t.Fatal(err)
	}
	expect(t, request(r, locationPath(missing), valid, token), 404)
	expect(t, request(r, path, "", rider.Token), 404)
	for _, body := range []string{"{}", `{"lat":1}`, `{"lng":1}`, `{"lat":null,"lng":0}`,
		`{"lat":-91,"lng":0}`, `{"lat":91,"lng":0}`, `{"lat":0,"lng":181}`, `{"lat":0,"lng":-181}`} {
		expect(t, request(r, path, body, rider.Token), 422)
	}
	for _, body := range []string{"{", `{"lat":NaN,"lng":0}`, `{"lat":0,"lng":Infinity}`, `{"lat":1e999,"lng":0}`, `{"lat":"1","lng":2}`, `{"lat":0,"lng":0,"updated_at":"tomorrow"}`} {
		expect(t, request(r, path, body, rider.Token), 400)
	}
	for _, point := range [][2]float64{{0, 0}, {90, 180}, {-90, -180}, {12.9716, 77.5946}} {
		body := fmt.Sprintf(`{"lat":%f,"lng":%f}`, point[0], point[1])
		w := request(r, path, body, rider.Token)
		expect(t, w, 200)
		var update locations.Update
		if err := json.Unmarshal(w.Body.Bytes(), &update); err != nil || update.RiderID != rider.ID || !update.Updated || update.UpdatedAt == nil {
			t.Fatal(w.Body.String())
		}
		var ok bool
		err := pool.QueryRow(t.Context(), `
 SELECT count(*)=1 AND bool_and(ST_Y(position::geometry)=$2 AND ST_X(position::geometry)=$3
 AND last_seen_at=$4 AND last_seen_at BETWEEN statement_timestamp()-interval '10 seconds' AND statement_timestamp())
 FROM rider_locations WHERE rider_id=$1`, rider.ID, point[0], point[1], *update.UpdatedAt).Scan(&ok)
		if err != nil || !ok {
			t.Fatal("incorrect latest row", point, err)
		}
	}
}

func TestConcurrentLocations(t *testing.T) {
	pool, r, a := locationLab(t, 1)
	rider := a.Riders[0]
	path := locationPath(rider.ID)
	// Record each ping's input alongside its server timestamp.
	type sample struct {
		lat      int
		response *httptest.ResponseRecorder
	}
	start := make(chan struct{})
	results := make(chan sample, 40)
	for i := range 40 {
		go func() {
			<-start
			body := fmt.Sprintf(`{"lat":%d,"lng":0}`, i)
			results <- sample{i, request(r, path, body, rider.Token)}
		}()
	}
	close(start)
	var latest time.Time
	var lat int
	for range 40 {
		ping := <-results
		expect(t, ping.response, 200)
		var u locations.Update
		if err := json.Unmarshal(ping.response.Body.Bytes(), &u); err != nil {
			t.Fatal(err)
		}
		if u.Updated && u.UpdatedAt == nil {
			t.Fatal("applied ping lacks timestamp")
		}
		if u.Updated && u.UpdatedAt.After(latest) {
			latest = *u.UpdatedAt
			lat = ping.lat
		}
	}
	var count int
	err := pool.QueryRow(t.Context(), "SELECT count(*) FROM rider_locations WHERE rider_id=$1 AND last_seen_at=$2 AND ST_Y(position::geometry)=$3", rider.ID, latest, lat).Scan(&count)
	if err != nil || count != 1 {
		t.Fatal("latest ping lost", err)
	}
	// Reproduce the losing branch deterministically, even on machines that serialize all requests.
	_, err = pool.Exec(t.Context(), "UPDATE rider_locations SET last_seen_at=statement_timestamp()+interval '1 minute' WHERE rider_id=$1", rider.ID)
	if err != nil {
		t.Fatal(err)
	}
	w := request(r, path, `{"lat":-1,"lng":1}`, rider.Token)
	expect(t, w, 200)
	var skipped locations.Update
	if json.Unmarshal(w.Body.Bytes(), &skipped) != nil || skipped.Updated || skipped.UpdatedAt != nil {
		t.Fatal(w.Body.String())
	}
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM rider_locations WHERE ST_Y(position::geometry)=$1", lat).Scan(&count); err != nil || count != 1 {
		t.Fatal("stale write overwrote row", err)
	}
}

func TestLocationFreshness(t *testing.T) {
	pool, r, a := locationLab(t, 4)
	ctx := t.Context()
	ids := a.Riders
	// The fourth rider has no location yet.
	if _, err := pool.Exec(ctx, "DELETE FROM rider_locations WHERE rider_id=$1", ids[3].ID); err != nil {
		t.Fatal(err)
	}
	// A transaction-local view evaluates the fixture ages and the production
	// cutoff at the exact same statement timestamp, without timing sleeps.
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE ages (id uuid PRIMARY KEY, age_seconds int)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, "INSERT INTO ages VALUES ($1,59),($2,60),($3,61)", ids[0].ID, ids[1].ID, ids[2].ID)
	if err != nil {
		t.Fatal(err)
	}
	_, err = tx.Exec(ctx, `CREATE TEMP VIEW rider_locations AS
		SELECT rider_id, position, statement_timestamp() - age_seconds * interval '1 second' AS last_seen_at
		FROM rider_locations JOIN ages ON id=rider_id`)
	if err != nil {
		t.Fatal(err)
	}
	q := locations.Search{Lat: 12.9716, Lng: 77.5946}
	found, err := locations.Nearest(ctx, tx, q)
	if err != nil || len(found) != 1 || found[0].RiderID != ids[0].ID {
		t.Fatalf("freshness: %+v %v", found, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE rider_locations SET last_seen_at=statement_timestamp()-interval '61 seconds'"); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{1, 2, 3} {
		expect(t, request(r, locationPath(ids[i].ID), `{"lat":12.9716,"lng":77.5946}`, ids[i].Token), 200)
		found, err = locations.Nearest(ctx, pool, q)
		if err != nil || len(found) != i {
			t.Fatal("recovery or first ping failed", i, found, err)
		}
	}
}

func TestNearestRiders(t *testing.T) {
	pool, r, a := locationLab(t, 8)
	ctx := t.Context()
	ids := a.Riders
	// At the equator 0.001 degrees of longitude is approximately 111.32 metres.
	for i, lng := range []float64{0.002, 0.001, 0.001, 0, 0, 0, 0.05, 0} {
		w := request(r, locationPath(ids[i].ID), fmt.Sprintf(`{"lat":0,"lng":%f}`, lng), ids[i].Token)
		expect(t, w, 200)
	}
	_, err := pool.Exec(ctx, `
 UPDATE riders SET
 reserved_slots=CASE id WHEN $1 THEN 2 WHEN $2 THEN 1 ELSE 0 END,
 active_deliveries=CASE id WHEN $3 THEN 2 WHEN $2 THEN 1 WHEN $4 THEN 1 ELSE 0 END`, ids[3].ID, ids[4].ID, ids[5].ID, ids[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "UPDATE rider_locations SET last_seen_at=now()-interval '61 seconds' WHERE rider_id=$1", ids[7].ID); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	check := func(q locations.Search, want ...string) []locations.Candidate {
		t.Helper()
		found, err := locations.Nearest(ctx, tx, q)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, c := range found {
			got = append(got, c.RiderID)
		}
		if !slices.Equal(got, want) {
			t.Fatalf("got %v want %v", got, want)
		}
		return found
	}
	tied := []string{ids[1].ID, ids[2].ID}
	slices.Sort(tied)
	found := check(locations.Search{}, tied[0], tied[1], ids[0].ID)
	if math.Abs(found[0].DistanceMeters-111.32) > 0.1 {
		t.Fatal("expected metres", found)
	}
	check(locations.Search{Limit: 1}, tied[0])
	check(locations.Search{RadiusMeters: 110})
	check(locations.Search{RadiusMeters: 150}, tied...)
	check(locations.Search{RadiusMeters: 6000, Exclude: []uuid.UUID{uuid.MustParse(tied[0]), uuid.MustParse(ids[0].ID)}}, tied[1], ids[6].ID)
	var slots int
	if err = tx.QueryRow(ctx, "SELECT sum(reserved_slots) FROM riders").Scan(&slots); err != nil || slots != 3 {
		t.Fatal("read changed capacity", err)
	}
}

func TestLatestLocationForOrder(t *testing.T) {
	l := setupOrders(t)
	ctx := t.Context()
	id := l.create(t)
	store := locations.Store{Pool: l.pool}
	if _, err := store.LatestForOrder(ctx, id); !errors.Is(err, pgx.ErrNoRows) {
		t.Fatal("unexpected snapshot", err)
	}
	// The isolated fixture links a rider until Phase 5 implements assignment.
	if _, err := l.pool.Exec(t.Context(), "UPDATE orders SET rider_id=$1 WHERE id=$2", l.rider.ID, id); err != nil {
		t.Fatal(err)
	}
	expect(t, request(l.api, locationPath(l.rider.ID), `{"lat":17.5,"lng":75.25}`, l.rider.Token), 200)
	p, err := store.LatestForOrder(ctx, id)
	if err != nil || p.RiderID != l.rider.ID || p.Lat != 17.5 || p.Lng != 75.25 || p.UpdatedAt.IsZero() {
		t.Fatal(p, err)
	}
}
