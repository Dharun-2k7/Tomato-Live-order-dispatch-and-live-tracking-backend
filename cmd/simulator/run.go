package main

import (
	"context"
	"fmt"
	"math/rand"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
)

type simulation struct {
	c                     config
	secret                string
	m                     *metrics
	client                *http.Client
	slots                 chan struct{}
	a                     actors
	pickups               []point
	jobs                  sync.Map // order ID -> immutable job, published immediately before READY
	seen, first, assigned sync.Map
	streams, late         sync.WaitGroup
}
type job struct {
	index               int
	customer, shop      actor
	pickup, destination point
	id                  string
	ready               time.Time
}

func (j *job) path() string { return "/api/orders/" + j.id }

func newSimulation(c config, secret string) *simulation {
	id := uuid.NewString()
	if c.Report == "" {
		c.Report = "reports/" + c.Mode + "-" + id + ".json"
	}
	transport := &http.Transport{MaxIdleConnsPerHost: c.Concurrency, IdleConnTimeout: 30 * time.Second, ResponseHeaderTimeout: c.Timeout}
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	m := &metrics{report: report{RunID: id, Config: c, Started: time.Now().UTC(), Events: map[string]int{}, Errors: map[string]int{}},
		endpoints: map[string][]time.Duration{}, sent: map[pingKey]time.Time{}, received: map[pingKey][]time.Time{}}
	return &simulation{c: c, secret: secret, m: m, slots: make(chan struct{}, c.Concurrency), client: client}
}

func sleep(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return ctx.Err() == nil
	case <-ctx.Done():
		return false
	}
}

func (s *simulation) run(parent context.Context) {
	defer s.client.CloseIdleConnections()
	if !s.seed(parent) {
		s.m.fail("actor setup failed")
		return
	}
	c := s.c
	if c.Mode == "rate-limit" {
		s.rateCheck(parent)
		return
	}
	rng := rand.New(rand.NewSource(c.Seed))
	// Precompute routes so scheduling cannot change the random sequence.
	riders := make([]*rider, len(s.a.Riders))
	var initial sync.WaitGroup
	for i, a := range s.a.Riders {
		r := &rider{actor: a, pos: randomPoint(rng, c), rng: rand.New(rand.NewSource(c.Seed + int64(i) + 1))}
		riders[i] = r
		initial.Go(func() { r.ping(parent, s) })
	}
	initial.Wait()
	if s.m.UnexpectedFailures != 0 {
		return
	}
	queue := make(chan *job, c.Concurrency)
	s.m.WindowStart = time.Now().UTC()
	s.m.WindowEnd = s.m.WindowStart.Add(c.Duration)
	ctx, cancel := context.WithDeadline(parent, s.m.WindowEnd.Add(c.Drain))
	defer cancel()
	workers, drivers := sync.WaitGroup{}, sync.WaitGroup{}
	drive, stopDrivers := context.WithCancel(ctx)
	for i, r := range riders {
		drivers.Go(func() { r.drive(drive, ctx, s, i) })
	}
	for range min(c.Concurrency, c.Orders) {
		workers.Go(func() {
			for j := range queue {
				if !time.Now().Before(s.m.WindowEnd) {
					return
				}
				if !s.place(ctx, j) {
					s.m.fail("incomplete order setup")
				}
			}
		})
	}
	fmt.Printf("Run %s: scheduling %d orders in %s with %d riders\n", s.m.RunID, c.Orders, c.Duration, c.Riders)
generate:
	for i := range c.Orders {
		due := s.m.WindowStart.Add(time.Duration(i) * c.Duration / time.Duration(c.Orders))
		if !sleep(ctx, time.Until(due)) || !time.Now().Before(s.m.WindowEnd) {
			break
		}
		k := rng.Intn(c.Restaurants)
		j := &job{index: i, customer: s.a.Customers[i%c.Customers], shop: s.a.Restaurants[k], pickup: s.pickups[k], destination: randomPoint(rng, c)}
		if c.Mode == "batching" && c.Incompatible && i == 1 {
			j.destination.Lat += 0.023
		}
		select {
		case queue <- j:
		case <-ctx.Done():
			break generate
		case <-time.After(time.Until(s.m.WindowEnd)):
			break generate
		}
	}
	close(queue)
	workers.Wait()
	if c.Mode == "surge" {
		s.addSupply(drive, ctx, &drivers)
	}
	for sleep(ctx, 100*time.Millisecond) {
		s.m.Lock()
		done := s.m.Delivered+s.m.Cancelled == s.m.Created
		s.m.Unlock()
		if done && !time.Now().Before(s.m.WindowEnd) {
			break
		}
	}
	stopDrivers()
	drivers.Wait()
	s.late.Wait()
	s.streams.Wait()
	if ctx.Err() != nil {
		s.m.fail("deadline or interruption")
	}
}

