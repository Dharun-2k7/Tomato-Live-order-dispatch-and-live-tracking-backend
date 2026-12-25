package database

import (
	"context"
	"errors"
	"log"
	"sync/atomic"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

type DB struct {
	pool     *pgxpool.Pool
	migrated atomic.Bool
}

func Open(ctx context.Context, c config.Config) (*DB, error) {
	cfg, err := pgxpool.ParseConfig(c.DatabaseURL)
	if err != nil {
		return nil, errors.New("invalid DATABASE_URL")
	}
	cfg.MaxConns = c.MaxConnections
	cfg.MinConns = 0
	cfg.MaxConnIdleTime = 2 * time.Minute
	cfg.MaxConnLifetime = 30 * time.Minute
	cfg.ConnConfig.ConnectTimeout = 10 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, errors.New("cannot initialize pool")
	}
	return &DB{pool: pool}, nil
}

func (db *DB) Pool() *pgxpool.Pool { return db.pool }

func (db *DB) Close() { db.pool.Close() }

// Initialize runs independently so liveness stays available during a database cold start.
func (db *DB) Initialize(ctx context.Context, startWorkers func() error) {
	delay := time.Second
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := migrate(attempt, db.pool)
		cancel()
		if err == nil && ctx.Err() == nil {
			err = startWorkers()
		}
		if err == nil {
			db.migrated.Store(true)
			log.Print("database migrations complete and workers started")
			return
		}
		if ctx.Err() != nil {
			return
		}
		// Connection errors can include sensitive details.
		log.Printf("database initialization failed (%T), retrying in %s", err, delay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(30*time.Second, delay*2)
	}
}

func (db *DB) Ready(ctx context.Context) error {
	if !db.migrated.Load() {
		return errors.New("migrations pending")
	}
	var version string
	return db.pool.QueryRow(ctx, "SELECT postgis_version()").Scan(&version)
}
