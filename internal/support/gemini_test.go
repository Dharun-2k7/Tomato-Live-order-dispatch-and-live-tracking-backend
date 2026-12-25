package support

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"google.golang.org/genai"
)

func TestProviderSettings(t *testing.T) {
	for _, tc := range []struct {
		ai     config.AI
		reason string
	}{
		{config.AI{}, "disabled"},
		{config.AI{Enabled: true, Provider: "other"}, "unsupported_provider"},
		{config.AI{Enabled: true, Provider: "gemini", Model: "other"}, "unsupported_model"},
		{config.AI{Enabled: true, Provider: "gemini", Model: config.FreeModel}, "missing_key"},
	} {
		p, reason := NewProvider(tc.ai)
		s := New(nil, config.Config{}, p, reason)
		choice, category := s.choose(t.Context(), "Why is it late?")
		if p != nil || category != tc.reason || choice.Tool != delayTool {
			t.Fatal(tc.reason, choice, category)
		}
	}
}

// This is a local SDK contract test. No requests go to Google.
func TestSDKSelection(t *testing.T) {
	for _, tc := range []struct {
		name           string
		code           int
		body, category string
	}{
		{"invented text", 200, `{"candidates":[{"finishReason":"STOP","content":{"role":"model","parts":[{"text":"Your order is DELIVERED. Payment succeeded."},{"functionCall":{"name":"get_rider_location_and_eta","args":{"topic":"where"}}}]}}]}`, ""},
		{"quota", 429, `{"error":{"code":429,"message":"quota","status":"RESOURCE_EXHAUSTED"}}`, "quota"},
		{"malformed", 200, `{"candidates":`, "unavailable"},
		{"empty", 200, `{"candidates":[]}`, "invalid_response"},
		{"text only", 200, `{"candidates":[{"finishReason":"STOP","content":{"parts":[{"text":"DELIVERED"}]}}]}`, "call_count"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				var request struct {
					Contents []struct{ Parts []struct{ Text string } }
					Tools    []struct {
						FunctionDeclarations []struct {
							Name       string
							Parameters struct{ Required []string }
						}
					}
					ToolConfig struct{ FunctionCallingConfig struct{ Mode string } }
				}
				if r.Method != "POST" || !strings.HasSuffix(r.URL.Path, config.FreeModel+":generateContent") ||
					json.NewDecoder(r.Body).Decode(&request) != nil || len(request.Contents) != 1 || len(request.Contents[0].Parts) != 1 ||
					request.Contents[0].Parts[0].Text != "where is my order" || request.ToolConfig.FunctionCallingConfig.Mode != "ANY" ||
					len(request.Tools) != 1 || len(request.Tools[0].FunctionDeclarations) != 4 {
					t.Error("unexpected SDK request")
				} else {
					for i, d := range request.Tools[0].FunctionDeclarations {
						if d.Name != tools[i].name || len(d.Parameters.Required) != 1 || d.Parameters.Required[0] != "topic" {
							t.Error("wrong schema")
						}
					}
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte(tc.body))
			}))
			defer server.Close()
			p, reason := newGemini(config.AI{Model: config.FreeModel, APIKey: "local-test-only"}, genai.HTTPOptions{BaseURL: server.URL})
			if p == nil {
				t.Fatal(reason)
			}
			s := New(nil, config.Config{}, p, reason)
			sel, category := s.choose(t.Context(), "Alice, where is my order?")
			if hits.Load() != 1 || category != tc.category || sel != (selection{locationTool, "where"}) {
				t.Fatal(hits.Load(), category, sel)
			}
			f := facts{Payment: "PENDING"}
			f.Status = "PLACED"
			out := render(f, sel, classify(f, s.thresholds), "test")
			if out.Status != "PLACED" || out.DelayReason != paymentPending || strings.Contains(out.Answer, "DELIVERED") || strings.Contains(out.Answer, "succeeded") {
				t.Fatal(out)
			}
		})
	}
}

type selector func(context.Context, string) ([]Call, error)

func (fn selector) Select(ctx context.Context, q string) ([]Call, error) { return fn(ctx, q) }

func TestBoundedFallback(t *testing.T) {
	valid := Call{delayTool, map[string]any{"topic": "delay"}}
	for category, fn := range map[string]selector{
		"timeout":     func(ctx context.Context, _ string) ([]Call, error) { <-ctx.Done(); return nil, ctx.Err() },
		"unavailable": func(context.Context, string) ([]Call, error) { return nil, errors.New("network failure") },
		"call_count":  func(context.Context, string) ([]Call, error) { return []Call{valid, valid}, nil },
		"invalid_call": func(context.Context, string) ([]Call, error) {
			return []Call{{delayTool, map[string]any{"topic": "traffic"}}}, nil
		},
		"busy": func(context.Context, string) ([]Call, error) { t.Fatal("capacity exceeded"); return nil, nil },
	} {
		s := New(nil, config.Config{AI: config.AI{Timeout: 50 * time.Millisecond}}, fn, "")
		if category == "busy" {
			for range cap(s.slots) {
				s.slots <- struct{}{}
			}
		}
		got, reason := s.choose(t.Context(), "Why is my order late?")
		if got != (selection{delayTool, "delay"}) || reason != category {
			t.Fatal(category, got, reason)
		}
	}
}

func TestTopics(t *testing.T) {
	for q, want := range map[string]selection{
		"Has the shop accepted my meal?":    {timelineTool, "accepted"},
		"Is my meal cooked?":                {timelineTool, "ready"},
		"Could you track my order?":         {locationTool, "where"},
		"Where is the courier?":             {locationTool, "rider"},
		"Is the driver online?":             {locationTool, "offline"},
		"How long will it take?":            {locationTool, "eta"},
		"Has the driver collected it?":      {timelineTool, "pickup"},
		"Has my delivery arrived?":          {timelineTool, "delivered"},
		"Why was my order canceled?":        {timelineTool, "cancellation"},
		"Have you found a driver?":          {statusTool, "assignment"},
		"Was I charged?":                    {statusTool, "payment"},
		"Why is delivery taking so long?":   {delayTool, "delay"},
		"Why is it late?":                   {delayTool, "delay"},
		"What time is it?":                  {},
		"Bearer secret. Where is my order?": {},
	} {
		s := New(nil, config.Config{}, nil, "missing_key")
		got, _ := s.choose(t.Context(), q)
		if got != want {
			t.Errorf("%s got %+v want %+v", q, got, want)
		}
		if want.Tool != "" {
			if valid, ok := validateCall(Call{want.Tool, map[string]any{"topic": want.Topic}}); !ok || valid != want {
				t.Error(q)
			}
		}
	}
}

func TestGeminiLive(t *testing.T) {
	if os.Getenv("GEMINI_LIVE_TEST") != "1" {
		t.Skip("opt in with GEMINI_LIVE_TEST=1 and an unbilled test key")
	}
	key := strings.TrimSpace(os.Getenv("GEMINI_API_KEY"))
	if key == "" {
		t.Skip("GEMINI_API_KEY missing")
	}
	p, reason := NewProvider(config.AI{Enabled: true, Provider: "gemini", Model: config.FreeModel, APIKey: key})
	if p == nil {
		t.Fatal(reason)
	}
	s := New(nil, config.Config{}, p, reason)
	selected, category := s.choose(t.Context(), "Why is my order late?")
	if category != "" || selected.Tool != delayTool {
		t.Fatalf("live selection failed (%s)", category)
	}
}