// Hold back the entire fleet for ten seconds. Seed actual fresh riders via
// the evaluation API. No synthetic change to a production timeout is needed.
func (s *simulation) addSupply(stop, ctx context.Context, drivers *sync.WaitGroup) {
	if !sleep(ctx, time.Until(s.m.WindowStart.Add(10*time.Second))) {
		return
	}
	s.m.WaitingBeforeSupply = s.m.Ready
	var group actors
	c := s.c
	data := body(map[string]any{"riders": c.Riders, "customers": 0, "restaurants": 0, "near": point{c.Lat, c.Lng}, "rider_capacity": c.Capacity})
	if s.call(ctx, "actors", "/api/eval/actors", nil, data, &group, 200) == 0 || len(group.Riders) != c.Riders {
		s.m.fail("supply count mismatch")
		return
	}
	for i, a := range group.Riders {
		if a.Capacity != c.Capacity || uuid.Validate(a.ID) != nil || a.Token == "" {
			s.m.fail("invalid rider")
			return
		}
		rng := rand.New(rand.NewSource(c.Seed + int64(i) + 1))
		r := &rider{actor: a, pos: randomPoint(rng, c), rng: rng}
		drivers.Go(func() { r.ping(ctx, s); r.drive(stop, ctx, s, i) })
	}
	if sleep(ctx, 3*time.Second) {
		s.m.Lock()
		s.m.WaitingThreeSecondsLater = s.m.Ready - s.m.Assigned
		fmt.Println("Unassigned before supply and three seconds later:", s.m.WaitingBeforeSupply, s.m.WaitingThreeSecondsLater)
		s.m.Unlock()
	}
}

func (s *simulation) place(ctx context.Context, j *job) bool {
	data := body(map[string]any{"restaurant_id": j.shop.ID, "total": 45000, "delivery_location": j.destination})
	h := bearer(j.customer)
	h["Idempotency-Key"] = fmt.Sprintf("sim:%s:%d", s.m.RunID, j.index)
	var o order
	if s.call(ctx, "orders", "/api/orders", h, data, &o, 201) == 0 || uuid.Validate(o.ID) != nil {
		return false
	}
	j.id = o.ID
	if !o.matches(j, "PLACED", "PENDING") {
		return false
	}
	s.m.Lock()
	s.m.Created++
	if time.Now().Before(s.m.WindowEnd) {
		s.m.CreatedInWindow++
	}
	s.m.Unlock()
	if j.index == 0 || s.c.Mode == "race" {
		var replay order
		if s.call(ctx, "orders", "/api/orders", h, data, &replay, 201) == 0 || replay != o {
			return false
		}
	}
	if j.index == 0 {
		s.call(ctx, "track", j.path()+"/track", nil, nil, "UNAUTHORIZED", 401)
		if len(s.a.Customers) > 1 {
			s.call(ctx, "track", j.path()+"/track", bearer(s.a.Customers[1]), nil, "FORBIDDEN", 403)
		}
		s.ask(ctx, j, "Where is my order?", "PLACED", "PAYMENT_PENDING", "placed")
		s.ask(ctx, j, "Why is my order late?", "PLACED", "PAYMENT_PENDING", "pending")
	}
	if j.index < s.c.SSE && !s.subscribe(ctx, j) {
		return false
	}
	if !s.pay(ctx, j) {
		return false
	}
	s.m.Lock()
	s.m.Paid++
	s.m.Unlock()
	if !s.status(ctx, j, j.shop, "ACCEPTED") {
		return false
	}
	s.m.Lock()
	s.m.Accepted++
	s.m.Unlock()
	if j.index == 0 {
		s.ask(ctx, j, "Has a rider been assigned?", "ACCEPTED", "ON_TIME", "no active rider")
	}
	j.ready = time.Now()
	if _, dup := s.jobs.LoadOrStore(j.id, j); dup {
		return false
	}
	if !s.status(ctx, j, j.shop, "READY") {
		return false
	}
	s.m.Lock()
	s.m.Ready++
	s.m.Unlock()
	return true
}

func (s *simulation) verifyFinal(ctx context.Context, j *job, riderID, state string) {
	var o order
	payment := "PAID"
	if state == "CANCELLED" {
		payment = "REFUND_REQUIRED"
	}
	if s.call(ctx, "order", j.path(), bearer(j.customer), nil, &o, 200) == 0 || !o.matches(j, state, payment) || (state == "DELIVERED" && o.Rider != riderID) {
		s.m.fail("final order mismatch")
		return
	}
	if j.index == 0 && state == "DELIVERED" {
		s.ask(ctx, j, "Has my food been delivered?", state, state, "delivery was recorded")
	}
	s.m.Lock()
	defer s.m.Unlock()
	if state == "DELIVERED" {
		s.m.Delivered++
		if time.Now().Before(s.m.WindowEnd) {
			s.m.DeliveredInWindow++
		} else {
			s.m.DeliveredDuringDrain++
		}
	} else {
		s.m.Cancelled++
		if !time.Now().Before(s.m.WindowEnd) {
			s.m.CancelledDuringDrain++
		}
	}
}
