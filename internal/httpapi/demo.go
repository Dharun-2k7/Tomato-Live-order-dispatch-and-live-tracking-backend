package httpapi

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/time/rate"
)

func mountDemo(api *gin.RouterGroup, a accounts, cfg config.Config, o orderAPI) {
	// Always enforce these bounds even if general rate limits are disabled.
	limits := newRegistry(config.Limits{Enabled: true, Buckets: map[string]config.Bucket{
		"tour": {RPM: 4, Burst: 4}, "practice": {RPM: 6, Burst: 6}, "pay": {RPM: 10, Burst: 5},
	}})
	global := rate.NewLimiter(0.25, 8)
	signup := rate.NewLimiter(0.25, 12)
	demo := api.Group("/demo")
	demo.POST("/register", limits.limit("practice"), validate((*auth.Registration).Valid, func(c *gin.Context, r auth.Registration) {
		if !signup.Allow() {
			c.Header("Retry-After", "4")
			fail(c, 429, "RATE_LIMIT_EXCEEDED", "Please retry shortly.")
			return
		}
		workspace := auth.Practice
		r.Workspace = &workspace
		a.register(c, r)
	}))
	demo.POST("/sessions", limits.limit("tour"), func(c *gin.Context) {
		if !global.Allow() {
			c.Header("Retry-After", "4")
			fail(c, 429, "RATE_LIMIT_EXCEEDED", "Please retry the tour shortly.")
			return
		}
		a.tour(c)
	})
	// Construct a provider request inside Go and pass it through the same
	// signature verifier, parser and payment transaction as the webhook.
	demo.POST("/orders/:id/pay", authenticate(a.tokens), requireRole("customer"), checkOrderID, limits.limit("pay"),
		a.providerRequest(cfg, true), signedWebhook(cfg.WebhookSecret, cfg.WebhookToleranceSeconds), validate((*orders.Payment).Valid, o.pay))
}

func (a accounts) providerRequest(cfg config.Config, practice bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var total int64
		// A legacy customer can have both practice and public orders. Only the
		// restaurant's workspace determines which payment path is valid.
		err := a.pool.QueryRow(c.Request.Context(), `SELECT o.total FROM orders o
  JOIN users shop ON shop.id=o.restaurant_id JOIN users buyer ON buyer.id=o.customer_id
  WHERE o.id=$1 AND o.customer_id=$2 AND (
    ($3 AND shop.workspace IS NOT NULL AND shop.workspace=buyer.workspace) OR
    (NOT $3 AND shop.workspace IS NULL AND shop.email IS NOT NULL AND buyer.email IS NOT NULL
      AND o.restaurant_name IS NOT NULL AND o.delivery_address IS NOT NULL)
  )`, c.Param("id"), c.GetString("subject"), practice).Scan(&total)
		if err == pgx.ErrNoRows {
			fail(c, 403, "FORBIDDEN", "This order is unavailable for checkout.")
			return
		}
		if err != nil {
			internalError(c)
			return
		}
		p := orders.Payment{ID: "mock-" + uuid.NewString(), Type: "payment.succeeded"}
		p.Data.OrderID = c.Param("id")
		p.Data.Amount = total
		body, _ := json.Marshal(p)
		ts := time.Now().Unix()
		mac := hmac.New(sha256.New, []byte(cfg.WebhookSecret))
		fmt.Fprintf(mac, "%d.%s", ts, body)
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Request.Header.Set("X-Signature", fmt.Sprintf("t=%d,v1=%x", ts, mac.Sum(nil)))
	}
}

// A tour has one customer, shop and rider. No administrator is created.
func (a accounts) tour(c *gin.Context) {
	ctx := c.Request.Context()
	group := uuid.NewString()
	out := map[string]auth.Actor{}
	full := false
	err := pgx.BeginFunc(ctx, a.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(950815)"); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, "SELECT count(*)>=500 FROM users WHERE role='customer' AND workspace<>$1", auth.Practice).Scan(&full); err != nil || full {
			return err
		}
		for _, role := range []string{"customer", "restaurant", "rider"} {
			id := uuid.NewString()
			token, err := a.tokens.IssueTour(id, role)
			if err != nil {
				return err
			}
			out[role] = auth.Actor{ID: id, Token: token}
			if _, err = tx.Exec(ctx, "INSERT INTO users(id,role,workspace) VALUES($1,$2,$3)", id, role, group); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, "INSERT INTO restaurants(id,pickup) VALUES($1,ST_Point(77.6364,12.9784,4326)::geography)", out["restaurant"].ID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "INSERT INTO riders(id) VALUES($1)", out["rider"].ID)
		return err
	})
	if err != nil {
		internalError(c)
		return
	}
	if full {
		fail(c, 503, "TOUR_FULL", "This installation has reached its tour allowance.")
		return
	}
	c.JSON(201, out)
}
