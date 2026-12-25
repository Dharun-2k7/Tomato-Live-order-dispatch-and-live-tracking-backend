package support

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
)

const (
	statusTool   = "get_order_status"
	timelineTool = "get_order_timeline"
	locationTool = "get_rider_location_and_eta"
	delayTool    = "classify_delay"
)

// The same list drives both Gemini declarations and server-side validation.
// No schema accepts an order ID, caller identity, SQL, coordinates or an action.
type definition struct {
	name, description string
	topics            []string
}

var tools = []definition{
	{statusTool, "Current order status, payment success or rider assignment.", []string{"status", "payment", "assignment"}},
	{timelineTool, "Recorded milestones, cancellation and history.", []string{"history", "accepted", "ready", "pickup", "delivered", "cancellation"}},
	{locationTool, "Order progress, rider position, freshness and time remaining.", []string{"where", "rider", "offline", "eta"}},
	{delayTool, "Evidence-based explanation for a late order.", []string{"delay"}},
}

// Call is untrusted until validateCall converts it to a typed selection.
type Call struct {
	Name string
	Args map[string]any
}
type selection struct{ Tool, Topic string }

func validateCall(c Call) (selection, bool) {
	topic, ok := c.Args["topic"].(string)
	if !ok || len(c.Args) != 1 {
		return selection{}, false
	}
	for _, tool := range tools {
		if tool.name == c.Name && slices.Contains(tool.topics, topic) {
			return selection{c.Name, topic}, true
		}
	}
	return selection{}, false
}

type Status struct {
	OrderID, Status, Payment string
	Assigned                 bool
	CreatedAt                time.Time
	StatusAt                 *time.Time
}
type Event struct {
	Name string    `json:"event"`
	At   time.Time `json:"at"`
}
type Rider struct {
	Assigned, Stale bool
	Online          *bool
	LastSeen        *time.Time
	RemainingMeters *float64
	ETASeconds      *int
}

// The receiver is one already-authorized order. Tools have no DB handle or external side effects.
func (f facts) getOrderStatus() Status {
	return Status{f.OrderID, f.Status, f.Payment, f.AssignedAt != nil && f.RiderID != nil, f.Created, f.StatusAt}
}
func (f facts) getOrderTimeline() []Event { return f.Events }
func (f facts) getRiderLocationAndETA() Rider {
	r := Rider{Assigned: f.AssignedAt != nil && f.RiderID != nil, Stale: f.Stale, LastSeen: f.UpdatedAt, RemainingMeters: f.RemainingMeters, ETASeconds: f.ETASeconds}
	if r.Assigned && r.LastSeen != nil {
		online := !r.Stale
		r.Online = &online
	}
	return r
}

type Response struct {
	OrderID     string `json:"order_id"`
	Answer      string `json:"answer"`
	Status      string `json:"status"`
	ETASeconds  *int   `json:"eta_seconds"`
	DelayReason string `json:"delay_reason"`
	Source      string `json:"source"`
}

func statusText(s Status) string {
	switch s.Status {
	case orders.Placed:
		if s.Payment == orders.Pending {
			return "Your order was placed. Payment confirmation is pending."
		}
		return "Your order was placed and is awaiting restaurant acceptance."
	case orders.Accepted:
		return "The restaurant accepted your order. It has not been marked ready yet."
	case orders.Ready:
		if s.Assigned {
			return "Your food is ready and a rider is assigned. Pickup is pending."
		}
		return "Your food is ready. No rider is assigned yet."
	case orders.PickedUp:
		return "Your order has been picked up and is on the way."
	case orders.Delivered:
		return "Your order was delivered."
	case orders.Cancelled:
		return "Your order was cancelled."
	}
	return "Order status is unavailable."
}

func timelineText(events []Event, topic string) string {
	if topic == "history" {
		var parts []string
		for _, e := range events {
			parts = append(parts, strings.ToLower(strings.ReplaceAll(e.Name, "_", " "))+" at "+e.At.UTC().Format(time.RFC3339))
		}
		if len(parts) == 0 {
			return "No milestones are available."
		}
		return "Recorded milestones include " + strings.Join(parts, ", ") + "."
	}
	if topic == "cancellation" {
		for _, e := range events {
			if e.Name == orders.Cancelled {
				return "No cancellation reason was recorded."
			}
		}
		return "There is no recorded cancellation."
	}
	milestone := map[string]string{"accepted": orders.Accepted, "ready": orders.Ready, "pickup": orders.PickedUp, "delivered": orders.Delivered}[topic]
	label := map[string]string{"accepted": "Restaurant acceptance", "ready": "Food readiness", "pickup": "Pickup", "delivered": "Delivery"}[topic]
	for _, e := range events {
		if e.Name == milestone {
			return label + " was recorded at " + e.At.UTC().Format(time.RFC3339) + "."
		}
	}
	return label + " has not been recorded."
}

func riderText(r Rider) string {
	if !r.Assigned {
		return "A rider location and delivery estimate are unavailable."
	}
	if r.Online == nil {
		return "No rider location has been recorded. An ETA is unavailable."
	}
	if !*r.Online {
		return "The last location is stale. The rider is offline for tracking and a current ETA is unavailable."
	}
	if r.ETASeconds == nil || r.RemainingMeters == nil {
		return "The rider is online. An ETA is unavailable."
	}
	// Report approximate remaining straight-line distance, never a precise position.
	return fmt.Sprintf("The rider is online. About %.1f km remain by straight-line distance across the remaining stops. Estimated delivery in about %d minutes.", *r.RemainingMeters/1000, (*r.ETASeconds+59)/60)
}

// The model has no text field in this rendering path. All facts come from local tools.
func render(f facts, choice selection, d Delay, source string) Response {
	s := f.getOrderStatus()
	out := Response{OrderID: s.OrderID, Status: s.Status, ETASeconds: f.ETASeconds, DelayReason: d.Classification, Source: source}
	answer := statusText(s)
	switch choice.Tool {
	case statusTool:
		if choice.Topic == "payment" {
			switch s.Payment {
			case orders.Paid:
				answer = "Payment succeeded. " + answer
			case orders.RefundRequired:
				answer = "Payment succeeded. A refund is required, but this system cannot confirm a refund was issued. " + answer
			case orders.Pending:
				answer = "Payment has not been confirmed. Your order status is " + s.Status + "."
			}
		} else if choice.Topic == "assignment" && s.Status != orders.Ready {
			if s.Assigned {
				answer += " A rider is assigned."
			} else {
				answer += " There is no active rider assignment."
			}
		}
	case timelineTool:
		answer += " " + timelineText(f.getOrderTimeline(), choice.Topic)
	case locationTool:
		if f.Terminal() == "" {
			answer += " " + riderText(f.getRiderLocationAndETA())
		}
	case delayTool:
		if f.Terminal() == "" && d.Classification != paymentPending {
			answer += " " + d.Explanation
		}
	default:
		answer = "I can help with order status, payment, rider assignment, delivery estimates, delays and cancellation history."
	}
	out.Answer = answer
	return out
}
