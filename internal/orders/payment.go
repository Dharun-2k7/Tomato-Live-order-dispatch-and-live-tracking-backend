package orders

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Payment struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Data struct {
		OrderID string `json:"order_id"`
		Amount  int64  `json:"amount"`
	} `json:"data"`
}

func (p *Payment) Valid() bool {
	return p.Type == "payment.succeeded" && len(p.ID) > 0 && len(p.ID) <= 255 &&
		strings.TrimSpace(p.ID) == p.ID && !strings.ContainsRune(p.ID, 0) &&
		len(p.Data.OrderID) == 36 && uuid.Validate(p.Data.OrderID) == nil && p.Data.Amount > 0
}

// ApplyPayment never advances the preparation state. Only the restaurant can accept.
func (s Store) ApplyPayment(ctx context.Context, p Payment) (Order, error) {
	var o Order
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var err error
		o, err = lockOrder(ctx, tx, p.Data.OrderID)
		if err != nil {
			return err
		}
		if o.Status == Cancelled {
			return ErrCancelled
		}
		if o.PaymentStatus != Pending {
			return ErrReplay
		}
		if p.Data.Amount != o.Total {
			return ErrAmount
		}

		// Unique event ID prevents reuse across orders. Unique order ID blocks double payment.
		tag, err := tx.Exec(ctx, `
 INSERT INTO payment_events(provider_event_id,order_id,event_type,amount)
 VALUES($1,$2,$3,$4) ON CONFLICT DO NOTHING`, p.ID, o.ID, p.Type, p.Data.Amount)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrReplay
		}
		o.PaymentStatus = Paid
		_, err = tx.Exec(ctx, "UPDATE orders SET payment_status=$2,updated_at=clock_timestamp() WHERE id=$1", o.ID, Paid)
		return err
	})
	if err != nil {
		return Order{}, err
	}
	return o, nil
}
