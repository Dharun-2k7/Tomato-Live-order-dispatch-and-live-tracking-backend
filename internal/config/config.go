package config

import (
	"errors"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port                    int
	DatabaseURL             string
	MaxConnections          int32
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
	c.JWTSecret = strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if len(c.JWTSecret) < 32 {
		return Config{}, errors.New("JWT_SECRET must contain at least 32 bytes")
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
	return c, nil
}
