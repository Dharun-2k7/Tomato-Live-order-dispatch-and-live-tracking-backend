package httpapi

import (
	"strconv"
	"strings"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

// These read models bound response sizes. The existing order and offer handlers still
// own all state transitions.
func mountWorkspace(api *gin.RouterGroup, a accounts, cfg config.Config, o orderAPI) {
	mountCatalog(api, a, cfg, o)
	api.GET("/features", func(c *gin.Context) { c.JSON(200, gin.H{"demo": cfg.DemoEnabled, "mock_checkout": cfg.MockCheckout}) })
	signed := api.Group("", authenticate(a.tokens))
	signed.GET("/workspace", func(c *gin.Context) {
		readJSON(c, a.pool, `SELECT json_build_object('practice',workspace IS NOT NULL,'tour',workspace IS NOT NULL AND workspace<>$2) FROM users WHERE id=$1`, c.GetString("subject"), auth.Practice)
	})
	signed.GET("/restaurants", requireRole("customer"), func(c *gin.Context) {
		readJSON(c, a.pool, `SELECT coalesce(json_agg(s),'[]') FROM (
  SELECT r.id,ST_Y(r.pickup::geometry) lat,ST_X(r.pickup::geometry) lng FROM restaurants r
  JOIN users u ON u.id=r.id JOIN users buyer ON buyer.id=$1
  WHERE u.workspace IS NOT DISTINCT FROM buyer.workspace AND (u.email IS NOT NULL OR u.workspace IS NOT NULL)
  ORDER BY r.created_at DESC,r.id LIMIT 60)s`, c.GetString("subject"))
	})
	signed.GET("/orders", a.history)
	signed.GET("/riders/:id/activity", requireRole("rider"), requireOwner("id"), func(c *gin.Context) {
		readJSON(c, a.pool, `SELECT json_build_object('capacity',r.capacity,'reserved',r.reserved_slots,'active',r.active_deliveries,
 'seen',l.last_seen_at,'online',coalesce(l.last_seen_at>statement_timestamp()-interval '60 seconds',false),
 'position',CASE WHEN l.position IS NOT NULL THEN json_build_object('lat',ST_Y(l.position::geometry),'lng',ST_X(l.position::geometry)) END,
 'offers',coalesce((SELECT json_agg(json_build_object('offer_id',f.id,'expires_at',f.expires_at,'order_id',o.id,'restaurant_name',o.restaurant_name,'pickup_address',o.pickup_address,
 'pickup',json_build_object('lat',ST_Y(p.pickup::geometry),'lng',ST_X(p.pickup::geometry))))
 FROM dispatch_offers f JOIN orders o ON o.id=f.order_id JOIN restaurants p ON p.id=o.restaurant_id
 WHERE f.rider_id=r.id AND f.status='PENDING' AND f.expires_at>statement_timestamp()),'[]'),
 'now',statement_timestamp()) FROM riders r LEFT JOIN rider_locations l ON l.rider_id=r.id WHERE r.id=$1`, c.Param("id"))
	})
	signed.GET("/admin/overview", requireRole("admin"), func(c *gin.Context) { readJSON(c, a.pool, overviewSQL) })
	if cfg.DemoEnabled {
		mountDemo(api, a, cfg, o)
	}
}

func readJSON(c *gin.Context, db *pgxpool.Pool, query string, args ...any) {
	var data []byte
	if err := db.QueryRow(c.Request.Context(), query, args...).Scan(&data); err != nil {
		internalError(c)
		return
	}
	c.Data(200, "application/json", data)
}

func (a accounts) history(c *gin.Context) {
	page, e := strconv.Atoi(c.DefaultQuery("page", "1"))
	search := strings.ToLower(strings.TrimSpace(c.Query("q")))
	status := c.Query("status")
	if page < 1 || page > 100000 || e != nil || len(search) > 36 || len(status) > 16 {
		fail(c, 400, "INVALID_QUERY", "Check page, status and order ID.")
		return
	}
	// The only interpolated SQL comes from this fixed role map.
	where := map[string]string{"customer": "o.customer_id=$1", "restaurant": "o.restaurant_id=$1", "rider": "o.rider_id=$1", "admin": "$1::uuid IS NOT NULL"}[c.GetString("role")]
	if where == "" {
		fail(c, 403, "FORBIDDEN", "Unknown role.")
		return
	}
	readJSON(c, a.pool, `SELECT coalesce(json_agg(s),'[]') FROM (
 SELECT o.id,o.status,o.payment_status,o.total,o.items,o.restaurant_id,o.rider_id,o.created_at,
 o.restaurant_name,o.pickup_address,CASE WHEN o.customer_id=$1 OR (o.rider_id=$1 AND o.status IN ('READY','PICKED_UP')) THEN o.delivery_address END AS delivery_address,
 CASE WHEN o.tour_until IS NOT NULL THEN 'Tour' WHEN u.workspace IS NOT NULL THEN 'Practice' WHEN u.email IS NULL THEN 'Evaluation' ELSE 'Account' END AS source,
 json_build_object('lat',ST_Y(p.pickup::geometry),'lng',ST_X(p.pickup::geometry)) pickup,
 json_build_object('lat',ST_Y(o.delivery_location::geometry),'lng',ST_X(o.delivery_location::geometry)) destination
 FROM orders o JOIN restaurants p ON p.id=o.restaurant_id JOIN users u ON u.id=p.id
 WHERE `+where+` AND ($2='' OR strpos(o.id::text,$2)>0)
 AND ($3='' OR o.status::text=$3 OR ($3='ACTIVE' AND o.status NOT IN ('DELIVERED','CANCELLED')))
 ORDER BY o.created_at DESC,o.id LIMIT 21 OFFSET $4)s`, c.GetString("subject"), search, status, (page-1)*20)
}

// Fleet and order totals include every source. The client labels this scope.
const overviewSQL = `WITH online AS (
 SELECT r.capacity,r.reserved_slots+r.active_deliveries used,ST_Y(l.position::geometry) lat,ST_X(l.position::geometry) lng
 FROM riders r JOIN rider_locations l ON l.rider_id=r.id WHERE l.last_seen_at>statement_timestamp()-interval '60 seconds'
), first_offer AS (SELECT order_id,min(created_at) ts FROM dispatch_offers GROUP BY order_id)
SELECT json_build_object('total',count(*),'active',count(*) FILTER(WHERE status NOT IN ('DELIVERED','CANCELLED')),
'delivered',count(*) FILTER(WHERE status='DELIVERED'),'cancelled',count(*) FILTER(WHERE status='CANCELLED'),
'pending',count(*) FILTER(WHERE status='READY' AND rider_id IS NULL),
'assignments',(SELECT count(*) FROM assignments WHERE status='ACTIVE'),
'expired',(SELECT count(*) FROM dispatch_offers WHERE status='EXPIRED'),
'dispatch',(SELECT avg(extract(epoch FROM f.ts-e.created_at)) FROM order_events e JOIN first_offer f USING(order_id) WHERE e.new_status='READY' AND e.event_type='STATUS'),
'delivery',avg(extract(epoch FROM updated_at-created_at)) FILTER(WHERE status='DELIVERED'),
'routes',(SELECT count(*) FROM delivery_routes),'open_routes',(SELECT count(*) FROM delivery_routes WHERE closed_at IS NULL),
'rejected',(SELECT count(*) FROM assignments WHERE batch_rejected),
'online',(SELECT count(*) FROM online),'capacity',(SELECT coalesce(sum(capacity),0) FROM online),
'free',(SELECT coalesce(sum(capacity-used),0) FROM online),
'points',(SELECT coalesce(json_agg(p),'[]') FROM (SELECT lat,lng FROM online LIMIT 100)p),
'distribution',(SELECT coalesce(json_object_agg(status,n),'{}') FROM (SELECT status,count(*) n FROM orders GROUP BY status)d),
'trend',(SELECT json_agg(t ORDER BY hour) FROM (SELECT hour,count(o.id) orders FROM generate_series(date_trunc('hour',now())-interval '11 hours',date_trunc('hour',now()),interval '1 hour') hour
 LEFT JOIN orders o ON o.created_at>=hour AND o.created_at<hour+interval '1 hour' GROUP BY hour)t),
'events',(SELECT coalesce(json_agg(e),'[]') FROM (SELECT order_id,event_type,new_status,created_at FROM order_events ORDER BY created_at DESC LIMIT 8)e)
) FROM orders`
