package main

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

type distribution struct {
	Samples                            int
	MeanMS, P50MS, P95MS, P99MS, MaxMS float64
}

func summarize(ds []time.Duration) distribution {
	if len(ds) == 0 {
		return distribution{}
	}
	slices.Sort(ds)
	sum := 0.0
	for _, v := range ds {
		sum += float64(v) / 1e6
	}
	p := func(q float64) float64 { return float64(ds[int(math.Ceil(q*float64(len(ds))))-1]) / 1e6 }
	return distribution{len(ds), sum / float64(len(ds)), p(.5), p(.95), p(.99), p(1)}
}

type report struct {
	WaitingBeforeSupply, WaitingThreeSecondsLater                                                                       int
	RejectedAuth, Unexpected429, Expected429                                                                            int
	Config                                                                                                              config
	RunID                                                                                                               string
	Started, WindowStart, WindowEnd, Finished                                                                           time.Time
	ElapsedSeconds, RequestsPerSecond, CreatedPerWindowSecond                                                           float64
	Requests, Successful, ExpectedRejections, UnexpectedFailures                                                        int
	Errors                                                                                                              map[string]int
	Created, CreatedInWindow, Paid, Accepted, Ready, Assigned, PickedUp, Delivered, Cancelled, Outstanding              int
	DeliveredInWindow, DeliveredDuringDrain, CancelledDuringDrain                                                       int
	ObservedOffers, ConfirmedExpiredOffers, DuplicateAssignments, ObservedCapacityViolations, ObservedUnpaidAssignments int
	// A public client cannot see these. JSON null means unmeasured.
	NegativeCounters, InternalCapacityViolations, ServerAssignmentLatencyMS                       *int
	Pings, SSEConnections, TrackingEvents, UnexpectedDisconnects, CrossOrderEvents, SupportChecks int
	Events                                                                                        map[string]int
	HTTP, ReadyToObservedOffer, ReadyToAcceptResponse, PingToSSE                                  distribution
	ByEndpoint                                                                                    map[string]distribution
}

type metrics struct {
	sync.Mutex
	report
	http, offers, accepts []time.Duration
	endpoints             map[string][]time.Duration
	sent                  map[pingKey]time.Time
	received              map[pingKey][]time.Time
}
type pingKey struct {
	rider string
	stamp int64
}

func (m *metrics) fail(reason string) {
	m.Lock()
	defer m.Unlock()
	m.UnexpectedFailures++
	m.Errors[reason]++
}
func (m *metrics) record(path string, start time.Time, code int, valid bool) {
	elapsed := time.Since(start)
	m.Lock()
	defer m.Unlock()
	m.Requests++
	if code == 429 {
		if valid {
			m.Expected429++
		} else {
			m.Unexpected429++
		}
	}
	if valid && (code == 401 || code == 403) && path == "GET track" {
		m.RejectedAuth++
	}
	m.http = append(m.http, elapsed)
	m.endpoints[path] = append(m.endpoints[path], elapsed)
	switch {
	case !valid:
		m.UnexpectedFailures++
		m.Errors[fmt.Sprintf("%s HTTP %d or invalid payload", path, code)]++
	case code >= 400:
		m.ExpectedRejections++
	default:
		m.Successful++
	}
}

