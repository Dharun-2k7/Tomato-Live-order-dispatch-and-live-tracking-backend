package config

type Batch struct {
	Enabled             bool
	Pickup, Drop, Delay int
}

func (c *Config) loadBatch() error {
	b := &c.Batch
	var err error
	if b.Enabled, err = flagValue("BATCHING_ENABLED"); err != nil {
		return err
	}
	if b.Pickup, err = integer("BATCH_PICKUP_METERS", 500, 100000); err != nil {
		return err
	}
	if b.Drop, err = integer("BATCH_DROP_METERS", 2000, 100000); err != nil {
		return err
	}
	b.Delay, err = integer("BATCH_DELAY_SECONDS", 300, 86400)
	return err
}
