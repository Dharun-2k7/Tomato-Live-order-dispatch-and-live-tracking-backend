// Package dispatch owns offers, reservations and assignment lifetimes.
package dispatch

import (
	"context"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/tracking"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/database"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/locations"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/riverdriver/riverpgxv5"
)

type Service struct {
	batch      config.Batch
	eta        tracking.ETA
	surge      config.Surge
	pool       *pgxpool.Pool
	Client     *river.Client[pgx.Tx]
	radius     float64
	roundDelay int
}

type dispatchArgs struct {
	OrderID string `json:"order_id"`
}

func (dispatchArgs) Kind() string { return "dispatch_order" }

type expireArgs struct {
	OrderID string `json:"order_id"`
	OfferID string `json:"offer_id"`
}

func (expireArgs) Kind() string { return "expire_offer" }

type reconcileArgs struct{}

func (reconcileArgs) Kind() string { return "reconcile_dispatch" }

type dispatchWorker struct {
	river.WorkerDefaults[dispatchArgs]
	service *Service
}

func (w *dispatchWorker) Work(ctx context.Context, j *river.Job[dispatchArgs]) error {
	return w.service.Dispatch(ctx, j.Args.OrderID)
}

type expireWorker struct {
	river.WorkerDefaults[expireArgs]
	service *Service
}

func (w *expireWorker) Work(ctx context.Context, j *river.Job[expireArgs]) error {
	return w.service.Expire(ctx, j.Args.OrderID, j.Args.OfferID)
}

type reconcileWorker struct {
	river.WorkerDefaults[reconcileArgs]
	service *Service
}

func (w *reconcileWorker) Work(ctx context.Context, _ *river.Job[reconcileArgs]) error {
	return w.service.Reconcile(ctx)
}

func New(pool *pgxpool.Pool, cfg config.Config) (*Service, error) {
	if cfg.DispatchRadius == 0 {
		cfg.DispatchRadius = locations.DefaultRadiusMeters
	}
	if cfg.DispatchWorkers == 0 {
		cfg.DispatchWorkers = 3
	}
	if cfg.RoundDelay == 0 {
		cfg.RoundDelay = 5
	}
	if cfg.Surge.Zone == 0 {
		cfg.Surge = config.Surge{Enabled: cfg.Surge.Enabled, Zone: 1500, Age: 20, Moderate: 1, High: 2}
	}
	s := &Service{pool: pool, radius: float64(cfg.DispatchRadius), roundDelay: cfg.RoundDelay, surge: cfg.Surge, batch: cfg.Batch, eta: tracking.ETA{SpeedKMH: cfg.SpeedKMH, RoadFactor: cfg.RoadFactor, PickupSeconds: cfg.PickupSeconds}}
	workers := river.NewWorkers()
	river.AddWorker(workers, &dispatchWorker{service: s})
	river.AddWorker(workers, &expireWorker{service: s})
	river.AddWorker(workers, &reconcileWorker{service: s})
	periodic := river.NewPeriodicJob(river.PeriodicInterval(30*time.Second),
		func() (river.JobArgs, *river.InsertOpts) { return reconcileArgs{}, nil },
		&river.PeriodicJobOpts{RunOnStart: true})
	client, err := river.NewClient(riverpgxv5.New(pool), &river.Config{
		Schema:                      database.QueueSchema(pool),
		Workers:                     workers,
		Queues:                      map[string]river.QueueConfig{river.QueueDefault: {MaxWorkers: cfg.DispatchWorkers}},
		PeriodicJobs:                []*river.PeriodicJob{periodic},
		CompletedJobRetentionPeriod: time.Hour,
	})
	if err != nil {
		return nil, err
	}
	s.Client = client
	return s, nil
}

func (s *Service) enqueue(ctx context.Context, tx pgx.Tx, id string, at time.Time) error {
	opts := &river.InsertOpts{ScheduledAt: at}
	if s.surge.Enabled {
		opts.Priority = 3
	}
	_, err := s.Client.InsertTx(ctx, tx, dispatchArgs{id}, opts)
	return err
}

// Recover missed deadlines and orders whose jobs were lost, discarded or stuck.
// Read a bounded batch and release the pool connection before inserting jobs.
func (s *Service) Reconcile(ctx context.Context) error {
	rows, err := s.pool.Query(ctx, `
 SELECT o.id FROM orders o
 LEFT JOIN dispatch_offers f ON f.order_id=o.id AND f.status='PENDING'
 WHERE o.status='READY' AND o.payment_status='PAID' AND o.rider_id IS NULL
 AND (f.id IS NOT NULL OR o.tour_until IS NULL OR o.tour_until>statement_timestamp())
 AND (f.expires_at <= statement_timestamp() OR
     (f.id IS NULL AND coalesce(o.dispatch_after,o.updated_at) <= statement_timestamp()-interval '5 seconds'))
 ORDER BY coalesce(f.expires_at,o.dispatch_after,o.updated_at),o.id LIMIT 200`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(ids) == 0 {
		return err
	}
	jobs := make([]river.InsertManyParams, 0, len(ids))
	for _, id := range ids {
		jobs = append(jobs, river.InsertManyParams{Args: dispatchArgs{id}})
	}
	_, err = s.Client.InsertMany(ctx, jobs)
	return err
}
