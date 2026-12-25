package httpapi

import (
	"container/list"
	"math"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"
)

type limiterEntry struct {
	key    string
	last   time.Time
	bucket *rate.Limiter
}

// One registry per API process. The list is ordered oldest first. Requests
// reclaim idle entries without a background goroutine or a scan of all users.
type registry struct {
	mu       sync.Mutex
	cfg      config.Limits
	capacity int
	entries  map[string]*list.Element
	recent   list.List
	now      func() time.Time
}

func newRegistry(cfg config.Limits) *registry {
	return &registry{cfg: cfg, capacity: 20000, entries: make(map[string]*list.Element), now: time.Now}
}

// Return a whole number of seconds for Retry-After, or zero on admission.
func (r *registry) wait(category, id string) int {
	if !r.cfg.Enabled {
		return 0
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	for oldest := r.recent.Front(); oldest != nil; oldest = r.recent.Front() {
		e := oldest.Value.(*limiterEntry)
		if now.Sub(e.last) < 5*time.Minute {
			break
		}
		delete(r.entries, e.key)
		r.recent.Remove(oldest)
	}
	key := category + ":" + id
	el := r.entries[key]
	if el == nil {
		if len(r.entries) >= r.capacity {
			return 1
		}
		rule := r.cfg.Buckets[category]
		el = r.recent.PushBack(&limiterEntry{key: key, bucket: rate.NewLimiter(rate.Limit(float64(rule.RPM)/60), rule.Burst)})
		r.entries[key] = el
	}
	e := el.Value.(*limiterEntry)
	r.recent.MoveToBack(el)
	e.last = now
	if e.bucket.AllowN(now, 1) {
		return 0
	}
	return max(1, int(math.Ceil((1-e.bucket.TokensAt(now))/float64(e.bucket.Limit()))))
}
func (r *registry) limit(category string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !r.cfg.Enabled {
			return
		}
		id := c.GetString("subject")
		if id == "" {
			ip, err := netip.ParseAddr(c.ClientIP())
			if err != nil {
				fail(c, 400, "INVALID_CLIENT_IP", "Invalid client address.")
				return
			}
			id = ip.Unmap().String()
		}
		if seconds := r.wait(category, id); seconds > 0 {
			c.Header("Retry-After", strconv.Itoa(seconds))
			fail(c, 429, "RATE_LIMIT_EXCEEDED", "Too many requests. Please try again later.")
		}
	}
}
