package httpapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const testKey = "test-key-only-0123456789abcdef0123456789abcdef"
const dataset = `{"riders":100,"restaurants":10,"customers":200,"near":{"lat":12.9716,"lng":77.5946},"rider_capacity":2}`

func request(r http.Handler, path, body, token string) *httptest.ResponseRecorder {
	method := "GET"
	if body != "" {
		method = "POST"
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func TestAuthorization(t *testing.T) {
	r := Router(func(context.Context) error { return nil })
	tokens := auth.Tokens{Key: []byte(testKey)}
	id := uuid.NewString()
	rider, _ := tokens.Issue(id, "rider")
	customer, _ := tokens.Issue(id, "customer")
	other := auth.Tokens{Key: []byte("different-key-used-for-test-only")}
	untrusted, _ := other.Issue(id, "rider")
	r.GET("/test/:id", authenticate(tokens), requireRole("rider"), requireOwner("id"), func(c *gin.Context) { c.Status(200) })
	for _, tc := range []struct {
		id, token string
		status    int
	}{
		{id, rider, 200},
		{id, "", 401},
		{id, "bad", 401},
		{id, untrusted, 401},
		{id, customer, 403},
		{uuid.NewString(), rider, 403},
	} {
		w := request(r, "/test/"+tc.id, "", tc.token)
		if w.Code != tc.status {
			t.Errorf("got %d want %d", w.Code, tc.status)
		}
	}
}

func TestDocsAndValidation(t *testing.T) {
	// River requires a pool at construction. No validation case opens a connection.
	pool, err := pgxpool.New(t.Context(), "postgres://localhost:1/unused?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	r := Router(func(context.Context) error { return nil })
	if _, err = Mount(r, pool, config.Config{JWTSecret: testKey}); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/docs", "/docs/openapi.yaml", "/docs/swagger-ui.css", "/docs/swagger-ui-bundle.js"} {
		w := request(r, path, "", "")
		if w.Code != 200 || w.Body.Len() == 0 {
			t.Error(path, w.Code)
		}
	}
	if request(r, "/api/eval/actors", dataset, "").Code != 404 {
		t.Error("evaluation enabled by default")
	}
	if request(r, "/api/auth/me", "", "").Code != 401 {
		t.Error("missing token accepted")
	}
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{"email":"user@example.org","password":"test-pass","role":"admin"}`, 422},
		{`{"email":"user@example.org","password":"test-pass","role":"restaurant"}`, 422},
		{`{"email":"bad","role":"customer","password":"short"}`, 422},
		{`{"extra":true}`, 400}, {`{}` + `{}`, 400}, {"{", 400},
	} {
		w := request(r, "/api/auth/register", tc.body, "")
		if w.Code != tc.status {
			t.Errorf("%s: got %d", tc.body, w.Code)
		}
	}
	enabled := Router(func(context.Context) error { return nil })
	if _, err = Mount(enabled, pool, config.Config{JWTSecret: testKey, EvalEnabled: true}); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		"{}", strings.Replace(dataset, "100", "-1", 1), strings.Replace(dataset, "100", "1001", 1),
		strings.Replace(dataset, "12.9716", "91", 1), strings.Replace(dataset, "77.5946", "181", 1),
		strings.Replace(dataset, `"lat":12.9716,`, "", 1), strings.Replace(dataset, ":2}", ":0}", 1),
	} {
		if w := request(enabled, "/api/eval/actors", body, ""); w.Code != 422 {
			t.Error(body, w.Code)
		}
	}
}
