package httpapi

import (
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
	"github.com/gin-gonic/gin"
)

// Publishing is explicit. Never list a registration, evaluator or private tour by default.
const shopFields = `SELECT r.id, r.display_name AS name,r.pickup_address AS address,r.accepting,r.menu,
  ST_Y(r.pickup::geometry) AS lat,ST_X(r.pickup::geometry) AS lng
  FROM restaurants r JOIN users u ON u.id=r.id
  WHERE u.workspace IS NULL AND u.email IS NOT NULL`

func mountCatalog(api *gin.RouterGroup, a accounts, cfg config.Config, o orderAPI) {
	api.GET("/catalog", func(c *gin.Context) {
		readJSON(c, a.pool, `WITH shops AS (`+shopFields+`
        AND r.accepting ORDER BY r.created_at DESC,r.id LIMIT 60)
    SELECT coalesce(json_agg(s),'[]') FROM (
      SELECT shops.*, (
        SELECT json_object_agg(name,units) FROM (
          SELECT dish->>'name' AS name,sum((dish->>'quantity')::int) AS units
          FROM (SELECT items FROM orders WHERE restaurant_id=shops.id AND status='DELIVERED'
                ORDER BY created_at DESC LIMIT 100) recent,
               jsonb_array_elements(recent.items) dish
          WHERE shops.menu @> jsonb_build_array(jsonb_build_object('name',dish->>'name'))
          GROUP BY 1
        ) counts
      ) AS popular FROM shops
    ) s`)
	})
	shop := api.Group("/restaurant", authenticate(a.tokens), requireRole("restaurant"))
	shop.GET("/menu", func(c *gin.Context) {
		readJSON(c, a.pool, `SELECT coalesce((SELECT row_to_json(s) FROM (`+shopFields+` AND r.id=$1)s),'null'::json)`, c.GetString("subject"))
	})
	shop.POST("/menu", validate((*orders.Menu).Valid, func(c *gin.Context, m orders.Menu) {
		tag, err := a.pool.Exec(c.Request.Context(), `
     UPDATE restaurants r SET display_name=$2,pickup_address=$3,accepting=$4,menu=$5
     FROM users u WHERE r.id=$1 AND u.id=r.id AND u.email IS NOT NULL AND u.workspace IS NULL`,
			c.GetString("subject"), m.Name, m.Address, m.Accepting, m.Dishes)
		if err != nil {
			internalError(c)
			return
		}
		if tag.RowsAffected() != 1 {
			fail(c, 403, "FORBIDDEN", "A registered restaurant is required.")
			return
		}
		c.JSON(200, m)
	}))
	if cfg.MockCheckout {
		limits := newRegistry(config.Limits{Enabled: true, Buckets: map[string]config.Bucket{"checkout": {RPM: 10, Burst: 5}}})
		api.POST("/orders/:id/checkout", authenticate(a.tokens), requireRole("customer"), checkOrderID, limits.limit("checkout"),
			a.providerRequest(cfg, false), signedWebhook(cfg.WebhookSecret, cfg.WebhookToleranceSeconds), validate((*orders.Payment).Valid, o.pay))
	}
}
