// Package tracking reads committed order state and signals live subscribers.
package tracking

import (
	"math"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
)

// ETA uses metres from PostGIS and returns whole seconds, or nil when unavailable.
type ETA struct {
	SpeedKMH, RoadFactor float64
	PickupSeconds        int
}

func (e ETA) Seconds(status string, metres *float64, stale bool) *int {
	seconds := 0
	if status == orders.Delivered {
		return &seconds
	}
	if stale || metres == nil || *metres < 0 || e.SpeedKMH <= 0 || e.RoadFactor <= 0 {
		return nil
	}
	switch status {
	case orders.Ready:
		seconds = max(0, e.PickupSeconds)
	case orders.PickedUp:
	default:
		return nil
	}
	travel := *metres * e.RoadFactor * 3.6 / e.SpeedKMH
	if math.IsNaN(travel) || travel > math.MaxInt32-float64(seconds) {
		return nil
	}
	seconds += int(math.Ceil(travel))
	return &seconds
}
