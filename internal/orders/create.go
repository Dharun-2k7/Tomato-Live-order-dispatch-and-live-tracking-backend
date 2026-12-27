package orders

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type Line struct {
	Note     string `json:"note,omitempty"`
	Name     string `json:"name"`
	Quantity int    `json:"quantity"`
}
type CreateInput struct {
	Address      string     `json:"delivery_address,omitempty"`
	Items        []Line     `json:"items,omitempty"`
	RestaurantID string     `json:"restaurant_id"`
	Total        int64      `json:"total"`
	Location     auth.Point `json:"delivery_location"`
}

func (in *CreateInput) Valid() bool {
	id, err := uuid.Parse(in.RestaurantID)
	if err != nil || len(in.RestaurantID) != 36 || in.Total <= 0 || !in.Location.Valid() {
		return false
	}
	if len(in.Items) > 20 || (in.Address != "" && !cleanText(&in.Address, 240)) {
		return false
	}
	for _, line := range in.Items {
		if (line.Note != "" && !cleanText(&line.Note, 120)) || len(line.Name) == 0 || len(line.Name) > 80 || line.Quantity < 1 || line.Quantity > 99 || bytes.IndexByte([]byte(line.Name), 0) >= 0 {
			return false
		}
	}
	in.RestaurantID = id.String()
	// Normalize negative zero before hashing the typed JSON.
	for _, v := range []*float64{in.Location.Lat, in.Location.Lng} {
		if *v == 0 {
			*v = 0
		}
	}
	return true
}

const createEndpoint = "POST /api/orders"

// Create returns the original JSON on both the first commit and any identical retry.
func (s Store) Create(ctx context.Context, customer, key string, in CreateInput) ([]byte, error) {
	canonical, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	digest := sha256.Sum256(canonical)
	initial := Order{ID: uuid.NewString(), Status: Placed, PaymentStatus: Pending, Total: in.Total}
	body, err := json.Marshal(initial)
	if err != nil {
		return nil, err
	}

	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
 INSERT INTO idempotency_keys(customer_id,endpoint,request_key,request_hash,order_id,response_body)
 VALUES($1,$2,$3,$4,$5,$6)
 ON CONFLICT (customer_id,endpoint,request_key) DO NOTHING`,
			customer, createEndpoint, key, digest[:], initial.ID, body)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			// Under READ COMMITTED this new statement sees the winning transaction.
			var stored []byte
			err = tx.QueryRow(ctx, `
 SELECT request_hash,response_body FROM idempotency_keys
 WHERE customer_id=$1 AND endpoint=$2 AND request_key=$3`,
				customer, createEndpoint, key).Scan(&stored, &body)
			if err != nil {
				return err
			}
			if !bytes.Equal(stored, digest[:]) {
				return ErrKeyConflict
			}
			return nil
		}

		if err := in.checkMenu(ctx, tx, customer); err != nil {
			return err
		}
		items, err := json.Marshal(in.Items)
		if err != nil {
			return err
		}
		tag, err = tx.Exec(ctx, `
 INSERT INTO orders(id,customer_id,restaurant_id,total,delivery_location,items,tour_until,restaurant_name,pickup_address,delivery_address)
 SELECT $1,$2,r.id,$4,ST_Point($5,$6,4326)::geography,coalesce(nullif($7::jsonb,'null'::jsonb),'[]'),
 CASE WHEN buyer.workspace<>$8 THEN buyer.created_at+interval '15 minutes' END,
 r.display_name,r.pickup_address,nullif($9,'')
 FROM restaurants r JOIN users buyer ON buyer.id=$2
 WHERE r.id=$3
 ON CONFLICT DO NOTHING`, initial.ID, customer, in.RestaurantID, in.Total, *in.Location.Lng, *in.Location.Lat, items, auth.Practice, in.Address)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrRestaurant
		}
		return recordEvent(ctx, tx, initial.ID, nil, Placed, customer)
	})
	if err != nil {
		return nil, err
	}
	return body, nil
}
