package orders

import "errors"

const (
	Placed    = "PLACED"
	Accepted  = "ACCEPTED"
	Ready     = "READY"
	PickedUp  = "PICKED_UP"
	Delivered = "DELIVERED"
	Cancelled = "CANCELLED"

	Pending        = "PENDING"
	Paid           = "PAID"
	RefundRequired = "REFUND_REQUIRED"
)

var (
	ErrNotFound    = errors.New("order not found")
	ErrRestaurant  = errors.New("restaurant not found")
	ErrForbidden   = errors.New("access denied")
	ErrTransition  = errors.New("illegal order transition")
	ErrUnpaid      = errors.New("payment required")
	ErrKeyConflict = errors.New("idempotency key reused with different input")
	ErrAmount      = errors.New("payment amount mismatch")
	ErrReplay      = errors.New("payment already processed")
	ErrCancelled   = errors.New("order cancelled")
)

type Actor struct {
	ID   string
	Role string
}

type Order struct {
	ID            string  `json:"id"`
	Status        string  `json:"status"`
	Total         int64   `json:"total"`
	PaymentStatus string  `json:"payment_status"`
	RiderID       *string `json:"rider_id"`
	ETASeconds    *int    `json:"eta_seconds"`

	CustomerID   string `json:"-"`
	RestaurantID string `json:"-"`
}

func (o Order) VisibleTo(a Actor) bool {
	switch a.Role {
	case "customer":
		return o.CustomerID == a.ID
	case "restaurant":
		return o.RestaurantID == a.ID
	case "rider":
		return o.RiderID != nil && *o.RiderID == a.ID
	case "admin":
		return true
	default:
		return false
	}
}

// CheckTransition has no database dependencies. The caller supplies the locked order.
func (o Order) CheckTransition(a Actor, next string) error {
	if !o.VisibleTo(a) {
		return ErrForbidden
	}
	if o.Status == Cancelled || o.Status == Delivered {
		return ErrTransition
	}

	if next == Cancelled {
		switch a.Role {
		case "customer":
			if o.Status == Placed || o.Status == Accepted {
				return nil
			}
		case "restaurant", "admin":
			if o.Status == Placed || o.Status == Accepted || o.Status == Ready {
				return nil
			}
		default:
			return ErrForbidden
		}
		return ErrTransition
	}

	var expected, role string
	switch o.Status {
	case Placed:
		expected, role = Accepted, "restaurant"
	case Accepted:
		expected, role = Ready, "restaurant"
	case Ready:
		expected, role = PickedUp, "rider"
	case PickedUp:
		expected, role = Delivered, "rider"
	default:
		return ErrTransition
	}
	if next != expected {
		return ErrTransition
	}
	if a.Role != role {
		return ErrForbidden
	}
	if next == Accepted && o.PaymentStatus != Paid {
		return ErrUnpaid
	}
	return nil
}
