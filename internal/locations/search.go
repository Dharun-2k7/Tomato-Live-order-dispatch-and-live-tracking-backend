package locations

import (
	"context"
	_ "embed"
	"errors"
	"math"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	DefaultRadiusMeters = 5000
	DefaultLimit        = 10
)

type Search struct {
	Workspace    *string
	Lat, Lng     float64
	RadiusMeters float64
	Limit        int
	Exclude      []uuid.UUID
}

type Candidate struct {
	RiderID        string
	DistanceMeters float64
}

// Querier lets a caller supply a pgx pool or an existing pgx transaction.
type Querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}

//go:embed nearest.sql
var nearestSQL string

func (q Search) normalized() (Search, error) {
	if !validCoordinates(q.Lat, q.Lng) {
		return Search{}, ErrCoordinates
	}
	if q.RadiusMeters == 0 {
		q.RadiusMeters = DefaultRadiusMeters
	}
	if q.Limit == 0 {
		q.Limit = DefaultLimit
	}
	if q.RadiusMeters < 0 || math.IsNaN(q.RadiusMeters) || math.IsInf(q.RadiusMeters, 0) || q.Limit < 1 {
		return Search{}, errors.New("invalid radius or candidate limit")
	}
	return q, nil
}

// Nearest reads candidates only. Phase 5 must lock and revalidate before reserving.
func Nearest(ctx context.Context, db Querier, query Search) ([]Candidate, error) {
	q, err := query.normalized()
	if err != nil {
		return nil, err
	}
	rows, err := db.Query(ctx, nearestSQL, q.Lng, q.Lat, q.RadiusMeters, q.Exclude, q.Limit, q.Workspace)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Candidate])
}
