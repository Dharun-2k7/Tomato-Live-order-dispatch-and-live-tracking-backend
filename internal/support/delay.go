package support

import (
	"time"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/config"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
)

const (
	paymentPending   = "PAYMENT_PENDING"
	restaurantDelay  = "RESTAURANT_DELAY"
	riderUnavailable = "RIDER_UNAVAILABLE"
	offerTimeout     = "OFFER_TIMEOUT"
	riderOffline     = "RIDER_OFFLINE"
	pickupDelay      = "PICKUP_DELAY"
	deliveryDelay    = "DELIVERY_DELAY"
	onTime           = "ON_TIME"
	unknown          = "UNKNOWN"
)

func ValidFilter(code string) bool {
	switch code {
	case "", paymentPending, restaurantDelay, riderUnavailable, offerTimeout, riderOffline, pickupDelay, deliveryDelay, onTime, unknown, orders.Cancelled, orders.Delivered:
		return true
	}
	return false
}

type Delay struct {
	Classification string `json:"classification"`
	Evidence       string `json:"evidence"`
	Explanation    string `json:"explanation"`
	// Time beyond the review threshold is not a predicted delivery delay.
	OverSeconds *int64 `json:"over_threshold_seconds,omitempty"`
}

func reason(code, evidence, answer string) Delay {
	return Delay{Classification: code, Evidence: evidence, Explanation: answer}
}

func classify(f facts, t config.Thresholds) Delay {
	normal := reason(onTime, "No applicable review threshold exceeded.", "There is no recorded delay signal right now.")
	missing := reason(unknown, "Insufficient current evidence.", "There is not enough information to determine a delay.")
	elapsed := func(since *time.Time, limit time.Duration, d Delay) Delay {
		if since == nil || since.After(f.ServerTime) {
			return missing
		}
		over := f.ServerTime.Sub(*since) - limit
		if over < 0 {
			return normal
		}
		seconds := int64(over / time.Second)
		d.OverSeconds = &seconds
		return d
	}
	switch f.Status {
	case orders.Delivered:
		return reason(orders.Delivered, "Delivery recorded.", "Delivery is complete.")
	case orders.Cancelled:
		return reason(orders.Cancelled, "Cancellation recorded without a cause.", "No cancellation reason was recorded.")
	case orders.Placed:
		if f.Payment == orders.Pending {
			return reason(paymentPending, "Payment is pending.", "Payment has not been confirmed yet.")
		}
		if f.Payment != orders.Paid {
			return missing
		}
		return elapsed(f.PaidAt, t.Restaurant, reason(restaurantDelay, "Paid order still awaiting acceptance.", "Restaurant acceptance is taking longer than the review window."))
	case orders.Accepted:
		return elapsed(f.StatusAt, t.Restaurant, reason(restaurantDelay, "Order still accepted beyond preparation threshold.", "The restaurant has not marked the food ready within the usual preparation window."))
	case orders.Ready:
		if f.RiderID == nil {
			if f.ExpiredAt != nil {
				return reason(offerTimeout, "An offer deadline passed without acceptance.", "A rider offer timed out. No rider is assigned yet.")
			}
			if f.Retrying {
				return elapsed(f.StatusAt, t.RiderSearch, reason(riderUnavailable, "Dispatch scheduled a retry without securing a rider.", "Dispatch has scheduled another search for a rider."))
			}
			if f.StatusAt == nil || f.ServerTime.Sub(*f.StatusAt) >= t.RiderSearch {
				return missing
			}
			return normal
		}
	case orders.PickedUp:
	default:
		return missing
	}
	if f.RiderID == nil || f.AssignedAt == nil || f.UpdatedAt == nil {
		return missing
	}
	if f.Stale {
		return reason(riderOffline, "Assigned rider heartbeat is at least 60 seconds old.", "The rider's location has stopped updating. A reliable ETA is unavailable.")
	}
	if f.ETASeconds == nil {
		return missing
	}
	if f.Status == orders.Ready {
		return elapsed(f.AssignedAt, t.Pickup, reason(pickupDelay, "No pickup within assignment window.", "Pickup is taking longer than the review window."))
	}
	return elapsed(f.StatusAt, t.Delivery, reason(deliveryDelay, "Still in transit beyond the delivery review window.", "Delivery is taking longer than the review window."))
}
