package config

import (
	"fmt"
	"net/netip"
	"os"
	"strconv"
	"strings"
)

type Bucket struct{ RPM, Burst int }
type Limits struct {
	Enabled bool
	Proxies []string
	Buckets map[string]Bucket
}

func flagValue(key string) (bool, error) {
	switch os.Getenv(key) {
	case "", "true":
		return true, nil
	case "false":
		return false, nil
	default:
		return false, fmt.Errorf("%s must be true or false", key)
	}
}

func integer(key string, fallback, limit int) (int, error) {
	raw := os.Getenv(key)
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 || n > limit {
		return 0, fmt.Errorf("%s must be between 1 and %d", key, limit)
	}
	return n, nil
}

func (c *Config) loadLimits() error {
	enabled, err := flagValue("RATE_LIMIT_ENABLED")
	if err != nil {
		return err
	}
	c.Limits = Limits{Enabled: enabled, Buckets: map[string]Bucket{
		"login": {10, 10}, "register": {10, 10}, "orders": {240, 100}, "location": {60, 12},
		"poll": {180, 30}, "support": {20, 5}, "eval": {10, 5},
	}}
	for name, v := range c.Limits.Buckets {
		prefix := "RATE_" + strings.ToUpper(name)
		v.RPM, err = integer(prefix+"_RPM", v.RPM, 60000)
		if err != nil {
			return err
		}
		v.Burst, err = integer(prefix+"_BURST", v.Burst, 10000)
		if err != nil {
			return err
		}
		c.Limits.Buckets[name] = v
	}
	if raw := os.Getenv("TRUSTED_PROXY_CIDRS"); raw != "" {
		for _, entry := range strings.Split(raw, ",") {
			p, err := netip.ParsePrefix(strings.TrimSpace(entry))
			if err != nil || p.Bits() == 0 {
				return fmt.Errorf("TRUSTED_PROXY_CIDRS requires explicit proxy CIDRs")
			}
			c.Limits.Proxies = append(c.Limits.Proxies, p.String())
		}
	}
	return nil
}
