package dispatch

import (
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/tracking"
	"math"
	"slices"
	"testing"
)

func TestPlan(t *testing.T) {
	b := config.Batch{Pickup: 500, Drop: 2000, Delay: 300}
	e := tracking.ETA{SpeedKMH: 36, RoadFactor: 1, PickupSeconds: 120}
	var d []float64
	points := []float64{0, 10, 100, 20, 200}
	for _, a := range points {
		for _, z := range points {
			d = append(d, math.Abs(a-z))
		}
	}
	check := func(picked bool, want []int, delay int) {
		t.Helper()
		got, extra := plan(d, picked, b, e)
		if !slices.Equal(got, want) || extra != delay {
			t.Fatalf("got %v +%d", got, extra)
		}
	}
	check(false, []int{1, 3, 2, 4}, 120)
	check(true, []int{3, 2, 4}, 120)
	b.Delay = 119
	check(false, []int{1, 2, 3, 4}, 0)
	b.Pickup = 9
	check(false, nil, 0)
	b.Pickup = 10
	b.Drop = 99
	check(false, nil, 0)
}
