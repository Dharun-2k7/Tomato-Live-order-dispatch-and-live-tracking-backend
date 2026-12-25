package support

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/tracking"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct {
	pool        *pgxpool.Pool
	eta         tracking.ETA
	thresholds  config.Thresholds
	timeout     time.Duration
	provider    Provider
	unavailable string
	slots       chan struct{}
}

func New(pool *pgxpool.Pool, c config.Config, provider Provider, unavailable string) *Service {
	if c.Delays.Restaurant == 0 {
		c.Delays = config.DefaultThresholds()
	}
	if c.AI.Timeout <= 0 {
		c.AI.Timeout = 8 * time.Second
	}
	return &Service{pool: pool, eta: tracking.ETA{SpeedKMH: c.SpeedKMH, RoadFactor: c.RoadFactor, PickupSeconds: c.PickupSeconds},
		thresholds: c.Delays, timeout: c.AI.Timeout, provider: provider, unavailable: unavailable, slots: make(chan struct{}, 2)}
}

// LocalOnly copies the service for one request without changing other callers.
func (s Service) LocalOnly() *Service {
	s.provider = nil
	s.unavailable = "local_only"
	return &s
}

func (s *Service) choose(ctx context.Context, question string) (selection, string) {
	safe := safeQuestion(question)
	if safe == "" {
		return selection{}, "private_or_unsafe"
	}
	if !relevant(safe) {
		return selection{}, "unrelated"
	}
	fallback := intent(safe)
	if s.provider == nil {
		return fallback, s.unavailable
	}
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	default:
		return fallback, "busy"
	}
	ctx, cancel := context.WithTimeout(ctx, s.timeout)
	defer cancel()
	calls, err := s.provider.Select(ctx, safe)
	switch {
	case ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded):
		return fallback, "timeout"
	case errors.Is(err, errQuota):
		return fallback, "quota"
	case errors.Is(err, errInvalid):
		return fallback, "invalid_response"
	case err != nil:
		return fallback, "unavailable"
	case len(calls) != 1:
		return fallback, "call_count"
	}
	choice, ok := validateCall(calls[0])
	if !ok {
		return fallback, "invalid_call"
	}
	if !appropriate(fallback, choice) {
		return fallback, "irrelevant_call"
	}
	return choice, ""
}

func appropriate(local, model selection) bool {
	if local == model {
		return true
	}
	// Broad progress questions can ask for the actual trip or recorded history.
	if local.Topic == "status" {
		return model.Topic == "where" || model.Topic == "history"
	}
	if local.Tool == locationTool && model.Tool == locationTool {
		return true
	}
	return false
}

func (s *Service) Ask(ctx context.Context, actor orders.Actor, id, question, requestID string) (Response, error) {
	if actor.Role != "admin" && actor.Role != "customer" {
		return Response{}, orders.ErrForbidden
	}
	// Get releases the connection before any external call.
	if _, err := (orders.Store{Pool: s.pool}).Get(ctx, id, actor); err != nil {
		return Response{}, err
	}
	start := time.Now()
	choice, category := s.choose(ctx, question)
	source := "gemini"
	if category != "" || s.provider == nil {
		source = "fallback"
	}
	slog.Info("support selection", "request_id", requestID, "tool", choice.Tool, "provider_ms", time.Since(start).Milliseconds(), "source", source, "fallback", source == "fallback", "error_category", category)
	readCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	f, err := s.read(readCtx, id, actor)
	if err != nil {
		return Response{}, err
	}
	return render(f, choice, classify(f, s.thresholds), source), nil
}
