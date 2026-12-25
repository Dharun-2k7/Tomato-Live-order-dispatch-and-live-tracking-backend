package main

import (
	"context"
	"math"
	"math/rand"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
)

type rider struct {
	actor
	pos, target point
	rng         *rand.Rand
	trips       []*job
	paired      bool
	plan        []struct {
		ID   string `json:"order_id"`
		Kind string
	}
	picked                         bool
	lastMove, lastPing, pauseUntil time.Time
}

func longitudeScale(lat float64) float64 { return 111320 * math.Cos(lat*math.Pi/180) }
func randomPoint(rng *rand.Rand, c config) point {
	return point{c.Lat + (rng.Float64()-.5)*260/111320, c.Lng + (rng.Float64()-.5)*260/longitudeScale(c.Lat)}
}

// Local tangent plane for the small synthetic neighbourhood. Never overshoot a stop.
func move(p, target point, metres float64) point {
	d := math.Hypot((target.Lat-p.Lat)*111320, (target.Lng-p.Lng)*longitudeScale(p.Lat))
	if d <= metres {
		return target
	}
	return point{p.Lat + (target.Lat-p.Lat)*metres/d, p.Lng + (target.Lng-p.Lng)*metres/d}
}
func (r *rider) ping(ctx context.Context, s *simulation) {
	var result struct {
		Rider   string `json:"rider_id"`
		Updated bool
		At      time.Time `json:"updated_at"`
	}
	start := time.Now()
	r.lastPing = start
	if s.call(ctx, "location", "/api/riders/"+r.ID+"/location", bearer(r.actor), body(r.pos), &result, 200) == 0 {
		return
	}
	if result.Rider != r.ID || !result.Updated || result.At.IsZero() {
		s.m.fail("location not committed")
		return
	}
	s.m.Lock()
	s.m.Pings++
	s.m.sent[pingKey{r.ID, result.At.UnixMicro()}] = start
	s.m.Unlock()
}

func (r *rider) drive(stop context.Context, ctx context.Context, s *simulation, i int) {
	// Offset inbox polls to avoid sending a full fleet in one burst.
	if !sleep(stop, time.Duration(i)*s.c.Poll/time.Duration(s.c.Riders)) {
		return
	}
	r.lastMove = time.Now()
	r.target = randomPoint(r.rng, s.c)
	polls := time.NewTicker(s.c.Poll)
	defer polls.Stop()
	pings := time.NewTicker(s.c.Ping)
	defer pings.Stop()
	steps := time.NewTicker(250 * time.Millisecond)
	defer steps.Stop()
	for {
		select {
		case <-stop.Done():
			return
		case <-steps.C:
			if time.Now().After(r.pauseUntil) {
				if !r.pauseUntil.IsZero() {
					r.pauseUntil = time.Time{}
					r.ping(ctx, s)
					pings.Reset(s.c.Ping)
					continue
				}
				r.step(ctx, s)
			}
		case <-pings.C:
			if time.Now().After(r.pauseUntil) {
				r.ping(ctx, s)
			}
		case <-polls.C:
			if time.Now().After(r.pauseUntil) && len(r.trips) < r.Capacity {
				r.poll(ctx, s)
			}
		}
	}
}

func (r *rider) step(ctx context.Context, s *simulation) {
	now := time.Now()
	distance := now.Sub(r.lastMove).Seconds() * s.c.Speed / 3.6
	r.lastMove = now
	if len(r.trips) == 0 {
		r.pos = move(r.pos, r.target, distance)
		if r.pos == r.target {
			r.target = randomPoint(r.rng, s.c)
		}
		return
	}
	if s.c.Mode == "batching" && !r.paired {
		return
	}
	index := 0
	if len(r.plan) > 0 {
		index = slices.IndexFunc(r.trips, func(j *job) bool { return j.id == r.plan[0].ID })
		if index < 0 {
			s.m.fail("unknown route stop")
			r.plan = nil
			return
		}
		r.picked = r.plan[0].Kind == "DELIVERED"
	}
	j := r.trips[index]
	target := j.pickup
	if r.picked {
		target = j.destination
	}
	r.pos = move(r.pos, target, distance)
	if r.pos != target {
		return
	}
	if len(r.plan) > 0 {
		r.plan = r.plan[1:]
	}
	if !r.picked {
		if !s.status(ctx, j, r.actor, "PICKED_UP") {
			r.trips = slices.Delete(r.trips, index, index+1)
			return
		}
		s.m.Lock()
		s.m.PickedUp++
		s.m.Unlock()
		r.picked = true
		return
	}
	if s.status(ctx, j, r.actor, "DELIVERED") {
		s.verifyFinal(ctx, j, r.ID, "DELIVERED")
	}
	r.trips = slices.Delete(r.trips, index, index+1)
	r.picked = false
}

