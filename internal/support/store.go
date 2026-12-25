// Package support answers questions from authorized, read-only order facts.
package support

import (
	"context"
	"errors"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/tracking"
	"github.com/jackc/pgx/v5"
)

// Each tool uses this same statement snapshot. No data is kept between requests.
type facts struct {
	tracking.Snapshot
	Owner, Payment                          string
	Created                                 time.Time
	StatusAt, PaidAt, AssignedAt, ExpiredAt *time.Time
	Retrying                                bool
	Events                                  []Event
}

const columns = `SELECT o.id,o.customer_id,o.status,o.rider_id,statement_timestamp(),
 o.payment_status,o.created_at, p.created_at, a.created_at,
 (SELECT e.created_at FROM order_events e WHERE e.order_id=o.id
   AND e.event_type='STATUS' AND e.new_status=o.status ORDER BY e.created_at DESC LIMIT 1),
 o.dispatch_backoff>0 AND o.dispatch_after IS NOT NULL,
 CASE WHEN o.status='READY' AND o.rider_id IS NULL THEN
   (SELECT max(f.expires_at) FROM dispatch_offers f WHERE f.order_id=o.id
    AND f.status IN ('EXPIRED','PENDING') AND f.expires_at<=statement_timestamp()) END,`

const joins = tracking.JourneySQL + `
 LEFT JOIN payment_events p ON p.order_id=o.id
 LEFT JOIN assignments a ON a.order_id=o.id AND a.status='ACTIVE'
`

// Only real recorded lifecycle events enter the customer timeline.
const timelineSQL = `(SELECT coalesce(jsonb_agg(jsonb_build_object('event',kind,'at',at_time)
 ORDER BY at_time,kind),'[]'::jsonb) FROM (
  SELECT CASE WHEN e.event_type='STATUS' THEN e.new_status::text ELSE 'RIDER_ASSIGNED' END AS kind,
         e.created_at AS at_time
    FROM order_events e WHERE e.order_id=o.id AND e.event_type IN ('STATUS','OFFER_ACCEPTED')
  UNION ALL SELECT 'PAYMENT_CONFIRMED', p.created_at WHERE p.created_at IS NOT NULL
 ) history),`

func (s *Service) scan(row pgx.Row) (facts, error) {
	var f facts
	err := row.Scan(&f.OrderID, &f.Owner, &f.Status, &f.RiderID, &f.ServerTime,
		&f.Payment, &f.Created, &f.PaidAt, &f.AssignedAt, &f.StatusAt, &f.Retrying, &f.ExpiredAt,
		&f.Events, &f.UpdatedAt, &f.RoutePickups, &f.RemainingMeters)
	if err != nil {
		return facts{}, err
	}
	f.Estimate(s.eta)
	return f, nil
}

func (s *Service) read(ctx context.Context, id string, actor orders.Actor) (facts, error) {
	// Read again after tool selection. A payment or delivery may have committed meanwhile.
	f, err := s.scan(s.pool.QueryRow(ctx, columns+timelineSQL+joins+" WHERE o.id=$1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return facts{}, orders.ErrNotFound
	}
	if err != nil {
		return facts{}, err
	}
	if actor.Role != "admin" && (actor.Role != "customer" || actor.ID != f.Owner) {
		return facts{}, orders.ErrForbidden
	}
	return f, nil
}

type Report struct {
	OrderID    string     `json:"order_id"`
	Status     string     `json:"status"`
	Created    time.Time  `json:"created_at"`
	StatusAt   *time.Time `json:"status_at"`
	PaidAt     *time.Time `json:"paid_at"`
	AssignedAt *time.Time `json:"assigned_at"`
	LastPing   *time.Time `json:"location_updated_at"`
	ETA        *int       `json:"eta_seconds"`
	ExpiredAt  *time.Time `json:"last_offer_expired_at"`
	AsOf       time.Time  `json:"as_of"`
	Delay
}
type Page struct {
	Items []Report `json:"delays"`
	Next  string   `json:"next_cursor,omitempty"`
}

// Keyset pagination uses orders_pkey. Bound work even for a rare filter.
// The cursor refers to the last scanned order, including skipped classifications.
func (s *Service) Delays(ctx context.Context, actor orders.Actor, cursor, filter string, limit int) (Page, error) {
	if actor.Role != "admin" {
		return Page{}, orders.ErrForbidden
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	scanLimit := limit
	if filter != "" {
		scanLimit = 200
	}
	sql := columns + "NULL::jsonb," + joins
	args := []any{scanLimit + 1}
	if cursor != "" {
		sql += " WHERE o.id>$2"
		args = append(args, cursor)
	}
	rows, err := s.pool.Query(ctx, sql+" ORDER BY o.id LIMIT $1", args...)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	page := Page{Items: []Report{}}
	last := ""
	for scanned := 0; rows.Next(); scanned++ {
		if len(page.Items) == limit || scanned == scanLimit {
			page.Next = last
			break
		}
		f, err := s.scan(rows)
		if err != nil {
			return Page{}, err
		}
		last = f.OrderID
		d := classify(f, s.thresholds)
		if filter != "" && filter != d.Classification {
			continue
		}
		page.Items = append(page.Items, Report{OrderID: f.OrderID, Status: f.Status, Created: f.Created, StatusAt: f.StatusAt,
			PaidAt: f.PaidAt, AssignedAt: f.AssignedAt, LastPing: f.UpdatedAt, ETA: f.ETASeconds, ExpiredAt: f.ExpiredAt, AsOf: f.ServerTime, Delay: d})
	}
	return page, rows.Err()
}
