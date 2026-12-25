package orders

import (
	"context"
	"errors"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/database"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct {
	Pool *pgxpool.Pool
	// Enqueue or release capacity in the status transaction.
	OnTransition func(context.Context, pgx.Tx, Order, Order) error
}

const selectOrder = `
 SELECT id,customer_id,restaurant_id,rider_id,status,total,payment_status
 FROM orders WHERE id=$1`

func scanOrder(row pgx.Row) (Order, error) {
	var o Order
	err := row.Scan(&o.ID, &o.CustomerID, &o.RestaurantID, &o.RiderID, &o.Status, &o.Total, &o.PaymentStatus)
	if errors.Is(err, pgx.ErrNoRows) {
		return Order{}, ErrNotFound
	}
	return o, err
}

func (s Store) Get(ctx context.Context, id string, actor Actor) (Order, error) {
	o, err := scanOrder(s.Pool.QueryRow(ctx, selectOrder, id))
	if err != nil {
		return Order{}, err
	}
	if !o.VisibleTo(actor) {
		return Order{}, ErrForbidden
	}
	return o, nil
}

func lockOrder(ctx context.Context, tx pgx.Tx, id string) (Order, error) {
	return scanOrder(tx.QueryRow(ctx, selectOrder+" FOR UPDATE", id))
}

func recordEvent(ctx context.Context, tx pgx.Tx, id string, previous *string, next, actor string) error {
	_, err := tx.Exec(ctx, `
 INSERT INTO order_events(order_id,previous_status,new_status,actor_id)
 VALUES($1,$2,$3,$4)`, id, previous, next, actor)
	return err
}

func (s Store) Transition(ctx context.Context, id string, actor Actor, next string) (Order, error) {
	var after Order
	err := database.WithTx(ctx, s.Pool, func(tx pgx.Tx) error {
		before, err := lockOrder(ctx, tx, id)
		if err != nil {
			return err
		}
		if err = before.CheckTransition(actor, next); err != nil {
			return err
		}
		after = before
		after.Status = next
		if next == Cancelled {
			after.RiderID = nil
		}
		if next == Cancelled && before.PaymentStatus == Paid {
			after.PaymentStatus = RefundRequired
		}
		_, err = tx.Exec(ctx, `
 UPDATE orders SET status=$2,payment_status=$3,rider_id=$4,updated_at=clock_timestamp()
 WHERE id=$1`, id, next, after.PaymentStatus, after.RiderID)
		if err != nil {
			return err
		}
		if err = recordEvent(ctx, tx, id, &before.Status, next, actor.ID); err != nil {
			return err
		}
		if s.OnTransition != nil {
			return s.OnTransition(ctx, tx, before, after)
		}
		return nil
	})
	if err != nil {
		return Order{}, err
	}
	return after, nil
}
