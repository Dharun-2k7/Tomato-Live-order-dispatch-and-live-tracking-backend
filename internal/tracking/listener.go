package tracking

import (
	"context"
	"errors"
	"log"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Gateway struct {
	pool *pgxpool.Pool
	eta  ETA
	*Manager
	done  chan struct{}
	pid   atomic.Uint32
	reads chan struct{}
}

func New(pool *pgxpool.Pool, eta ETA) *Gateway {
	// A burst of reconnects must leave pool capacity for HTTP writes and River.
	limit := max(1, min(2, int(pool.Config().MaxConns)-1))
	return &Gateway{pool: pool, eta: eta, Manager: NewManager(), done: make(chan struct{}), reads: make(chan struct{}, limit)}
}

func (g *Gateway) Done() <-chan struct{} { return g.done }
func (g *Gateway) ListenerPID() uint32   { return g.pid.Load() }

// Run once after migrations. Shutdown signals all streams and waits for the listener.
func (g *Gateway) Run(ctx context.Context) {
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		g.listen(ctx)
	}()
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			close(g.done)
			<-stopped
			return
		case now := <-tick.C:
			g.expire(now)
		}
	}
}

func (g *Gateway) listen(ctx context.Context) {
	cfg := g.pool.Config().ConnConfig.Copy()
	delay := time.Second
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, 10*time.Second)
		conn, err := pgx.ConnectConfig(attempt, cfg)
		if err == nil {
			_, err = conn.Exec(attempt, "LISTEN tomato_tracking")
		}
		cancel()
		if err == nil {
			g.pid.Store(conn.PgConn().PID())
			g.refreshAll()
			delay = time.Second
			err = g.receive(ctx, conn)
			g.pid.Store(0)
		}
		if conn != nil {
			closing, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			conn.Close(closing)
			cancel()
		}
		if ctx.Err() != nil {
			return
		}
		log.Printf("tracking listener interrupted (%T), retrying in %s", err, delay)
		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}
		delay = min(30*time.Second, delay*2)
	}
}

func (g *Gateway) receive(ctx context.Context, conn *pgx.Conn) error {
	for ctx.Err() == nil {
		idle, cancel := context.WithTimeout(ctx, 45*time.Second)
		note, err := conn.WaitForNotification(idle)
		cancel()
		if errors.Is(err, context.DeadlineExceeded) {
			// Bound detection of a silent broken connection. No per-customer health queries.
			probe, stop := context.WithTimeout(ctx, 5*time.Second)
			err = conn.Ping(probe)
			stop()
			if err == nil {
				continue
			}
		}
		if err != nil {
			return err
		}
		if note.Channel == "tomato_tracking" {
			g.notify(note.Payload)
		}
	}
	return ctx.Err()
}
