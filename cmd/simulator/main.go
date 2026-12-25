// Command simulator exercises a running Tomato Live API using HTTP only.
package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"time"
)

type config struct {
	Incompatible                                                       bool
	Mode, BaseURL, Report                                              string
	Riders, Customers, Restaurants, Orders, Capacity, Concurrency, SSE int
	Duration, Ping, Poll, Timeout, Drain                               time.Duration
	Lat, Lng, Speed                                                    float64
	Seed                                                               int64
	AllowRemote                                                        bool
}

func options(args []string) (config, error) {
	var c config
	f := flag.NewFlagSet("simulator", flag.ContinueOnError)
	f.BoolVar(&c.Incompatible, "incompatible", false, "place second batching destination far away")
	f.StringVar(&c.Mode, "mode", "smoke", "smoke, standard, evaluation, race, recovery, rate-limit, surge or batching")
	f.StringVar(&c.BaseURL, "base-url", "http://localhost:8080", "Tomato Live origin")
	f.BoolVar(&c.AllowRemote, "allow-remote", false, "allow an explicitly authorized remote HTTPS origin")
	f.StringVar(&c.Report, "report", "", "new JSON report file (default reports/<mode>-<run ID>.json)")
	f.IntVar(&c.Riders, "riders", 5, "rider count")
	f.IntVar(&c.Restaurants, "restaurants", 2, "restaurant count")
	f.IntVar(&c.Customers, "customers", 10, "customer count")
	f.IntVar(&c.Orders, "orders", 10, "orders to schedule")
	f.IntVar(&c.Capacity, "capacity", 2, "slots per rider")
	f.IntVar(&c.Concurrency, "concurrency", 32, "maximum concurrent short HTTP requests")
	f.IntVar(&c.SSE, "sse", 5, "subscribe to the first N orders")
	f.DurationVar(&c.Duration, "duration", 30*time.Second, "fixed order generation window")
	f.DurationVar(&c.Ping, "ping", 5*time.Second, "location interval")
	f.DurationVar(&c.Poll, "poll", time.Second, "offer polling interval")
	f.DurationVar(&c.Timeout, "timeout", 8*time.Second, "request or stream connection timeout")
	f.DurationVar(&c.Drain, "drain", 90*time.Second, "maximum additional completion time")
	f.Float64Var(&c.Lat, "lat", 12.9716, "centre latitude")
	f.Float64Var(&c.Lng, "lng", 77.5946, "centre longitude")
	f.Float64Var(&c.Speed, "speed", 54, "simulated km/h")
	f.Int64Var(&c.Seed, "seed", 42, "repeatable client workload seed")
	if err := f.Parse(args); err != nil {
		return c, err
	}
	set := map[string]bool{}
	f.Visit(func(v *flag.Flag) { set[v.Name] = true })
	defaults := func(riders, restaurants, customers, orders, streams, seconds int) {
		if !set["riders"] {
			c.Riders = riders
		}
		if !set["restaurants"] {
			c.Restaurants = restaurants
		}
		if !set["customers"] {
			c.Customers = customers
		}
		if !set["orders"] {
			c.Orders = orders
		}
		if !set["sse"] {
			c.SSE = min(streams, c.Orders)
		}
		if !set["duration"] {
			c.Duration = time.Duration(seconds) * time.Second
		}
	}
	switch c.Mode {
	case "batching":
		defaults(1, 1, 2, 2, 2, 2)
		if c.Riders != 1 || c.Orders != 2 || c.Capacity != 2 || c.Restaurants != 1 {
			return c, fmt.Errorf("batching requires one rider with capacity two, one restaurant and two orders")
		}
	case "surge":
		defaults(8, 1, 16, 16, 4, 2)
	case "rate-limit":
		defaults(2, 1, 1, 1, 0, 1)
		if c.Riders < 2 {
			return c, fmt.Errorf("rate-limit requires two riders")
		}
	case "smoke":
		defaults(5, 2, 10, 10, 5, 30)
	case "standard":
		defaults(100, 10, 200, 200, 30, 60)
	case "evaluation":
		defaults(100, 10, 300, 300, 50, 120)
	case "race":
		defaults(2, 1, 6, 6, 6, 2)
	case "recovery":
		defaults(3, 1, 2, 2, 2, 4)
		if !set["drain"] {
			c.Drain = 150 * time.Second
		}
	default:
		return c, fmt.Errorf("unknown mode")
	}
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Scheme != "http" && u.Scheme != "https") {
		return c, fmt.Errorf("provide a bare HTTP(S) origin")
	}
	local := u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback()
	if !local && (!c.AllowRemote || u.Scheme != "https") {
		return c, fmt.Errorf("remote hosts require HTTPS and --allow-remote with authorization")
	}
	if f.NArg() != 0 || c.Orders < 1 || c.Orders > 10000 || c.Concurrency < 1 || c.Concurrency > 256 || c.SSE < 0 || c.SSE > min(c.Orders, 500) || c.Capacity < 1 || c.Capacity > 1000 ||
		min(c.Restaurants, c.Riders, c.Customers) < 1 || max(c.Restaurants, c.Riders, c.Customers) > 1000 ||
		c.Duration <= 0 || c.Drain < 0 || c.Duration > 45*time.Minute || c.Drain > 10*time.Minute ||
		c.Poll < 100*time.Millisecond || c.Ping < 100*time.Millisecond || c.Timeout <= 0 ||
		!(math.Abs(c.Lat) <= 85 && math.Abs(c.Lng) <= 179 && c.Speed > 0 && c.Speed <= 300) {
		return c, fmt.Errorf("invalid workload, timing or geography (see --help and docs/phase-08.md)")
	}
	if (c.Mode == "race" || c.Mode == "recovery") && (c.Riders < 2 || c.Orders < 2 || c.Concurrency < 2 || c.SSE < 2) {
		return c, fmt.Errorf("scenario requires at least two riders, orders, concurrent requests and streams")
	}
	if c.Mode == "rate-limit" {
		c.Orders = 0
		c.SSE = 0
	}
	return c, nil
}

func main() {
	c, err := options(os.Args[1:])
	if err != nil {
		if err == flag.ErrHelp {
			return
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	secret := os.Getenv("PAYMENT_WEBHOOK_SECRET")
	if secret == "" {
		fmt.Fprintln(os.Stderr, "PAYMENT_WEBHOOK_SECRET is required")
		os.Exit(2)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	s := newSimulation(c, secret)
	s.run(ctx)
	stop()
	if !s.finish() {
		os.Exit(1)
	}
}