func (r *rider) poll(ctx context.Context, s *simulation) {
	var inbox struct{ Offers []offer }
	if s.call(ctx, "offers", "/api/riders/"+r.ID+"/offers", bearer(r.actor), nil, &inbox, 200) == 0 {
		return
	}
	if inbox.Offers == nil {
		s.m.fail("missing offers array")
		return
	}
	if len(inbox.Offers)+len(r.trips) > r.Capacity {
		s.m.Lock()
		s.m.ObservedCapacityViolations++
		s.m.Unlock()
	}
	for _, f := range inbox.Offers {
		value, ok := s.jobs.Load(f.Order)
		if !ok || uuid.Validate(f.ID) != nil {
			s.m.fail("foreign or invalid offer")
			continue
		}
		if _, seen := s.seen.LoadOrStore(f.ID, true); seen {
			continue
		}
		j := value.(*job)
		observed := time.Since(j.ready)
		_, repeat := s.first.LoadOrStore(j.id, r.ID)
		s.m.Lock()
		s.m.ObservedOffers++
		if !repeat {
			s.m.offers = append(s.m.offers, observed)
		}
		s.m.Unlock()
		if (s.c.Mode == "recovery" || s.c.Mode == "race") && j.index == 0 {
			if !repeat {
				// Wait the actual production deadline. Keep the inbox and other riders running.
				s.late.Go(func() {
					if !sleep(ctx, 31*time.Second) {
						return
					}
					if s.call(ctx, "accept", r.acceptPath(f), bearer(r.actor), []byte{}, "OFFER_EXPIRED", 409) == 409 {
						s.m.Lock()
						s.m.ConfirmedExpiredOffers++
						s.m.Unlock()
					}
				})
				continue
			}
			original, _ := s.first.Load(j.id)
			if original == r.ID && s.c.Mode == "recovery" {
				s.m.fail("expired offer returned to original rider")
			}
		}
		if len(r.trips) >= r.Capacity {
			continue
		}
		r.accept(ctx, s, j, f)
	}
}
func (r *rider) acceptPath(f offer) string {
	return "/api/riders/" + r.ID + "/offers/" + f.ID + "/accept"
}

func (r *rider) accept(ctx context.Context, s *simulation, j *job, f offer) {
	cancelRace := s.c.Mode == "race" && j.index == 1
	attempts := 1
	if s.c.Mode == "race" {
		attempts = 8
	}
	var wins atomic.Int32
	attempt := func() {
		var result offer
		want := []int{200}
		if attempts > 1 {
			want = append(want, 409)
		}
		if s.call(ctx, "accept", r.acceptPath(f), bearer(r.actor), []byte{}, &result, want...) == 200 {
			if result != f {
				s.m.fail("wrong accepted offer")
			}
			wins.Add(1)
		}
	}
	if attempts == 1 {
		attempt()
	} else {
		var wg sync.WaitGroup
		start := make(chan struct{})
		for range attempts {
			wg.Go(func() { <-start; attempt() })
		}
		if cancelRace {
			wg.Go(func() { <-start; s.status(ctx, j, j.shop, "CANCELLED") })
		}
		close(start)
		wg.Wait()
	}
	if wins.Load() > 0 {
		_, duplicate := s.assigned.LoadOrStore(j.id, r.ID)
		s.m.Lock()
		s.m.Assigned++
		s.m.accepts = append(s.m.accepts, time.Since(j.ready))
		if duplicate || wins.Load() > 1 {
			s.m.DuplicateAssignments++
		}
		s.m.Unlock()
	} else if !cancelRace {
		s.m.fail("no acceptance winner")
		return
	}
	if cancelRace {
		s.verifyFinal(ctx, j, r.ID, "CANCELLED")
		return
	}
	var o order
	if s.call(ctx, "order", j.path(), bearer(j.customer), nil, &o, 200) == 0 {
		return
	}
	if o.Payment != "PAID" {
		s.m.Lock()
		s.m.ObservedUnpaidAssignments++
		s.m.Unlock()
	}
	if !o.matches(j, "READY", "PAID") || o.Rider != r.ID {
		s.m.fail("assignment mismatch")
		return
	}
	r.trips = append(r.trips, j)
	if len(r.trips) == 2 {
		r.paired = true
		var route struct {
			Stops []struct {
				ID   string `json:"order_id"`
				Kind string
			}
		}
		if s.call(ctx, "route", "/api/riders/"+r.ID+"/route", bearer(r.actor), nil, &route, 200) == 200 {
			r.plan = route.Stops
			if s.c.Mode == "batching" && (len(r.plan) > 0) == s.c.Incompatible {
				s.m.fail("unexpected route compatibility")
			}
		}
	}
	if len(r.trips) == 1 {
		r.lastMove = time.Now()
	}
	if s.c.Mode == "recovery" && j.index == 0 {
		r.pauseUntil = time.Now().Add(65 * time.Second)
		r.lastMove = r.pauseUntil
	}
}
