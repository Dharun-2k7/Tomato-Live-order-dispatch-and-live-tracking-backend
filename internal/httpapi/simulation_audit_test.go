package httpapi

import (
	"encoding/json"
	"net"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Explicit opt-in audit of a completed local simulation. No migrations, test
// schema setup, locks for updates or writes. Read all evidence from one snapshot.
func TestSimulationAudit(t *testing.T) {
	path := os.Getenv("SIM_REPORT")
	if path == "" {
		t.Skip("set SIM_REPORT to a completed simulator JSON report")
	}
	var r struct {
		RunID                                         string
		Config                                        struct{ Orders int }
		Created, Paid, Delivered, Cancelled, Assigned int
	}
	b, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(b, &r) != nil || uuid.Validate(r.RunID) != nil || r.Config.Orders <= 0 {
		t.Fatal("invalid report")
	}
	cfg, err := pgx.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if err != nil || (cfg.Host != "localhost" && !net.ParseIP(cfg.Host).IsLoopback()) {
		t.Fatal("use the local Compose TEST_DATABASE_URL")
	}
	ctx := t.Context()
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal("local connection failed")
	}
	defer conn.Close(ctx)
	tx, err := conn.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly, IsoLevel: pgx.RepeatableRead})
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	prefix := "sim:" + r.RunID + ":%"
	const scope = `WITH batch AS (
 SELECT o.* FROM orders o JOIN idempotency_keys k ON k.order_id=o.id WHERE k.request_key LIKE $1
 ), offers AS (SELECT f.* FROM dispatch_offers f JOIN batch b ON b.id=f.order_id),
 assigned AS (SELECT a.* FROM assignments a JOIN batch b ON b.id=a.order_id),
 events AS (SELECT e.* FROM order_events e JOIN batch b ON b.id=e.order_id)
 `
	var n, paid, delivered, cancelled, assigned, offers, expired int
	err = tx.QueryRow(ctx, scope+`SELECT count(*),
 (SELECT count(*) FROM payment_events p JOIN batch b ON b.id=p.order_id AND b.total=p.amount),
 count(*) FILTER (WHERE status='DELIVERED'),count(*) FILTER (WHERE status='CANCELLED'),
 (SELECT count(*) FROM assigned),(SELECT count(*) FROM offers),(SELECT count(*) FROM offers WHERE status='EXPIRED')
 FROM batch`, prefix).Scan(&n, &paid, &delivered, &cancelled, &assigned, &offers, &expired)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("orders=%d payments=%d delivered=%d cancelled=%d assignments=%d offers=%d expired=%d", n, paid, delivered, cancelled, assigned, offers, expired)
	var batches, rejected, retries, invalid int
	var mean float64
	err = tx.QueryRow(ctx, scope+`SELECT count(*),coalesce(avg(detour_seconds),0)::float8,
 (SELECT count(*) FROM assigned WHERE batch_rejected),
 (SELECT coalesce(sum(surge_retries),0) FROM batch),
 count(*) FILTER(WHERE r.closed_at IS NULL OR EXISTS(SELECT FROM delivery_route_stops s WHERE s.route_id=r.id AND
 (s.order_id NOT IN (r.first_order,r.second_order) OR (s.cancelled_at IS NULL AND s.completed_at IS NULL))))
 FROM delivery_routes r JOIN batch b ON b.id=r.second_order`, prefix).Scan(&batches, &mean, &rejected, &retries, &invalid)
	if err != nil || invalid != 0 {
		t.Fatal("route audit", invalid, err)
	}
	t.Logf("routes=%d rejected=%d mean_detour_s=%.2f surge_retries=%d", batches, rejected, mean, retries)
	if n != r.Config.Orders || n != r.Created || n != paid || n != delivered+cancelled || paid != r.Paid || delivered != r.Delivered || cancelled != r.Cancelled || assigned != r.Assigned {
		t.Error("incomplete or mismatched report")
	}
	checks := map[string]string{
		"duplicate assignments":    `SELECT order_id FROM assigned GROUP BY order_id HAVING count(*)>1`,
		"duplicate pending offers": `SELECT order_id FROM offers WHERE status='PENDING' GROUP BY order_id HAVING count(*)>1`,
		"unreleased reservations":  `SELECT id FROM offers WHERE status='PENDING'`,
		"expired acceptance":       `SELECT id FROM offers WHERE accepted_at>=expires_at`,
		"incorrect payment count":  `SELECT b.id FROM batch b LEFT JOIN payment_events p ON p.order_id=b.id GROUP BY b.id HAVING count(p.id)<>1`,
		"unpaid transition": `SELECT e.id FROM events e LEFT JOIN payment_events p ON p.order_id=e.order_id
 WHERE (e.new_status='ACCEPTED' OR e.event_type='OFFER_ACCEPTED') AND (p.id IS NULL OR p.created_at>e.created_at)`,
		"assigned after cancellation": `SELECT a.order_id FROM assigned a JOIN events e ON e.order_id=a.order_id WHERE e.new_status='CANCELLED' AND a.created_at>e.created_at`,
		"bad assignment or release": `SELECT b.id FROM batch b LEFT JOIN assigned a ON a.order_id=b.id LEFT JOIN offers f ON f.id=a.offer_id
 WHERE (b.status='DELIVERED' AND (a.order_id IS NULL OR b.rider_id IS DISTINCT FROM a.rider_id))
 OR (a.order_id IS NOT NULL AND (a.status<>b.status::text OR a.closed_at IS NULL OR f.status<>'ACCEPTED'))
 OR (SELECT count(*) FROM events e WHERE e.order_id=b.id AND e.new_status IN ('DELIVERED','CANCELLED'))<>1
 OR (SELECT count(*) FROM offers x WHERE x.order_id=b.id AND x.status='ACCEPTED')<> (a.order_id IS NOT NULL)::int`,
		"negative counters": `SELECT id FROM riders WHERE active_deliveries<0 OR reserved_slots<0`,
		"capacity exceeded": `SELECT id FROM riders WHERE active_deliveries+reserved_slots>capacity`,
		"counter drift": `SELECT r.id FROM riders r WHERE r.active_deliveries<>(SELECT count(*) FROM assignments a WHERE a.rider_id=r.id AND a.status='ACTIVE')
 OR r.reserved_slots<>(SELECT count(*) FROM dispatch_offers f WHERE f.rider_id=r.id AND f.status='PENDING')`,
	}
	for name, query := range checks {
		var count int
		if err := tx.QueryRow(ctx, scope+"SELECT count(*) FROM ("+query+") violations", prefix).Scan(&count); err != nil {
			t.Fatal(name, err)
		}
		if count != 0 {
			t.Errorf("%s: %d", name, count)
		}
	}
	// A reservation occupies a slot through expiration, cancellation or delivery.
	// At acceptance it becomes active without acquiring another slot.
	var peak, violations int
	err = tx.QueryRow(ctx, scope+`, intervals AS (
 SELECT f.rider_id,f.created_at,coalesce(a.closed_at,e.created_at,c.created_at) AS released
 FROM offers f LEFT JOIN assigned a ON a.offer_id=f.id
 LEFT JOIN events e ON e.offer_id=f.id AND e.event_type='OFFER_EXPIRED'
 LEFT JOIN events c ON c.order_id=f.order_id AND c.new_status='CANCELLED'
 ), changes AS (
 SELECT rider_id,created_at AS ts,1 AS delta FROM intervals
 UNION ALL SELECT rider_id,released,-1 FROM intervals
 ), loads AS (
 SELECT rider_id,sum(delta) OVER (PARTITION BY rider_id ORDER BY ts,delta ROWS UNBOUNDED PRECEDING) AS slots FROM changes
 ) SELECT coalesce(max(slots),0),count(*) FILTER (WHERE slots>capacity OR slots<0)
 FROM loads JOIN riders ON riders.id=loads.rider_id`, prefix).Scan(&peak, &violations)
	if err != nil || violations != 0 {
		t.Fatal("slot history", violations, err)
	}
	var offerP95, acceptP95 float64
	err = tx.QueryRow(ctx, scope+`, latency AS (
 SELECT extract(epoch FROM min(f.created_at)-e.created_at)*1000 AS offer_ms,
 extract(epoch FROM min(f.accepted_at)-e.created_at)*1000 AS accept_ms
 FROM events e JOIN offers f ON f.order_id=e.order_id WHERE e.event_type='STATUS' AND e.new_status='READY' GROUP BY e.id,e.created_at)
 SELECT coalesce(percentile_cont(0.95) WITHIN GROUP(ORDER BY offer_ms),0),
 coalesce(percentile_cont(0.95) WITHIN GROUP(ORDER BY accept_ms),0) FROM latency`, prefix).Scan(&offerP95, &acceptP95)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("checks=%d peak_slots=%d history_violations=%d db_ready_to_offer_p95_ms=%.2f db_ready_to_accept_p95_ms=%.2f", len(checks), peak, violations, offerP95, acceptP95)
}
