package dispatch

import (
	"context"
	"errors"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/database"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/locations"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"
)

type pickup struct {
	workspace      *string
	expiredTour    bool
	id             string
	lat, lng       float64
	round, backoff int
	waitSeconds    float64
	age            float64
}

// Every competing path starts with the order. A duplicate job sees the winner's commit.
func (s *Service) Dispatch(ctx context.Context, id string) error {
	return database.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		p := pickup{id: id}
		err := tx.QueryRow(ctx, `
   SELECT ST_Y(r.pickup::geometry),ST_X(r.pickup::geometry),o.dispatch_round,o.dispatch_backoff,
          coalesce(extract(epoch FROM o.dispatch_after-clock_timestamp()),0)::float8,
          extract(epoch FROM statement_timestamp()-o.updated_at)::float8,u.dispatch_pool,coalesce(o.tour_until<=statement_timestamp(),false)
   FROM orders o JOIN restaurants r ON r.id=o.restaurant_id JOIN users u ON u.id=r.id
   WHERE o.id=$1 AND o.status='READY' AND o.payment_status='PAID' AND o.rider_id IS NULL
   FOR UPDATE OF o`, id).Scan(&p.lat, &p.lng, &p.round, &p.backoff, &p.waitSeconds, &p.age, &p.workspace, &p.expiredTour)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var pending string
		err = tx.QueryRow(ctx, "SELECT id FROM dispatch_offers WHERE order_id=$1 AND status='PENDING' FOR UPDATE", id).Scan(&pending)
		if err == nil {
			return s.expireLocked(ctx, tx, id, pending, false)
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		// Never start a new search for an expired tour. Its previous offer,
		// if any, still follows the normal release path above.
		if p.expiredTour {
			return nil
		}
		if p.waitSeconds > 0 {
			return river.JobSnooze(time.Duration(p.waitSeconds * float64(time.Second)))
		}
		return s.findRider(ctx, tx, p)
	})
}

func (s *Service) findRider(ctx context.Context, tx pgx.Tx, p pickup) error {
	rows, err := tx.Query(ctx, `SELECT rider_id FROM dispatch_offers WHERE order_id=$1 AND search_round=$2
 AND status IN ('EXPIRED','REJECTED')`, p.id, p.round)
	if err != nil {
		return err
	}
	excluded, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	candidates, err := locations.Nearest(ctx, tx, locations.Search{
		Lat: p.lat, Lng: p.lng, RadiusMeters: s.radius, Workspace: p.workspace, Exclude: excluded, Limit: 100,
	})
	if err != nil {
		return err
	}
	for _, candidate := range candidates {
		rider := candidate.RiderID
		// Skip contended capacity rows. Re-read location under its own lock.
		var free bool
		err = tx.QueryRow(ctx, `SELECT reserved_slots+active_deliveries<capacity
    FROM riders WHERE id=$1 FOR UPDATE SKIP LOCKED`, rider).Scan(&free)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if !free {
			continue
		}
		ok, err := s.eligible(ctx, tx, p.id, rider)
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		return s.reserve(ctx, tx, p, rider)
	}

	// Only reset exclusions when no alternatives matched, never just because of locks.
	delay := 1 << p.backoff
	if len(candidates) == 0 && len(excluded) > 0 {
		p.round++
		delay = s.roundDelay
	}
	return s.retry(ctx, tx, p, delay)
}

// Called after locking capacity. Never select a different rider from an HTTP handler.
func (s *Service) eligible(ctx context.Context, tx pgx.Tx, order, rider string) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, `
 WITH locked_location AS MATERIALIZED (
   SELECT position,last_seen_at FROM rider_locations WHERE rider_id=$2 FOR SHARE
 )
 SELECT l.last_seen_at>clock_timestamp()-interval '60 seconds' AND ST_DWithin(l.position,r.pickup,$3)
 FROM locked_location l JOIN orders o ON o.id=$1 JOIN restaurants r ON r.id=o.restaurant_id`, order, rider, s.radius).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return ok, err
}

func (s *Service) reserve(ctx context.Context, tx pgx.Tx, p pickup, rider string) error {
	if err := one(ctx, tx, `UPDATE riders SET reserved_slots=reserved_slots+1
 WHERE id=$1 AND reserved_slots+active_deliveries<capacity`, rider); err != nil {
		return err
	}
	var id string
	var deadline time.Time
	err := tx.QueryRow(ctx, `WITH stamp AS (SELECT clock_timestamp() AS ts)
 INSERT INTO dispatch_offers(order_id,rider_id,search_round,created_at,expires_at)
 SELECT $1,$2,$3,ts,ts+interval '30 seconds' FROM stamp RETURNING id,expires_at`, p.id, rider, p.round).Scan(&id, &deadline)
	if err != nil {
		return err
	}
	if err = one(ctx, tx, "UPDATE orders SET dispatch_after=NULL,dispatch_backoff=0 WHERE id=$1", p.id); err != nil {
		return err
	}
	_, err = s.Client.InsertTx(ctx, tx, expireArgs{p.id, id}, &river.InsertOpts{ScheduledAt: deadline})
	return err
}

// A missing counter or assignment is an invariant failure. Roll back the whole change.
func one(ctx context.Context, tx pgx.Tx, sql string, args ...any) error {
	tag, err := tx.Exec(ctx, sql, args...)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("dispatch: expected exactly one row")
	}
	return nil
}
