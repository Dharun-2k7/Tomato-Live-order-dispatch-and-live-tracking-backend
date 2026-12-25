package config

import "testing"

func TestLoad(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://localhost/test")
	t.Setenv("JWT_SECRET", "test-only-signing-key-32-bytes-long")
	t.Setenv("EVAL_ENABLED", "")
	t.Setenv("PAYMENT_WEBHOOK_SECRET", "unit-test-only")
	t.Setenv("PAYMENT_WEBHOOK_TOLERANCE_SECONDS", "")
	t.Setenv("PORT", "")
	t.Setenv("DATABASE_MAX_CONNECTIONS", "")
	t.Setenv("DISPATCH_WORKERS", "")
	t.Setenv("DISPATCH_RADIUS_METERS", "")
	t.Setenv("DISPATCH_ROUND_DELAY_SECONDS", "")
	cfg, err := Load()
	if err != nil || cfg.Port != 8080 || cfg.MaxConnections != 5 || cfg.WebhookToleranceSeconds != 300 || cfg.DispatchWorkers != 3 || cfg.DispatchRadius != 5000 || cfg.RoundDelay != 5 {
		t.Fatal("incorrect defaults")
	}
	t.Setenv("PORT", "10000")
	t.Setenv("PAYMENT_WEBHOOK_TOLERANCE_SECONDS", "60")
	t.Setenv("DATABASE_MAX_CONNECTIONS", "3")
	t.Setenv("DISPATCH_WORKERS", "2")
	t.Setenv("DISPATCH_RADIUS_METERS", "2100")
	t.Setenv("DISPATCH_ROUND_DELAY_SECONDS", "10")
	cfg, err = Load()
	if err != nil || cfg.Port != 10000 || cfg.MaxConnections != 3 || cfg.WebhookToleranceSeconds != 60 || cfg.DispatchWorkers != 2 || cfg.DispatchRadius != 2100 || cfg.RoundDelay != 10 {
		t.Fatal("incorrect override")
	}
	for _, tc := range []struct{ key, value string }{
		{"JWT_SECRET", "short"}, {"EVAL_ENABLED", "yes"}, {"DATABASE_URL", ""}, {"PORT", "invalid"}, {"PORT", "0"}, {"PORT", "65536"},
		{"DATABASE_MAX_CONNECTIONS", "0"}, {"DATABASE_MAX_CONNECTIONS", "11"},
		{"DISPATCH_WORKERS", "3"}, {"DISPATCH_WORKERS", "-2"}, {"DISPATCH_RADIUS_METERS", "0"}, {"DISPATCH_ROUND_DELAY_SECONDS", "301"},
		{"PAYMENT_WEBHOOK_SECRET", " "}, {"PAYMENT_WEBHOOK_TOLERANCE_SECONDS", "-1"},
		{"PAYMENT_WEBHOOK_TOLERANCE_SECONDS", "0"}, {"PAYMENT_WEBHOOK_TOLERANCE_SECONDS", "abc"},
	} {
		t.Run(tc.key+"="+tc.value, func(t *testing.T) {
			t.Setenv(tc.key, tc.value)
			if _, err := Load(); err == nil {
				t.Error("expected invalid configuration")
			}
		})
	}
}
