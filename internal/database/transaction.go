package database

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Retry only transactions PostgreSQL explicitly aborted. Never replay an ambiguous commit.
func WithTx(ctx context.Context, pool *pgxpool.Pool, fn func(pgx.Tx) error) error {
	var err error
	for range 3 {
		err = pgx.BeginFunc(ctx, pool, fn)
		var e *pgconn.PgError
		if !errors.As(err, &e) || (e.Code != "40001" && e.Code != "40P01") || ctx.Err() != nil {
			break
		}
	}
	return err
}
