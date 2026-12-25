package config

import (
	"fmt"
	"math"
	"os"
	"strconv"
)

type Surge struct {
	Enabled        bool
	Zone, Age      int
	Moderate, High float64
}

func (c *Config) loadSurge() error {
	s := &c.Surge
	var err error
	if s.Enabled, err = flagValue("SURGE_ENABLED"); err != nil {
		return err
	}
	if s.Zone, err = integer("SURGE_ZONE_METERS", 1500, 100000); err != nil {
		return err
	}
	if s.Age, err = integer("SURGE_AGE_SECONDS", 20, 3600); err != nil {
		return err
	}
	s.Moderate, s.High = 1, 2
	for k, target := range map[string]*float64{"SURGE_MODERATE": &s.Moderate, "SURGE_HIGH": &s.High} {
		if raw := os.Getenv(k); raw != "" {
			v, err := strconv.ParseFloat(raw, 64)
			if err != nil || !(v > 0) || math.IsInf(v, 0) {
				return fmt.Errorf("%s must be finite and positive", k)
			}
			*target = v
		}
	}
	if s.High <= s.Moderate {
		return fmt.Errorf("SURGE_HIGH must exceed SURGE_MODERATE")
	}
	return nil
}
