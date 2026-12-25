package config

import (
	"testing"
	"time"
)

func TestSupportConfig(t *testing.T) {
	var c Config
	t.Setenv("AI_ENABLED", "false")
	t.Setenv("AI_TIMEOUT_SECONDS", "3")
	t.Setenv("DELAY_SEARCH_SECONDS", "14")
	t.Setenv("GEMINI_MODEL", "")
	if err := c.loadSupport(); err != nil || c.AI.Enabled || c.AI.Model != FreeModel || c.AI.Timeout != 3*time.Second || c.Delays.RiderSearch != 14*time.Second {
		t.Fatal("settings ignored", err)
	}
	for key, bad := range map[string]string{"AI_ENABLED": "no", "AI_TIMEOUT_SECONDS": "31", "DELAY_PICKUP_SECONDS": "0", "DELAY_DELIVERY_SECONDS": "-1", "DELAY_RESTAURANT_SECONDS": "abc"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, bad)
			if c.loadSupport() == nil {
				t.Error("invalid setting accepted")
			}
		})
	}
}
