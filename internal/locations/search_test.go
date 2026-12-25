package locations

import (
	"math"
	"testing"
)

func TestSearchOptions(t *testing.T) {
	for _, q := range []Search{{}, {Lat: 90, Lng: 180}, {Lat: -90, Lng: -180}} {
		opts, err := q.normalized()
		if err != nil || opts.Limit != 10 || opts.RadiusMeters != 5000 {
			t.Fatalf("invalid defaults: %+v %v", opts, err)
		}
	}
	for _, q := range []Search{
		{Lat: -91}, {Lat: 91}, {Lng: 181}, {Lng: -181}, {Lat: math.NaN()}, {Lng: math.Inf(1)},
		{RadiusMeters: -1}, {RadiusMeters: math.NaN()}, {RadiusMeters: math.Inf(1)}, {Limit: -1},
	} {
		if _, err := q.normalized(); err == nil {
			t.Errorf("accepted %+v", q)
		}
	}
}
