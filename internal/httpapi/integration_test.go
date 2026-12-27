package httpapi

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/database"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/migrations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

// Only the randomly named test schema is dropped. PostGIS must be installed in public.
func testDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run with PostGIS")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal("bad test URL")
	}
	schema := "test_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	cfg.MaxConns = 5
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		pool.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(ctx, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
		pool.Close()
	})
	for _, name := range []string{"002_identities.sql", "003_orders.sql", "004_dispatch.sql", "005_tracking.sql", "006_surge.sql", "007_routes.sql", "008_frontend.sql", "009_storefront.sql"} {
		sql, err := migrations.Files.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = pool.Exec(ctx, string(sql)); err != nil {
			t.Fatal(err)
		}
	}
	if err := database.MigrateRiver(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestIntegration(t *testing.T) {
	pool := testDB(t)
	ctx := context.Background()
	r := Router(pool.Ping)
	if _, err := Mount(r, pool, config.Config{JWTSecret: testKey, EvalEnabled: true}); err != nil {
		t.Fatal(err)
	}
	const register = "/api/auth/register"
	const login = "/api/auth/login"
	const seed = "/api/eval/actors"
	const body = `{"email":"Learner@example.org","password":"test-only-pass","role":"customer"}`
	const credentials = `{"email":"learner@example.org","password":"test-only-pass"}`
	w := request(r, register, body, "")
	if w.Code != 201 || strings.Contains(w.Body.String(), "pass") {
		t.Fatal(w.Code, w.Body.String())
	}
	var user auth.User
	if err := json.Unmarshal(w.Body.Bytes(), &user); err != nil {
		t.Fatal(err)
	}
	var hash string
	if err := pool.QueryRow(ctx, "SELECT password_hash FROM users WHERE id=$1", user.ID).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte("test-only-pass")) != nil {
		t.Fatal("password not bcrypt")
	}
	if request(r, register, strings.ToLower(body), "").Code != 409 {
		t.Error("duplicate")
	}
	for _, bad := range []string{strings.Replace(credentials, "test-only-pass", "test-only-wrong", 1), strings.Replace(credentials, "learner", "missing", 1)} {
		if request(r, login, bad, "").Code != 401 {
			t.Error("invalid credentials")
		}
	}
	w = request(r, login, credentials, "")
	var result struct {
		Token string
		User  auth.User
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &result) != nil || result.User.ID != user.ID || strings.Contains(w.Body.String(), "password") {
		t.Fatal("login failed")
	}
	w = request(r, "/api/auth/me", "", result.Token)
	if w.Code != 200 || !strings.Contains(w.Body.String(), user.ID) {
		t.Fatal("identity mismatch")
	}
	for _, profile := range []string{
		`{"email":"cafe@example.org","password":"test-only-pass","role":"restaurant","pickup":{"lat":0,"lng":0}}`,
		`{"email":"rider@example.org","password":"test-only-pass","role":"rider"}`,
	} {
		if w := request(r, register, profile, ""); w.Code != 201 {
			t.Error("profile", w.Code)
		}
	}
	admin := auth.Credentials{Email: "admin@example.org", Password: "test-only-pass"}
	if _, err := auth.CreateAccount(ctx, pool, auth.Registration{Credentials: admin, Role: "admin"}); err != nil {
		t.Fatal(err)
	}
	if got := request(r, login, strings.Replace(credentials, "learner", "admin", 1), ""); got.Code != 200 || !strings.Contains(got.Body.String(), `"role":"admin"`) {
		t.Fatal("admin login")
	}
	t.Run("concurrent registration", func(t *testing.T) {
		results := make(chan int, 6)
		for range 6 {
			go func() { results <- request(r, register, strings.Replace(body, "Learner", "race", 1), "").Code }()
		}
		counts := map[int]int{}
		for range 6 {
			counts[<-results]++
		}
		if counts[201] != 1 || counts[409] != 5 {
			t.Fatal(counts)
		}
	})
	w = request(r, seed, dataset, "")
	var out auth.Actors
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil || len(out.Riders) != 100 || len(out.Restaurants) != 10 || len(out.Customers) != 200 {
		t.Fatal("actor counts", w.Code)
	}
	seen := map[string]bool{}
	tokens := auth.Tokens{Key: []byte(testKey)}
	for role, actors := range map[string][]auth.Actor{"rider": out.Riders, "customer": out.Customers, "restaurant": out.Restaurants} {
		for _, a := range actors {
			claims, err := tokens.Verify(a.Token)
			if err != nil || claims.Subject != a.ID || claims.Role != role || seen[a.ID] {
				t.Fatal("bad token or repeated ID")
			}
			seen[a.ID] = true
			if role == "rider" && a.Capacity != 2 {
				t.Fatal("capacity")
			}
		}
		if request(r, "/api/auth/me", "", actors[0].Token).Code != 200 {
			t.Fatal("stored identity", role)
		}
	}
	for sql, want := range map[string]int{
		"SELECT count(*) FROM users WHERE email IS NULL":                                                          310,
		"SELECT count(*) FROM restaurants WHERE ST_DWithin(pickup,ST_Point(77.5946,12.9716,4326)::geography,200)": 10,
		"SELECT count(*) FROM riders r JOIN rider_locations l ON r.id=l.rider_id WHERE r.capacity=2 AND last_seen_at>now()-interval '60 seconds' AND ST_DWithin(position,ST_Point(77.5946,12.9716,4326)::geography,200)": 100,
	} {
		var count int
		if err := pool.QueryRow(ctx, sql).Scan(&count); err != nil || count != want {
			t.Fatal(sql, err, count)
		}
	}
	for _, assignment := range []string{"capacity=0", "active_deliveries=-1", "reserved_slots=-1", "active_deliveries=1,reserved_slots=2"} {
		if _, err := pool.Exec(ctx, "UPDATE riders SET "+assignment+" WHERE id=$1", out.Riders[0].ID); err == nil {
			t.Error(assignment)
		}
	}
	if _, err := pool.Exec(ctx, "INSERT INTO riders(id) VALUES ($1)", user.ID); err == nil {
		t.Error("customer given rider profile")
	}
	zero := `{"riders":0,"restaurants":0,"customers":0,"near":{"lat":0,"lng":0},"rider_capacity":3}`
	if got := request(r, seed, zero, "").Body.String(); got != `{"riders":[],"restaurants":[],"customers":[]}` {
		t.Error("empty arrays")
	}
	one := strings.Replace(zero, `"riders":0`, `"riders":1`, 1)
	if got := request(r, seed, one, ""); got.Code != 200 || !strings.Contains(got.Body.String(), `"capacity":3`) {
		t.Fatal("custom capacity")
	}
	// Force failure after the first user insert and verify that the batch rolls back.
	if _, err := pool.Exec(ctx, "ALTER TABLE riders ADD CONSTRAINT test_failure CHECK (capacity<>4)"); err != nil {
		t.Fatal(err)
	}
	if request(r, seed, strings.Replace(one, ":3}", ":4}", 1), "").Code != 500 {
		t.Fatal("expected failure")
	}
	var count int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE email IS NULL").Scan(&count); err != nil || count != 311 {
		t.Fatal("partial dataset", err, count)
	}
}
