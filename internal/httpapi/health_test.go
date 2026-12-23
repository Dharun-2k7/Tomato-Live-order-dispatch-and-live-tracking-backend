package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
)

func TestRoutes(t *testing.T) {
	for _, tc := range []struct {
		path         string
		offline      bool
		want         int
		status, code string
	}{
		{"/health", true, 200, "ok", ""},
		{"/ready", false, 200, "ready", ""},
		{"/ready", true, 503, "", "DEPENDENCY_UNAVAILABLE"},
		{"/unknown", true, 404, "", "NOT_FOUND"},
	} {
		t.Run(tc.path+tc.status, func(t *testing.T) {
			called := false
			router := Router(func(ctx context.Context) error {
				called = true
				if _, ok := ctx.Deadline(); !ok {
					t.Error("missing timeout")
				}
				if tc.offline {
					return errors.New("unavailable")
				}
				return nil
			})
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest("GET", tc.path, nil))
			if called != (tc.path == "/ready") {
				t.Error("unexpected dependency check")
			}
			if w.Code != tc.want {
				t.Fatal(w.Code)
			}
			id := w.Header().Get("X-Request-ID")
			if id == "" {
				t.Fatal("missing request ID")
			}
			var body struct {
				Status, Database, PostGIS string
				Error                     struct {
					Code, Message string
					ID            string `json:"request_id"`
				}
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Status != tc.status || body.Error.Code != tc.code {
				t.Fatal(w.Body.String())
			}
			if tc.code != "" && (body.Error.Message == "" || body.Error.ID != id) {
				t.Fatal("bad error envelope")
			}
			if tc.status == "ready" && (body.Database != "connected" || body.PostGIS != "enabled") {
				t.Fatal("bad readiness")
			}
		})
	}
}
