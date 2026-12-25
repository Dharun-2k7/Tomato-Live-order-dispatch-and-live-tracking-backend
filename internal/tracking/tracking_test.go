package tracking

import (
	"sync"
	"testing"
	"time"
)

func TestETA(t *testing.T) {
	e := ETA{20, 1.3, 120}
	for _, test := range []struct {
		status string
		metres float64
		want   int
	}{
		{"READY", 1000, 354}, {"PICKED_UP", 1000, 234}, {"READY", 0, 120}, {"PICKED_UP", 0, 0}, {"DELIVERED", 1000, 0},
	} {
		got := e.Seconds(test.status, &test.metres, false)
		if got == nil || *got != test.want {
			t.Errorf("%+v got %v", test, got)
		}
	}
	d := 50.0
	if e.Seconds("READY", nil, false) != nil || e.Seconds("PICKED_UP", &d, true) != nil || e.Seconds("CANCELLED", &d, false) != nil {
		t.Fatal("unexpected ETA")
	}
	if got := e.Seconds("DELIVERED", nil, true); got == nil || *got != 0 {
		t.Fatal("delivered ETA")
	}
}

func TestBoundedSubscriptions(t *testing.T) {
	m := NewManager()
	slow := m.Subscribe("order")
	fast := m.Subscribe("order")
	other := m.Subscribe("other")
	rider := "rider"
	for _, s := range []*Subscription{slow, fast} {
		s.Watch(Snapshot{RiderID: &rider})
		<-s.Wake()
	}
	for range 1000 {
		m.notify("rider:rider")
		select {
		case <-fast.Wake():
		default:
			t.Fatal("fast device blocked")
		}
	}
	if len(slow.wake) != 1 || len(other.wake) != 0 {
		t.Fatal("wrong recipients or queue depth")
	}
	m.refreshAll()
	if !slow.TakeRefresh() {
		t.Fatal("refresh lost behind pending wake")
	}
	slow.Close()
	fast.Close()
	other.Close()
	all := make([]*Subscription, maxStreams)
	for i := range all {
		all[i] = m.Subscribe("bounded")
	}
	if m.Subscribe("excess") != nil {
		t.Fatal("limit not enforced")
	}
	for _, s := range all {
		s.Close()
	}
	if m.Count() != 0 || len(m.topics) != 0 {
		t.Fatal("leaked recipients")
	}
}

func TestConcurrentSubscriptions(t *testing.T) {
	m := NewManager()
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			for range 50 {
				s := m.Subscribe("a")
				r := "r"
				s.Watch(Snapshot{RiderID: &r})
				m.notify("order:a")
				m.notify("rider:r")
				m.expire(time.Now())
				s.Close()
			}
		})
	}
	wg.Wait()
	if m.Count() != 0 || len(m.topics) != 0 {
		t.Fatal("leaked subscribers")
	}
}
