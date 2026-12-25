package main

import (
	"bufio"
	"context"
	"encoding/json"
	"strings"
	"time"
)

type snapshot struct {
	Order    string `json:"order_id"`
	Status   string
	Rider    string `json:"rider_id"`
	Location *point
	Stamp    *time.Time `json:"location_updated_at"`
	Stale    bool       `json:"location_stale"`
	ETA      *int       `json:"eta_seconds"`
}

func (s *simulation) subscribe(ctx context.Context, j *job) bool {
	// Read the snapshot before the order can progress. Recovery reconnects at the same state.
	attempts := 1
	if s.c.Mode == "recovery" && j.index == 0 {
		attempts = 2
	}
	for i := range attempts {
		stream, cancel := context.WithCancel(ctx)
		timer := time.AfterFunc(s.c.Timeout, cancel)
		start := time.Now()
		res, err := s.request(stream, "GET", j.path()+"/track", bearer(j.customer), nil)
		if err != nil {
			timer.Stop()
			cancel()
			s.m.record("GET stream", start, 0, false)
			return false
		}
		scan := bufio.NewScanner(res.Body)
		valid := res.StatusCode == 200 && strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream")
		if valid {
			kind, v := s.frame(scan, j, nil)
			valid = kind == "snapshot" && v.Status == "PLACED" && v.Rider == "" && v.ETA == nil
		}
		timer.Stop()
		s.m.record("GET stream", start, res.StatusCode, valid)
		if valid {
			s.m.Lock()
			s.m.SSEConnections++
			s.m.Unlock()
		}
		if !valid || i < attempts-1 {
			cancel()
			res.Body.Close()
			if !valid {
				return false
			}
			continue
		}
		s.streams.Go(func() {
			defer cancel()
			defer res.Body.Close()
			var baseline *time.Time
			for {
				kind, v := s.frame(scan, j, baseline)
				if kind == "rider_assigned" || kind == "snapshot" {
					baseline = v.Stamp
				}
				switch kind {
				case "":
					s.m.Lock()
					s.m.UnexpectedDisconnects++
					s.m.Unlock()
					s.m.fail("SSE ended before terminal event")
					return
				case "delivered":
					if v.Status != "DELIVERED" || v.ETA == nil || *v.ETA != 0 {
						s.m.fail("invalid delivered event")
					}
					return
				case "cancelled":
					if v.Status != "CANCELLED" || v.ETA != nil {
						s.m.fail("invalid cancelled event")
					}
					return
				}
			}
		})
	}
	return true
}
func (s *simulation) frame(scan *bufio.Scanner, j *job, baseline *time.Time) (string, snapshot) {
	var kind, data string
	for scan.Scan() {
		line := scan.Text()
		switch {
		case strings.HasPrefix(line, "event: "):
			kind = strings.TrimPrefix(line, "event: ")
		case strings.HasPrefix(line, "data: "):
			data = strings.TrimPrefix(line, "data: ")
		case line == "" && data != "":
			at := time.Now()
			var v snapshot
			if json.Unmarshal([]byte(data), &v) != nil || kind == "" || v.Status == "" {
				s.m.fail("invalid SSE data")
				return "", v
			}
			if v.Order != j.id {
				s.m.Lock()
				s.m.CrossOrderEvents++
				s.m.Unlock()
				return "", v
			}
			if kind == "rider_offline" && (!v.Stale || v.ETA != nil) {
				s.m.fail("invalid offline frame")
			}
			if kind == "rider_online" && (v.Stale || v.ETA == nil) {
				s.m.fail("invalid online frame")
			}
			if kind == "rider_assigned" && v.Rider == "" {
				s.m.fail("missing assigned rider")
			}
			if kind == "location_updated" && (v.Location == nil || v.Stamp == nil || v.Rider == "") {
				s.m.fail("missing location")
			}
			s.m.Lock()
			s.m.TrackingEvents++
			s.m.Events[kind]++
			// The first location on assignment can be several seconds old.
			// It was already stored before this order began tracking the rider.
			if kind == "location_updated" && v.Stamp != nil && (baseline == nil || v.Stamp.After(*baseline)) {
				key := pingKey{v.Rider, v.Stamp.UnixMicro()}
				s.m.received[key] = append(s.m.received[key], at)
			}
			s.m.Unlock()
			return kind, v
		}
	}
	return "", snapshot{}
}
