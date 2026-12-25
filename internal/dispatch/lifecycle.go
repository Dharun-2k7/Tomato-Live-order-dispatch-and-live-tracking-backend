package dispatch

import (
	"context"
	"errors"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
	"github.com/jackc/pgx/v5"
)

// OnTransition runs inside the order transaction, with the order already locked.
func (s *Service) OnTransition(ctx context.Context, tx pgx.Tx, before, after orders.Order) error {
	switch after.Status {
	case orders.Ready:
		return s.enqueue(ctx, tx, after.ID, time.Time{})
	case orders.Cancelled:
		var rider string
		err := tx.QueryRow(ctx, `UPDATE dispatch_offers SET status='CANCELLED'
   WHERE order_id=$1 AND status='PENDING' RETURNING rider_id`, after.ID).Scan(&rider)
		if err == nil {
			return releaseReserved(ctx, tx, rider)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if before.RiderID == nil {
			return nil
		}
	case orders.PickedUp:
		if err := one(ctx, tx, "SELECT id FROM riders WHERE id=$1 FOR UPDATE", before.RiderID); err != nil {
			return err
		}
		return advance(ctx, tx, after.ID, after.Status)
	case orders.Delivered:
		// Close the accepted assignment below.
	default:
		return nil
	}
	if err := one(ctx, tx, `UPDATE riders SET active_deliveries=active_deliveries-1
   WHERE id=$1 AND active_deliveries>0`, before.RiderID); err != nil {
		return err
	}
	if err := one(ctx, tx, `UPDATE assignments SET status=$3,closed_at=clock_timestamp()
  WHERE order_id=$1 AND rider_id=$2 AND status='ACTIVE'`, after.ID, before.RiderID, after.Status); err != nil {
		return err
	}
	return advance(ctx, tx, after.ID, after.Status)
}
