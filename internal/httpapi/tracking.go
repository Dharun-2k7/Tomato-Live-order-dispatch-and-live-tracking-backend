package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/tracking"
	"github.com/gin-gonic/gin"
)

func track(g *tracking.Gateway) gin.HandlerFunc {
	return func(c *gin.Context) {
		id := strings.ToLower(c.Param("id"))
		actor := currentActor(c)
		ctx, cancel := context.WithDeadline(c.Request.Context(), c.GetTime("expires"))
		defer cancel()

		// Install the subscription before SELECT. No data leaves until Read checks ownership.
		sub := g.Subscribe(id)
		if sub == nil {
			fail(c, 503, "TRACKING_BUSY", "Too many tracking streams. Retry later.")
			return
		}
		defer sub.Close()
		state, err := g.Read(ctx, id, actor)
		if err != nil {
			orderError(c, err)
			return
		}
		sub.Watch(state)
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("X-Accel-Buffering", "no")
		stream := eventStream{ctx: ctx, writer: c.Writer, control: http.NewResponseController(c.Writer)}
		defer stream.control.SetWriteDeadline(time.Time{})
		if !stream.send("snapshot", state) {
			return
		}
		if final := state.Terminal(); final != "" {
			stream.send(final, state)
			return
		}

		heartbeat := time.NewTicker(15 * time.Second)
		defer heartbeat.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-g.Done():
				return
			case <-heartbeat.C:
				if !stream.write(": heartbeat\n\n") {
					return
				}
			case <-sub.Wake():
				refresh := sub.TakeRefresh()
				next, err := g.Read(ctx, id, actor)
				if err != nil {
					return
				} // Headers are committed. Reconnect for a fresh snapshot.
				sub.Watch(next)
				if refresh && !stream.send("snapshot", next) {
					return
				}
				for _, kind := range next.Changes(state) {
					if !stream.send(kind, next) {
						return
					}
				}
				state = next
				if state.Terminal() != "" {
					return
				}
			}
		}
	}
}

type eventStream struct {
	ctx      context.Context
	writer   http.ResponseWriter
	control  *http.ResponseController
	sequence int
}

func (s *eventStream) send(kind string, state tracking.Snapshot) bool {
	data, err := json.Marshal(state)
	if err != nil {
		return false
	}
	s.sequence++
	return s.write(fmt.Sprintf("id: %d\nevent: %s\ndata: %s\n\n", s.sequence, kind, data))
}

func (s *eventStream) write(frame string) bool {
	if s.ctx.Err() != nil {
		return false
	}
	deadline := time.Now().Add(5 * time.Second)
	if expiry, ok := s.ctx.Deadline(); ok && expiry.Before(deadline) {
		deadline = expiry
	}
	if s.control.SetWriteDeadline(deadline) != nil {
		return false
	}
	if _, err := s.writer.Write([]byte(frame)); err != nil {
		return false
	}
	if err := s.control.Flush(); err != nil {
		return false
	}
	return s.control.SetWriteDeadline(time.Time{}) == nil
}
