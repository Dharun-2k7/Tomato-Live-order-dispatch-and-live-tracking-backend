package config

import "testing"

func TestLimits(t *testing.T) {
	for key, bad := range map[string]string{"RATE_LIMIT_ENABLED": "yes", "RATE_LOGIN_RPM": "0", "RATE_EVAL_BURST": "-1", "TRUSTED_PROXY_CIDRS": "0.0.0.0/0"} {
		t.Run(key, func(t *testing.T) {
			t.Setenv(key, bad)
			if (&Config{}).loadLimits() == nil {
				t.Fatal("invalid setting accepted")
			}
		})
	}
}
