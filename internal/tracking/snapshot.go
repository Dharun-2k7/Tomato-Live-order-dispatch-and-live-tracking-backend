package tracking

import (
	"context"
	"errors"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
	"github.com/jackc/pgx/v5"
)

type Point struct {
	Lat float64 `json:"lat"`
	Lng float64 `json:"lng"`
}

type Snapshot struct {
	OrderID    string     `json:"order_id"`
	Status     string     `json:"status"`
	RiderID    *string    `json:"rider_id"`
	Location   *Point     `json:"location"`
	ETASeconds *int       `json:"eta_seconds"`
	UpdatedAt  *time.Time `json:"location_updated_at"`
	Stale      bool       `json:"location_stale"`
	ServerTime time.Time  `json:"server_time"`
	// Shared with support. The public SSE wire format stays unchanged.
	RoutePickups    int      `json:"-"`
	RemainingMeters *float64 `json:"-"`
}

// JourneySQL is the common end of the SELECT for SSE, support and operations.
// It deliberately excludes rider movements after delivery or cancellation.
const JourneySQL = `
        l.last_seen_at, plan.pickups, coalesce(plan.meters,
        CASE WHEN o.status='READY' THEN ST_Distance(l.position,r.pickup)+ST_Distance(r.pickup,o.delivery_location)
             WHEN o.status='PICKED_UP' THEN ST_Distance(l.position,o.delivery_location) END)
 FROM orders o JOIN restaurants r ON r.id=o.restaurant_id
 LEFT JOIN rider_locations l ON l.rider_id=o.rider_id AND o.status IN ('READY','PICKED_UP')
 LEFT JOIN LATERAL (
 SELECT sum(ST_Distance(coalesce(prev,l.position),position)) meters,
 count(*) FILTER(WHERE kind='PICKED_UP') pickups
 FROM (SELECT st.kind,st.position,lag(st.position) OVER(ORDER BY st.seq) prev
 FROM delivery_route_stops target JOIN delivery_route_stops st ON st.route_id=target.route_id AND st.seq<=target.seq
 WHERE target.order_id=o.id AND target.kind='DELIVERED'
 AND target.completed_at IS NULL AND target.cancelled_at IS NULL
 AND st.completed_at IS NULL AND st.cancelled_at IS NULL) legs
 ) plan ON true
`

// One statement gives the order, assignment, heartbeat and distances the same view.
// Never join the rider's subsequent movements onto a completed order.
func (g *Gateway) Read(ctx context.Context, id string, actor orders.Actor) (Snapshot, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	select {
	case g.reads <- struct{}{}:
		defer func() { <-g.reads }()
	case <-ctx.Done():
		return Snapshot{}, ctx.Err()
	case <-g.done:
		return Snapshot{}, context.Canceled
	}
	var s Snapshot
	var owner string
	var lat, lng *float64
	err := g.pool.QueryRow(ctx, `
 SELECT o.id,o.customer_id,o.status,o.rider_id,statement_timestamp(),
        ST_Y(l.position::geometry),ST_X(l.position::geometry),`+JourneySQL+`
 WHERE o.id=$1`, id).Scan(&s.OrderID, &owner, &s.Status, &s.RiderID, &s.ServerTime, &lat, &lng, &s.UpdatedAt, &s.RoutePickups, &s.RemainingMeters)
	if errors.Is(err, pgx.ErrNoRows) {
		return Snapshot{}, orders.ErrNotFound
	}
	if err != nil {
		return Snapshot{}, err
	}
	if actor.Role != "admin" && (actor.Role != "customer" || actor.ID != owner) {
		return Snapshot{}, orders.ErrForbidden
	}
	if lat != nil && lng != nil && s.UpdatedAt != nil {
		s.Location = &Point{*lat, *lng}
	}
	s.Estimate(g.eta)
	return s, nil
}

func (s *Snapshot) Estimate(eta ETA) {
	s.ServerTime = s.ServerTime.UTC()
	if s.UpdatedAt != nil {
		utc := s.UpdatedAt.UTC()
		s.UpdatedAt = &utc
	}
	s.Stale = s.RiderID != nil && s.Terminal() == "" && (s.UpdatedAt == nil || s.ServerTime.Sub(*s.UpdatedAt) >= time.Minute)
	if s.Stale || s.RiderID == nil || s.Terminal() != "" {
		s.RemainingMeters = nil
	}
	status := s.Status
	if s.RoutePickups > 0 {
		status = orders.Ready
		eta.PickupSeconds *= s.RoutePickups
	}
	s.ETASeconds = eta.Seconds(status, s.RemainingMeters, s.Stale)
}

func (s Snapshot) Terminal() string {
	switch s.Status {
	case orders.Delivered:
		return "delivered"
	case orders.Cancelled:
		return "cancelled"
	}
	return ""
}

func changed[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a != b
	}
	return *a != *b
}

// Each event carries the complete new state, even when multiple updates coalesced.
func (s Snapshot) Changes(old Snapshot) []string {
	var events []string
	if s.Status != old.Status {
		events = append(events, "status_changed")
	}
	if s.Terminal() == "" {
		if s.RiderID != nil && changed(old.RiderID, s.RiderID) {
			events = append(events, "rider_assigned")
		}
		if s.Stale != old.Stale {
			if s.Stale {
				events = append(events, "rider_offline")
			} else {
				events = append(events, "rider_online")
			}
		}
		if s.Location != nil && (changed(old.UpdatedAt, s.UpdatedAt) || changed(old.Location, s.Location)) {
			events = append(events, "location_updated")
		}
	}
	if changed(old.ETASeconds, s.ETASeconds) {
		events = append(events, "eta_updated")
	}
	if final := s.Terminal(); final != "" {
		events = append(events, final)
	}
	return events
}