func (s *simulation) finish() bool {
	m := s.m
	r := &m.report
	r.Finished = time.Now().UTC()
	r.ElapsedSeconds = r.Finished.Sub(r.Started).Seconds()
	r.RequestsPerSecond = float64(r.Requests) / r.ElapsedSeconds
	r.CreatedPerWindowSecond = float64(r.CreatedInWindow) / s.c.Duration.Seconds()
	r.Outstanding = r.Created - r.Delivered - r.Cancelled
	r.HTTP = summarize(m.http)
	r.ReadyToObservedOffer = summarize(m.offers)
	r.ReadyToAcceptResponse = summarize(m.accepts)
	var frames []time.Duration
	for k, arrivals := range m.received {
		if start, ok := m.sent[k]; ok {
			for _, at := range arrivals {
				if !at.Before(start) {
					frames = append(frames, at.Sub(start))
				}
			}
		}
	}
	r.PingToSSE = summarize(frames)
	r.ByEndpoint = map[string]distribution{}
	for key, ds := range m.endpoints {
		r.ByEndpoint[key] = summarize(ds)
	}
	if r.CreatedInWindow != s.c.Orders || r.Paid != r.Created || r.Ready != r.Created || r.Outstanding != 0 {
		m.fail("generation or completion target missed")
	}
	if r.DuplicateAssignments+r.ObservedCapacityViolations+r.ObservedUnpaidAssignments+r.CrossOrderEvents > 0 {
		m.fail("observed invariant violation")
	}
	if s.c.SSE > 0 && (r.Events["snapshot"] < s.c.SSE || r.Events["delivered"]+r.Events["cancelled"] != s.c.SSE) {
		m.fail("incomplete tracking")
	}
	if s.c.Mode == "recovery" && (r.Events["rider_offline"] == 0 || r.Events["rider_online"] == 0 || r.SSEConnections <= s.c.SSE) {
		m.fail("recovery evidence missing")
	}
	if (s.c.Mode == "race" || s.c.Mode == "recovery") && r.ConfirmedExpiredOffers == 0 {
		m.fail("no expired offer confirmed")
	}
	if s.c.Mode == "race" && r.Cancelled != 1 {
		m.fail("missing cancellation")
	}
	fmt.Printf("%s %s seed=%d elapsed=%.2fs requests=%d ok=%d expected_rejections=%d unexpected=%d rps=%.1f\n", s.c.Mode, r.RunID, s.c.Seed, r.ElapsedSeconds, r.Requests, r.Successful, r.ExpectedRejections, r.UnexpectedFailures, r.RequestsPerSecond)
	fmt.Printf("created=%d in_window=%d paid=%d accepted=%d assigned=%d delivered=%d (window=%d drain=%d) cancelled=%d outstanding=%d\n", r.Created, r.CreatedInWindow, r.Paid, r.Accepted, r.Assigned, r.Delivered, r.DeliveredInWindow, r.DeliveredDuringDrain, r.Cancelled, r.Outstanding)
	fmt.Printf("observed offers=%d expired=%d duplicate_assignments=%d capacity_violations=%d unpaid=%d internal counters=unobserved\npings=%d streams=%d events=%d disconnects=%d support=%d\n", r.ObservedOffers, r.ConfirmedExpiredOffers, r.DuplicateAssignments, r.ObservedCapacityViolations, r.ObservedUnpaidAssignments, r.Pings, r.SSEConnections, r.TrackingEvents, r.UnexpectedDisconnects, r.SupportChecks)
	show := func(label string, d distribution) {
		fmt.Printf("%s n=%d ms mean=%.2f p50=%.2f p95=%.2f p99=%.2f max=%.2f\n", label, d.Samples, d.MeanMS, d.P50MS, d.P95MS, d.P99MS, d.MaxMS)
	}
	show("HTTP", r.HTTP)
	show("READY request to offer observed", r.ReadyToObservedOffer)
	show("READY request to acceptance response", r.ReadyToAcceptResponse)
	show("ping to SSE", r.PingToSSE)
	for k, d := range r.ByEndpoint {
		show(k, d)
	}
	for k, n := range r.Errors {
		fmt.Println(k, n)
	}
	path := s.c.Report
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		fmt.Println("cannot create report directory")
		return false
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		fmt.Println("cannot create report, choose a new path")
		return false
	}
	enc := json.NewEncoder(file)
	enc.SetIndent("", "  ")
	err = enc.Encode(r)
	if closeErr := file.Close(); err != nil || closeErr != nil {
		fmt.Println("report write failed")
		return false
	}
	fmt.Println("Report", path)
	return r.UnexpectedFailures == 0
}
