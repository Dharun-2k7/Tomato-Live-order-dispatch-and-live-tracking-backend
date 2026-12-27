package config

import (
	"errors"
	"math"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	DemoEnabled             bool
	MockCheckout            bool
	Batch                   Batch
	Surge                   Surge
	Limits                  Limits
	AI                      AI
	Delays                  Thresholds
	Port                    int
	DatabaseURL             string
	MaxConnections          int32
	DispatchWorkers         int
	DispatchRadius          int
	RoundDelay              int
	SpeedKMH                float64
	RoadFactor              float64
	PickupSeconds           int
	JWTSecret               string
	EvalEnabled             bool
	WebhookSecret           string
	WebhookToleranceSeconds int64
}

func Load() (Config, error) {
	c := Config{Port: 8080, DatabaseURL: os.Getenv("DATABASE_URL"), MaxConnections: 5}
	if c.DatabaseURL == "" {
		return Config{}, errors.New("DATABASE_URL is required")
	}
	if value := os.Getenv("PORT"); value != "" {
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			return Config{}, errors.New("PORT must be between 1 and 65535")
		}
		c.Port = port
	}
	if value := os.Getenv("DATABASE_MAX_CONNECTIONS"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 10 {
			return Config{}, errors.New("DATABASE_MAX_CONNECTIONS must be between 1 and 10")
		}
		c.MaxConnections = int32(n)
	}
	c.DispatchWorkers = min(3, max(1, int(c.MaxConnections)-2))
	c.DispatchRadius = 5000
	c.RoundDelay = 5
	for _, opt := range []struct {
		name   string
		target *int
		limit  int
	}{
		{"DISPATCH_WORKERS", &c.DispatchWorkers, max(1, int(c.MaxConnections)-1)},
		{"DISPATCH_RADIUS_METERS", &c.DispatchRadius, 100000},
		{"DISPATCH_ROUND_DELAY_SECONDS", &c.RoundDelay, 300},
	} {
		if value := os.Getenv(opt.name); value != "" {
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > opt.limit {
				return Config{}, errors.New(opt.name + " must be between 1 and " + strconv.Itoa(opt.limit))
			}
			*opt.target = n
		}
	}
	c.SpeedKMH, c.RoadFactor, c.PickupSeconds = 20, 1.3, 120
	for key, target := range map[string]*float64{"ETA_SPEED_KMH": &c.SpeedKMH, "ETA_ROAD_MULTIPLIER": &c.RoadFactor} {
		if raw := os.Getenv(key); raw != "" {
			n, err := strconv.ParseFloat(raw, 64)
			if err != nil || n <= 0 || math.IsNaN(n) || math.IsInf(n, 0) {
				return Config{}, errors.New(key + " must be finite and positive")
			}
			*target = n
		}
	}
	if raw := os.Getenv("ETA_PICKUP_SECONDS"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 0 || n > 86400 {
			return Config{}, errors.New("ETA_PICKUP_SECONDS must be between 0 and 86400")
		}
		c.PickupSeconds = n
	}
	c.JWTSecret = strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if len(c.JWTSecret) < 32 {
		return Config{}, errors.New("JWT_SECRET must contain at least 32 bytes")
	}
	switch os.Getenv("MOCK_CHECKOUT_ENABLED") {
	case "true":
		c.MockCheckout = true
	case "", "false":
	default:
		return Config{}, errors.New("MOCK_CHECKOUT_ENABLED must be true or false")
	}
	switch os.Getenv("DEMO_ENABLED") {
	case "true":
		c.DemoEnabled = true
	case "", "false":
	default:
		return Config{}, errors.New("DEMO_ENABLED must be true or false")
	}
	switch os.Getenv("EVAL_ENABLED") {
	case "true":
		c.EvalEnabled = true
	case "", "false":
	default:
		return Config{}, errors.New("EVAL_ENABLED must be true or false")
	}
	c.WebhookSecret = os.Getenv("PAYMENT_WEBHOOK_SECRET")
	if strings.TrimSpace(c.WebhookSecret) == "" {
		return Config{}, errors.New("PAYMENT_WEBHOOK_SECRET is required")
	}
	c.WebhookToleranceSeconds = 300
	if value := os.Getenv("PAYMENT_WEBHOOK_TOLERANCE_SECONDS"); value != "" {
		n, err := strconv.ParseInt(value, 10, 32)
		if err != nil || n < 1 {
			return Config{}, errors.New("PAYMENT_WEBHOOK_TOLERANCE_SECONDS must be a positive integer")
		}
		c.WebhookToleranceSeconds = n
	}
	if err := c.loadBatch(); err != nil {
		return Config{}, err
	}
	if err := c.loadSurge(); err != nil {
		return Config{}, err
	}
	if err := c.loadLimits(); err != nil {
		return Config{}, err
	}
	if err := c.loadSupport(); err != nil {
		return Config{}, err
	}
	return c, nil
}
