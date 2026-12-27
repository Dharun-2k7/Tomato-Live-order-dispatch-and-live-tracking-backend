package httpapi

import (
	"errors"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/dispatch"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/locations"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/support"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/tracking"
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type accounts struct {
	pool   *pgxpool.Pool
	tokens auth.Tokens
}

type Services struct {
	Dispatch *dispatch.Service
	Tracking *tracking.Gateway
}

func Mount(router *gin.Engine, pool *pgxpool.Pool, cfg config.Config) (*Services, error) {
	provider, unavailable := support.NewProvider(cfg.AI)
	return mountWithSupport(router, pool, cfg, support.New(pool, cfg, provider, unavailable))
}

func mountWithSupport(router *gin.Engine, pool *pgxpool.Pool, cfg config.Config, help *support.Service) (*Services, error) {
	service, err := dispatch.New(pool, cfg)
	if err != nil {
		return nil, err
	}
	a := accounts{pool, auth.Tokens{DemoEnabled: cfg.DemoEnabled, Key: []byte(cfg.JWTSecret)}}
	router.RemoteIPHeaders = []string{"X-Forwarded-For"}
	if err := router.SetTrustedProxies(cfg.Limits.Proxies); err != nil {
		return nil, err
	}
	limits := newRegistry(cfg.Limits)
	docs(router)
	api := router.Group("/api")
	api.Use(func(c *gin.Context) { c.Header("Cache-Control", "no-store") })
	api.POST("/auth/register", limits.limit("register"), validate((*auth.Registration).Valid, a.register))
	api.POST("/auth/login", limits.limit("login"), validate((*auth.Credentials).Valid, a.login))
	api.GET("/auth/me", authenticate(a.tokens), a.me)
	assistance := supportAPI{help}
	api.POST("/support/ask", authenticate(a.tokens), requireRole("customer", "admin"), limits.limit("support"), validate((*question).valid, assistance.ask))
	api.GET("/admin/delays", authenticate(a.tokens), requireRole("admin"), assistance.delays)
	api.GET("/admin/surge", authenticate(a.tokens), requireRole("admin"), surgeArea(service.Surge))
	api.GET("/admin/live-surge", authenticate(a.tokens), requireRole("admin"), surgeArea(service.RegisteredSurge))
	if cfg.EvalEnabled {
		api.POST("/eval/actors", limits.limit("eval"), validate((*auth.ActorRequest).Valid, a.seed))
		api.GET("/eval/pickup", authenticate(a.tokens), requireRole("restaurant"), a.pickup)
	}

	api.POST("/riders/:id/location", authenticate(a.tokens), requireRole("rider"), requireOwner("id"),
		limits.limit("location"), updateLocation(locations.Store{Pool: pool}))

	offers := offerAPI{service}
	inbox := api.Group("/riders/:id/offers", authenticate(a.tokens), requireRole("rider"), requireOwner("id"))
	api.GET("/riders/:id/route", authenticate(a.tokens), requireRole("rider"), requireOwner("id"), limits.limit("poll"), riderRoute(pool))
	inbox.GET("", limits.limit("poll"), offers.list)
	inbox.POST("/:offerId/accept", offers.accept)
	o := orderAPI{store: orders.Store{Pool: pool, OnTransition: service.OnTransition}}
	group := api.Group("/orders", authenticate(a.tokens))
	group.POST("", requireRole("customer"), limits.limit("orders"), validate((*orders.CreateInput).Valid, o.create))
	group.GET("/:id", checkOrderID, o.get)
	gateway := tracking.New(pool, tracking.ETA{SpeedKMH: cfg.SpeedKMH, RoadFactor: cfg.RoadFactor, PickupSeconds: cfg.PickupSeconds})
	group.GET("/:id/track", requireRole("customer", "admin"), checkOrderID, track(gateway))
	group.POST("/:id/status", checkOrderID, validate((*statusInput).valid, o.transition))
	api.POST("/payments/webhook", signedWebhook(cfg.WebhookSecret, cfg.WebhookToleranceSeconds),
		validate((*orders.Payment).Valid, o.pay))
	mountWorkspace(api, a, cfg, o)
	return &Services{Dispatch: service, Tracking: gateway}, nil
}

func internalError(c *gin.Context) {
	fail(c, 500, "INTERNAL_ERROR", "Internal server error.")
}

func (a accounts) register(c *gin.Context, input auth.Registration) {
	u, err := auth.CreateAccount(c.Request.Context(), a.pool, input)
	var dbErr *pgconn.PgError
	if errors.As(err, &dbErr) && dbErr.Code == "23505" && dbErr.ConstraintName == "users_email_key" {
		fail(c, 409, "EMAIL_TAKEN", "Email is already registered.")
		return
	}
	if err != nil {
		internalError(c)
		return
	}
	c.JSON(201, u)
}

func (a accounts) login(c *gin.Context, input auth.Credentials) {
	u, err := auth.Login(c.Request.Context(), a.pool, input)
	if errors.Is(err, auth.ErrCredentials) {
		fail(c, 401, "INVALID_CREDENTIALS", "Invalid email or password.")
		return
	}
	if err != nil {
		internalError(c)
		return
	}
	token, err := a.tokens.Issue(u.ID, u.Role)
	if err != nil {
		internalError(c)
		return
	}
	c.JSON(200, gin.H{"token": token, "user": u})
}

func (a accounts) me(c *gin.Context) {
	u := auth.User{ID: c.GetString("subject"), Role: c.GetString("role")}
	err := a.pool.QueryRow(c.Request.Context(), "SELECT email FROM users WHERE id=$1 AND role=$2", u.ID, u.Role).Scan(&u.Email)
	if errors.Is(err, pgx.ErrNoRows) {
		fail(c, 401, "UNAUTHORIZED", "Account unavailable.")
		return
	}
	if err != nil {
		internalError(c)
		return
	}
	c.JSON(200, u)
}

func (a accounts) seed(c *gin.Context, r auth.ActorRequest) {
	actors, err := a.tokens.Seed(c.Request.Context(), a.pool, r)
	if err != nil {
		internalError(c)
		return
	}
	c.JSON(200, actors)
}

// Only return the signed-in restaurant's point. Keep the evaluator's seed JSON unchanged.
func (a accounts) pickup(c *gin.Context) {
	var lat, lng float64
	err := a.pool.QueryRow(c.Request.Context(),
		"SELECT ST_Y(pickup::geometry), ST_X(pickup::geometry) FROM restaurants WHERE id=$1",
		c.GetString("subject")).Scan(&lat, &lng)
	if err != nil {
		internalError(c)
		return
	}
	c.JSON(200, gin.H{"lat": lat, "lng": lng})
}
