package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

const FreeModel = "gemini-3.5-flash-lite"

type AI struct {
	Enabled                 bool
	Provider, Model, APIKey string
	Timeout                 time.Duration
}

// Thresholds are operational review windows, not promised delivery times.
type Thresholds struct {
	Restaurant, RiderSearch, Pickup, Delivery time.Duration
}

func DefaultThresholds() Thresholds {
	return Thresholds{20 * time.Minute, 2 * time.Minute, 10 * time.Minute, 45 * time.Minute}
}

func (c *Config) loadSupport() error {
	c.AI = AI{Enabled: true, Provider: "gemini", Model: FreeModel, APIKey: strings.TrimSpace(os.Getenv("GEMINI_API_KEY")), Timeout: 8 * time.Second}
	if v := os.Getenv("AI_PROVIDER"); v != "" {
		c.AI.Provider = v
	}
	if v := os.Getenv("GEMINI_MODEL"); v != "" {
		c.AI.Model = v
	}
	switch os.Getenv("AI_ENABLED") {
	case "false":
		c.AI.Enabled = false
	case "", "true":
	default:
		return fmt.Errorf("AI_ENABLED must be true or false")
	}
	c.Delays = DefaultThresholds()
	for _, setting := range []struct {
		key   string
		value *time.Duration
		max   int
	}{
		{"AI_TIMEOUT_SECONDS", &c.AI.Timeout, 30},
		{"DELAY_RESTAURANT_SECONDS", &c.Delays.Restaurant, 86400},
		{"DELAY_SEARCH_SECONDS", &c.Delays.RiderSearch, 86400},
		{"DELAY_PICKUP_SECONDS", &c.Delays.Pickup, 86400},
		{"DELAY_DELIVERY_SECONDS", &c.Delays.Delivery, 86400},
	} {
		if raw := os.Getenv(setting.key); raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 1 || n > setting.max {
				return fmt.Errorf("%s must be between 1 and %d", setting.key, setting.max)
			}
			*setting.value = time.Duration(n) * time.Second
		}
	}
	return nil
}
