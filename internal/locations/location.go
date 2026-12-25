// Package locations stores heartbeats and finds available riders.
package locations

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ Pool *pgxpool.Pool }

var ErrNoRider = errors.New("rider profile not found")

type Update struct {
	RiderID   string     `json:"rider_id"`
	Updated   bool       `json:"updated"`
	UpdatedAt *time.Time `json:"updated_at"`
}

// Save uses database statement start time, even if the write waits on another ping.
// A successful pool QueryRow.Scan finishes this single-statement transaction.
func (s Store) Save(ctx context.Context, id string, lat, lng float64) (Update, error) {
	result := Update{RiderID: id}
	if !validCoordinates(lat, lng) {
		return Update{}, ErrCoordinates
	}
	var seen time.Time
	err := s.Pool.QueryRow(ctx, `
 INSERT INTO rider_locations (rider_id, position, last_seen_at)
 VALUES ($1, ST_SetSRID(ST_MakePoint($2, $3), 4326)::geography, statement_timestamp())
 ON CONFLICT (rider_id) DO UPDATE
 SET position = EXCLUDED.position, last_seen_at = EXCLUDED.last_seen_at
 WHERE rider_locations.last_seen_at < EXCLUDED.last_seen_at
 RETURNING last_seen_at`, id, lng, lat).Scan(&seen)
	if errors.Is(err, pgx.ErrNoRows) {
		// Another ping with the same or a newer timestamp already won.
		return result, nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23503" {
		return Update{}, ErrNoRider
	}
	if err != nil {
		return Update{}, err
	}
	seen = seen.UTC()
	result.Updated = true
	result.UpdatedAt = &seen
	return result, nil
}

var ErrCoordinates = errors.New("invalid coordinates")

func validCoordinates(lat, lng float64) bool {
	return lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180
}

type Snapshot struct {
	RiderID   string
	Lat, Lng  float64
	UpdatedAt time.Time
}

// LatestForOrder is internal. Future tracking callers must authorize the order first.
// It returns pgx.ErrNoRows for an unknown order, missing assignment or absent ping.
func (s Store) LatestForOrder(ctx context.Context, orderID string) (Snapshot, error) {
	var p Snapshot
	err := s.Pool.QueryRow(ctx, `
 SELECT l.rider_id, ST_Y(l.position::geometry), ST_X(l.position::geometry), l.last_seen_at
 FROM orders o JOIN rider_locations l ON l.rider_id=o.rider_id
 WHERE o.id=$1`, orderID).Scan(&p.RiderID, &p.Lat, &p.Lng, &p.UpdatedAt)
	if err != nil {
		return Snapshot{}, err
	}
	p.UpdatedAt = p.UpdatedAt.UTC()
	return p, nil
}
