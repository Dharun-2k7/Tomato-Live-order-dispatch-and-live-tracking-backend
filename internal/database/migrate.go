package database

import (
	"context"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/migrations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
	"github.com/riverqueue/river/rivermigrate"
	"strings"
)

// Use one transaction so another instance never sees a partially applied schema.
func migrate(ctx context.Context, pool *pgxpool.Pool) error {
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(752041)"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
 version text PRIMARY KEY, applied_at timestamptz NOT NULL DEFAULT now()
 )`); err != nil {
			return err
		}
		// ReadDir returns files in name order. Use zero-padded version prefixes.
		files, err := migrations.Files.ReadDir(".")
		if err != nil {
			return err
		}
		for _, file := range files {
			name := file.Name()
			result, err := tx.Exec(ctx, "INSERT INTO schema_migrations(version) VALUES ($1) ON CONFLICT DO NOTHING", name)
			if err != nil {
				return err
			}
			if result.RowsAffected() == 0 {
				continue
			}
			sql, err := migrations.Files.ReadFile(name)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, string(sql)); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	return MigrateRiver(ctx, pool)
}

// Integration tests use an isolated schema followed by public for PostGIS.
func QueueSchema(pool *pgxpool.Pool) string {
	if pool == nil {
		return ""
	}
	schema, _, _ := strings.Cut(pool.Config().ConnConfig.RuntimeParams["search_path"], ",")
	return schema
}

func MigrateRiver(ctx context.Context, pool *pgxpool.Pool) error {
	m, err := rivermigrate.New(riverpgxv5.New(pool), &rivermigrate.Config{Schema: QueueSchema(pool)})
	if err != nil {
		return err
	}
	_, err = m.Migrate(ctx, rivermigrate.DirectionUp, nil)
	return err
}
