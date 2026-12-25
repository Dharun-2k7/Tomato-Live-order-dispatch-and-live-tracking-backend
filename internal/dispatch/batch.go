package dispatch

import (
	"context"
	"errors"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/tracking"
	"github.com/jackc/pgx/v5"
)

// Matrix indices are rider, P1, D1, P2, D2. First minimum wins ties.
func plan(d []float64, picked bool, b config.Batch, eta tracking.ETA) ([]int, int) {
	distance := func(from, to int) float64 { return d[5*from+to] }
	if len(d) != 25 || distance(1, 3) > float64(b.Pickup) || distance(2, 4) > float64(b.Drop) {
		return nil, 0
	}
	travel := func(m float64, pickups int) int {
		t := eta.Seconds("PICKED_UP", &m, false)
		if t == nil {
			return -1
		}
		return *t + pickups*eta.PickupSeconds
	}
	baseline := travel(distance(0, 1)+distance(1, 2), 1)
	if picked {
		baseline = travel(distance(0, 2), 0)
	}
	if baseline < 0 {
		return nil, 0
	}
	var best []int
	var shortest float64
	var delay int
	for _, path := range [][]int{{1, 2, 3, 4}, {1, 3, 2, 4}, {1, 3, 4, 2}, {3, 4, 1, 2}, {3, 1, 2, 4}, {3, 1, 4, 2}} {
		stops := []int{}
		prev, handling, arrival := 0, 0, 0
		metres := 0.0
		for _, next := range path {
			if picked && next == 1 {
				continue
			}
			stops = append(stops, next)
			metres += distance(prev, next)
			prev = next
			if next%2 == 1 {
				handling++
			}
			if next == 2 {
				arrival = travel(metres, handling)
			}
		}
		if arrival >= 0 && arrival-baseline <= b.Delay && (best == nil || metres < shortest) {
			best, shortest, delay = stops, metres, max(0, arrival-baseline)
		}
	}
	return best, delay
}

// Acceptance already holds the rider lock. Every pickup and release also
// takes it, so we can read the partner without locking orders in reverse.
func (s *Service) tryBatch(ctx context.Context, tx pgx.Tx, rider, id string) error {
	if !s.batch.Enabled {
		return nil
	}
	var old string
	var picked bool
	var distances []float64
	err := tx.QueryRow(ctx, `SELECT partner,picked,
 ARRAY(SELECT ST_Distance(x,y) FROM unnest(points) WITH ORDINALITY a(x,i)
 CROSS JOIN unnest(points) WITH ORDINALITY b(y,j) ORDER BY i,j)
 FROM (SELECT o.id partner,o.status='PICKED_UP' picked,
 ARRAY[l.position,p.pickup,o.delivery_location,q.pickup,n.delivery_location] points
 FROM riders r JOIN rider_locations l ON l.rider_id=r.id
 JOIN assignments a ON a.rider_id=r.id AND a.status='ACTIVE'
 JOIN orders o ON o.id=a.order_id JOIN restaurants p ON p.id=o.restaurant_id
 JOIN orders n ON n.id=$2 AND n.rider_id=r.id JOIN restaurants q ON q.id=n.restaurant_id
 WHERE r.id=$1 AND r.active_deliveries=2 AND o.id<>n.id
 AND o.payment_status='PAID' AND n.payment_status='PAID' AND n.status='READY'
 AND o.status IN ('READY','PICKED_UP')
 AND NOT EXISTS(SELECT FROM delivery_routes WHERE rider_id=r.id AND closed_at IS NULL)) pair`, rider, id).Scan(&old, &picked, &distances)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	stops, delay := plan(distances, picked, s.batch, s.eta)
	if stops == nil {
		return one(ctx, tx, "UPDATE assignments SET batch_rejected=true WHERE order_id=$1", id)
	}
	var route string
	err = tx.QueryRow(ctx, "INSERT INTO delivery_routes(rider_id,first_order,second_order,detour_seconds) VALUES($1,$2,$3,$4) RETURNING id", rider, old, id, delay).Scan(&route)
	if err != nil {
		return err
	}
	for i, n := range stops {
		order, kind := old, "DELIVERED"
		if n > 2 {
			order = id
		}
		if n%2 == 1 {
			kind = "PICKED_UP"
		}
		if err = one(ctx, tx, `INSERT INTO delivery_route_stops(route_id,seq,order_id,kind,position)
 SELECT $1,$2,o.id,$4::text,CASE WHEN $4='PICKED_UP' THEN r.pickup ELSE o.delivery_location END
 FROM orders o JOIN restaurants r ON r.id=o.restaurant_id WHERE o.id=$3`, route, i+1, order, kind); err != nil {
			return err
		}
	}
	return nil
}

func advance(ctx context.Context, tx pgx.Tx, id, status string) error {
	// Separate statements so the remaining-stop check sees the update.
	rows, err := tx.Exec(ctx, `UPDATE delivery_route_stops SET
 completed_at=CASE WHEN kind=$2 THEN clock_timestamp() END,
 cancelled_at=CASE WHEN $2='CANCELLED' THEN clock_timestamp() END
 WHERE order_id=$1 AND (kind=$2 OR $2='CANCELLED') AND completed_at IS NULL AND cancelled_at IS NULL`, id, status)
	if err != nil || rows.RowsAffected() == 0 {
		return err
	}
	return one(ctx, tx, `UPDATE delivery_routes r SET version=version+1,
 closed_at=CASE WHEN NOT EXISTS(SELECT FROM delivery_route_stops WHERE route_id=r.id AND completed_at IS NULL AND cancelled_at IS NULL) THEN clock_timestamp() END
 WHERE id=(SELECT route_id FROM delivery_route_stops WHERE order_id=$1 LIMIT 1) AND closed_at IS NULL`, id)
}
