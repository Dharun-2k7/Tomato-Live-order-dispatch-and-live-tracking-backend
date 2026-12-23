package auth

import (
	"context"
	"math/rand/v2"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ActorRequest struct {
	Riders      *int  `json:"riders"`
	Restaurants *int  `json:"restaurants"`
	Customers   *int  `json:"customers"`
	Near        Point `json:"near"`
	Capacity    int   `json:"rider_capacity"`
}

func (r *ActorRequest) Valid() bool {
	for _, n := range []*int{r.Riders, r.Restaurants, r.Customers} {
		if n == nil || *n < 0 || *n > 1000 {
			return false
		}
	}
	return r.Near.Valid() && r.Capacity > 0 && r.Capacity <= 2147483647
}

type Actor struct {
	ID       string `json:"id"`
	Token    string `json:"token"`
	Capacity int    `json:"capacity,omitempty"`
}

type Actors struct {
	Riders      []Actor `json:"riders"`
	Restaurants []Actor `json:"restaurants"`
	Customers   []Actor `json:"customers"`
}

// Only spatial jitter uses a non-cryptographic random generator.
func nearby(value, limit float64) float64 {
	return max(-limit, min(limit, value+(rand.Float64()-0.5)*0.002))
}

func (t Tokens) Seed(ctx context.Context, pool *pgxpool.Pool, r ActorRequest) (Actors, error) {
	out := Actors{
		Riders:      make([]Actor, *r.Riders),
		Restaurants: make([]Actor, *r.Restaurants),
		Customers:   make([]Actor, *r.Customers),
	}
	var batch pgx.Batch
	for _, group := range []struct {
		role   string
		actors []Actor
	}{
		{"rider", out.Riders},
		{"restaurant", out.Restaurants},
		{"customer", out.Customers},
	} {
		for i := range group.actors {
			id := uuid.NewString()
			token, err := t.Issue(id, group.role)
			if err != nil {
				return Actors{}, err
			}
			a := Actor{ID: id, Token: token}
			batch.Queue("INSERT INTO users(id,role) VALUES ($1,$2)", id, group.role)
			lng, lat := nearby(*r.Near.Lng, 180), nearby(*r.Near.Lat, 90)
			switch group.role {
			case "rider":
				a.Capacity = r.Capacity
				batch.Queue("INSERT INTO riders(id,capacity) VALUES ($1,$2)", id, r.Capacity)
				batch.Queue("INSERT INTO rider_locations(rider_id,position) VALUES ($1,ST_Point($2,$3,4326)::geography)", id, lng, lat)
			case "restaurant":
				batch.Queue("INSERT INTO restaurants(id,pickup) VALUES ($1,ST_Point($2,$3,4326)::geography)", id, lng, lat)
			}
			group.actors[i] = a
		}
	}
	if batch.Len() == 0 {
		return out, nil
	}
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		return tx.SendBatch(ctx, &batch).Close()
	})
	return out, err
}
