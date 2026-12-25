package tracking

import (
	"sync"
	"time"
)

// At most one unread signal per device. Signals contain no location or order data.
const maxStreams = 512

type Subscription struct {
	manager      *Manager
	order, rider string
	wake         chan struct{}
	refresh      bool
	staleAt      time.Time
}

type Manager struct {
	mu     sync.Mutex
	active map[*Subscription]bool
	topics map[string]map[*Subscription]bool
}

func NewManager() *Manager {
	return &Manager{active: make(map[*Subscription]bool), topics: make(map[string]map[*Subscription]bool)}
}

func (m *Manager) Count() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.active)
}

func (m *Manager) add(key string, s *Subscription) {
	if m.topics[key] == nil {
		m.topics[key] = make(map[*Subscription]bool)
	}
	m.topics[key][s] = true
}

func (m *Manager) remove(key string, s *Subscription) {
	delete(m.topics[key], s)
	if len(m.topics[key]) == 0 {
		delete(m.topics, key)
	}
}

func (m *Manager) Subscribe(id string) *Subscription {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.active) >= maxStreams {
		return nil
	}
	s := &Subscription{manager: m, order: "order:" + id, wake: make(chan struct{}, 1)}
	m.active[s] = true
	m.add(s.order, s)
	return s
}

func (s *Subscription) Close() {
	m := s.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.active, s)
	m.remove(s.order, s)
	m.remove(s.rider, s)
	// No sender can find this subscription again. Its channel can be garbage collected.
}

func (s *Subscription) Wake() <-chan struct{} { return s.wake }

func (s *Subscription) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

func (m *Manager) notify(topic string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for s := range m.topics[topic] {
		s.signal()
	}
}

// Watch registers the rider before a second read, closing the assignment-to-ping gap.
func (s *Subscription) Watch(state Snapshot) {
	m := s.manager
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.active[s] {
		return
	}
	if state.RiderID != nil && state.Terminal() == "" {
		topic := "rider:" + *state.RiderID
		if s.rider != topic {
			m.remove(s.rider, s)
			s.rider = topic
			m.add(topic, s)
			s.signal()
		}
	}
	s.staleAt = time.Time{}
	if state.UpdatedAt != nil && !state.Stale {
		// Convert the remaining lifetime on the DB clock to a local monotonic deadline.
		s.staleAt = time.Now().Add(time.Minute - state.ServerTime.Sub(*state.UpdatedAt))
	}
}

// A single shared tick wakes only subscribers whose last known point is due to go stale.
func (m *Manager) expire(now time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for s := range m.active {
		if !s.staleAt.IsZero() && !s.staleAt.After(now) {
			s.staleAt = time.Time{}
			s.signal()
		}
	}
}

func (m *Manager) refreshAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for s := range m.active {
		s.refresh = true
		s.signal()
	}
}

// Keep the reconnect flag even if a location signal already occupied the buffer.
func (s *Subscription) TakeRefresh() bool {
	s.manager.mu.Lock()
	defer s.manager.mu.Unlock()
	force := s.refresh
	s.refresh = false
	return force
}
