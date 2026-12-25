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
	cfg, err := Load()
	if err != nil || cfg.Port != 8080 || cfg.MaxConnections != 5 || cfg.WebhookToleranceSeconds != 300 {
		t.Fatal("incorrect defaults")
	}
	t.Setenv("PORT", "10000")
	t.Setenv("PAYMENT_WEBHOOK_TOLERANCE_SECONDS", "60")
	t.Setenv("DATABASE_MAX_CONNECTIONS", "3")
	cfg, err = Load()
	if err != nil || cfg.Port != 10000 || cfg.MaxConnections != 3 || cfg.WebhookToleranceSeconds != 60 {
		t.Fatal("incorrect override")
	}
	for _, tc := range []struct{ key, value string }{
		{"JWT_SECRET", "short"}, {"EVAL_ENABLED", "yes"}, {"DATABASE_URL", ""}, {"PORT", "invalid"}, {"PORT", "0"}, {"PORT", "65536"},
		{"DATABASE_MAX_CONNECTIONS", "0"}, {"DATABASE_MAX_CONNECTIONS", "11"},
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
