package dispatch

import (
	"context"
	"errors"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/database"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

type Offer struct {
	ID      string `json:"offer_id"`
	OrderID string `json:"order_id"`
}

var (
	ErrMissing     = errors.New("offer not found")
	ErrOwner       = errors.New("offer belongs to another rider")
	ErrExpired     = errors.New("offer expired")
	ErrUnavailable = errors.New("offer unavailable")
	ErrIneligible  = errors.New("rider ineligible")
)

func (s *Service) Offers(ctx context.Context, rider string) ([]Offer, error) {
	rows, err := s.pool.Query(ctx, `
 SELECT f.id,f.order_id FROM dispatch_offers f JOIN orders o ON o.id=f.order_id
 WHERE f.rider_id=$1 AND f.status='PENDING' AND f.expires_at>clock_timestamp()
 AND o.status='READY' AND o.rider_id IS NULL AND o.payment_status='PAID'
 ORDER BY f.expires_at,f.id`, rider)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Offer])
}

func lockReady(ctx context.Context, tx pgx.Tx, order string) (bool, error) {
	var ready bool
	err := tx.QueryRow(ctx, `SELECT status='READY' AND rider_id IS NULL AND payment_status='PAID'
 FROM orders WHERE id=$1 FOR UPDATE`, order).Scan(&ready)
	return ready, err
}

func (s *Service) Accept(ctx context.Context, rider, id string) (Offer, error) {
	offer := Offer{ID: id}
	// An immutable lookup lets us lock the order first. Recheck ownership under lock.
	err := s.pool.QueryRow(ctx, "SELECT order_id FROM dispatch_offers WHERE id=$1", id).Scan(&offer.OrderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Offer{}, ErrMissing
	}
	if err != nil {
		return Offer{}, err
	}
	var expired bool
	err = database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		expired = false
		ready, err := lockReady(ctx, tx, offer.OrderID)
		if err != nil {
			return err
		}
		var owner, status string
		err = tx.QueryRow(ctx, "SELECT rider_id,status FROM dispatch_offers WHERE id=$1 AND order_id=$2 FOR UPDATE", id, offer.OrderID).Scan(&owner, &status)
		if err != nil {
			return err
		}
		if owner != rider {
			return ErrOwner
		}
		if status == "EXPIRED" {
			return ErrExpired
		}
		if !ready || status != "PENDING" {
			return ErrUnavailable
		}

		var reserved bool
		err = tx.QueryRow(ctx, `SELECT reserved_slots>0 AND active_deliveries<capacity
     FROM riders WHERE id=$1 FOR UPDATE`, rider).Scan(&reserved)
		if err != nil {
			return err
		}
		eligible, err := s.eligible(ctx, tx, offer.OrderID, rider)
		if err != nil {
			return err
		}

		// This single sample, after the last lock wait, is the acceptance instant.
		tag, err := tx.Exec(ctx, `WITH stamp AS (SELECT clock_timestamp() AS ts)
    UPDATE dispatch_offers SET status='ACCEPTED',accepted_at=ts FROM stamp
    WHERE id=$1 AND status='PENDING' AND expires_at>ts`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			expired = true
			return s.expireLocked(ctx, tx, offer.OrderID, id, false)
		}
		if !reserved || !eligible {
			return ErrIneligible
		} // rolls back the tentative update
		if err = one(ctx, tx, `UPDATE riders SET reserved_slots=reserved_slots-1,active_deliveries=active_deliveries+1
   WHERE id=$1 AND reserved_slots>0 AND active_deliveries<capacity`, rider); err != nil {
			return err
		}
		if err = one(ctx, tx, "INSERT INTO assignments(order_id,rider_id,offer_id) VALUES($1,$2,$3)", offer.OrderID, rider, id); err != nil {
			return err
		}
		if err = one(ctx, tx, "UPDATE orders SET rider_id=$2,updated_at=clock_timestamp() WHERE id=$1 AND rider_id IS NULL", offer.OrderID, rider); err != nil {
			return err
		}
		if err = s.tryBatch(ctx, tx, rider, offer.OrderID); err != nil {
			return err
		}
		return one(ctx, tx, `INSERT INTO order_events(order_id,previous_status,new_status,actor_id,event_type,offer_id)
   VALUES($1,'READY','READY',$2,'OFFER_ACCEPTED',$3)`, offer.OrderID, rider, id)
	})
	// A late request must commit the release before returning the HTTP conflict.
	if err == nil && expired {
		return Offer{}, ErrExpired
	}
	return offer, err
}

func (s *Service) Expire(ctx context.Context, order, id string) error {
	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		ready, err := lockReady(ctx, tx, order)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil || !ready {
			return err
		}
		return s.expireLocked(ctx, tx, order, id, true)
	})
}

// Only the transaction that changes PENDING to EXPIRED may release a slot.
func (s *Service) expireLocked(ctx context.Context, tx pgx.Tx, order, id string, rescheduleEarly bool) error {
	var rider string
	err := tx.QueryRow(ctx, `UPDATE dispatch_offers SET status='EXPIRED'
 WHERE order_id=$1 AND id=$2 AND status='PENDING' AND expires_at<=clock_timestamp()
 RETURNING rider_id`, order, id).Scan(&rider)
	if errors.Is(err, pgx.ErrNoRows) {
		if !rescheduleEarly {
			return nil
		}
		var remaining float64
		err = tx.QueryRow(ctx, `SELECT extract(epoch FROM expires_at-clock_timestamp())::float8
   FROM dispatch_offers WHERE id=$1 AND order_id=$2 AND status='PENDING'`, id, order).Scan(&remaining)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		return river.JobSnooze(max(time.Millisecond, time.Duration(remaining*float64(time.Second))))
	}
	if err != nil {
		return err
	}
	if err = releaseReserved(ctx, tx, rider); err != nil {
		return err
	}
	if err = one(ctx, tx, `INSERT INTO order_events(order_id,previous_status,new_status,event_type,offer_id)
 VALUES($1,'READY','READY','OFFER_EXPIRED',$2)`, order, id); err != nil {
		return err
	}
	return s.enqueue(ctx, tx, order, time.Time{})
}

func releaseReserved(ctx context.Context, tx pgx.Tx, rider string) error {
	return one(ctx, tx, "UPDATE riders SET reserved_slots=reserved_slots-1 WHERE id=$1 AND reserved_slots>0", rider)
}
