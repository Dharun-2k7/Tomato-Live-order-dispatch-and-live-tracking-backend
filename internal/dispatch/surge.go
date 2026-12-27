package dispatch

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

type Pressure struct {
	Latitude  float64 `json:"lat"`
	Longitude float64 `json:"lng"`
	Zone      int     `json:"zone_meters"`
	Radius    float64 `json:"effective_radius_meters"`
	Waiting   int     `json:"waiting_orders"`
	Riders    int     `json:"eligible_riders"`
	Slots     int64   `json:"available_capacity"`
	Score     float64 `json:"surge_score"`
	Level     string  `json:"classification"`
	Policy    string  `json:"policy"`
	RetryCap  int     `json:"retry_cap_seconds"`
	Capped    bool    `json:"capped"`
}

// Use the same statement snapshot for both counts. Query only after an
// unsuccessful search, or on the admin endpoint. Spatial predicates use GiST.
const pressureSQL = `WITH center AS (SELECT ST_Point($1,$2,4326)::geography AS p),
 waiting AS (
 SELECT o.id FROM center,restaurants r JOIN orders o ON o.restaurant_id=r.id
 JOIN users u ON u.id=r.id WHERE u.dispatch_pool IS NOT DISTINCT FROM $4::uuid AND ST_DWithin(r.pickup,center.p,$3)
 AND o.status='READY' AND o.payment_status='PAID' AND o.rider_id IS NULL
 AND NOT EXISTS (SELECT FROM dispatch_offers f WHERE f.order_id=o.id AND f.status='PENDING' AND f.expires_at>statement_timestamp())
 LIMIT 5001
 ), supply AS (
 SELECT r.capacity-r.reserved_slots-r.active_deliveries AS free
 FROM center,rider_locations l JOIN riders r ON r.id=l.rider_id
 JOIN users u ON u.id=r.id WHERE u.dispatch_pool IS NOT DISTINCT FROM $4::uuid AND ST_DWithin(l.position,center.p,$3) AND l.last_seen_at>statement_timestamp()-interval '60 seconds'
 AND r.capacity>r.reserved_slots+r.active_deliveries
 LIMIT 5001
 )
 SELECT (SELECT count(*) FROM waiting),count(*),coalesce(sum(free),0) FROM supply`

type queryRow interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

func (s *Service) Surge(ctx context.Context, lat, lng float64) (Pressure, error) {
	return s.pressure(ctx, s.pool, lat, lng, nil)
}

func (s *Service) RegisteredSurge(ctx context.Context, lat, lng float64) (Pressure, error) {
	// Matches the registered-account pool in 009_storefront.sql.
	pool := "00000000-0000-4000-8000-000000000002"
	return s.pressure(ctx, s.pool, lat, lng, &pool)
}
func (s *Service) pressure(ctx context.Context, q queryRow, lat, lng float64, workspace *string) (Pressure, error) {
	p := Pressure{Latitude: lat, Longitude: lng, Zone: min(int(s.radius), s.surge.Zone), Radius: s.radius}
	err := q.QueryRow(ctx, pressureSQL, lng, lat, p.Zone, workspace).Scan(&p.Waiting, &p.Riders, &p.Slots)
	if err != nil {
		return Pressure{}, err
	}
	p.Capped = p.Waiting > 5000 || p.Riders > 5000
	p.Score = float64(p.Waiting) / float64(max(int64(1), p.Slots))
	p.Policy, p.RetryCap = "exponential", 16
	switch {
	case p.Capped:
		p.Level = "CAPPED"
	case p.Waiting > 0 && p.Slots == 0:
		p.Level = "NO_SUPPLY"
	case p.Score > s.surge.High:
		p.Level = "HIGH"
	case p.Score >= s.surge.Moderate:
		p.Level = "MODERATE"
	default:
		p.Level = "NORMAL"
	}
	switch {
	case !s.surge.Enabled:
		p.Policy = "disabled"
	case p.Level == "NO_SUPPLY" || p.Level == "HIGH":
		p.Policy, p.RetryCap = "fast_retry", 1
	case p.Level == "MODERATE":
		p.Policy, p.RetryCap = "short_retry", 4
	}
	return p, nil
}

// Keep round exclusions intact. Older requests get both an earlier retry and
// River priority 1, ahead of priority-3 fresh work when surge is enabled.
func (s *Service) retry(ctx context.Context, tx pgx.Tx, p pickup, delay int) error {
	priority, accelerated := 0, 0
	if s.surge.Enabled {
		priority = 3
		stats, err := s.pressure(ctx, tx, p.lat, p.lng, p.workspace)
		if err != nil {
			return err
		}
		if stats.Policy == "short_retry" || stats.Policy == "fast_retry" {
			delay = min(delay, stats.RetryCap)
			priority = 2
			accelerated = 1
		}
		if p.age >= float64(s.surge.Age) {
			priority = 1
			delay = 1
		}
	}
	var due time.Time
	err := tx.QueryRow(ctx, `UPDATE orders SET dispatch_round=$2,dispatch_backoff=least(dispatch_backoff+1,4),
 dispatch_after=clock_timestamp()+$3*interval '1 second', surge_retries=surge_retries+$4
 WHERE id=$1 RETURNING dispatch_after`, p.id, p.round, delay, accelerated).Scan(&due)
	if err != nil {
		return err
	}
	_, err = s.Client.InsertTx(ctx, tx, dispatchArgs{p.id}, &river.InsertOpts{ScheduledAt: due, Priority: priority})
	return err
}
