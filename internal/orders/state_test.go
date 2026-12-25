package orders

import "testing"

// Exhaust every pair of states for each participant, including same-state retries.
func TestTransitionMatrix(t *testing.T) {
	statuses := []string{Placed, Accepted, Ready, PickedUp, Delivered, Cancelled}
	type edge struct{ from, to string }
	for _, test := range []struct {
		actor   Actor
		allowed []edge
	}{
		{Actor{"c", "customer"}, []edge{{Placed, Cancelled}, {Accepted, Cancelled}}},
		{Actor{"s", "restaurant"}, []edge{{Placed, Accepted}, {Accepted, Ready}, {Placed, Cancelled}, {Accepted, Cancelled}, {Ready, Cancelled}}},
		{Actor{"r", "rider"}, []edge{{Ready, PickedUp}, {PickedUp, Delivered}}},
		{Actor{"a", "admin"}, []edge{{Placed, Cancelled}, {Accepted, Cancelled}, {Ready, Cancelled}}},
	} {
		t.Run(test.actor.Role, func(t *testing.T) {
			rider := "r"
			o := Order{CustomerID: "c", RestaurantID: "s", RiderID: &rider, PaymentStatus: Paid}
			for _, from := range statuses {
				o.Status = from
				for _, to := range statuses {
					allowed := false
					for _, e := range test.allowed {
						if e.from == from && e.to == to {
							allowed = true
						}
					}
					err := o.CheckTransition(test.actor, to)
					if (err == nil) != allowed {
						t.Errorf("%s -> %s: want allowed=%v, got %v", from, to, allowed, err)
					}
				}
			}
		})
	}
}

func TestUnpaidAndUnassigned(t *testing.T) {
	o := Order{Status: Placed, RestaurantID: "s", PaymentStatus: Pending}
	if o.CheckTransition(Actor{"s", "restaurant"}, Accepted) != ErrUnpaid {
		t.Fatal("unpaid acceptance")
	}
	o.Status = Ready
	if o.CheckTransition(Actor{"r", "rider"}, PickedUp) != ErrForbidden {
		t.Fatal("unassigned pickup")
	}
	for _, role := range []string{"customer", "restaurant", "rider", "other"} {
		if o.VisibleTo(Actor{"unrelated", role}) {
			t.Error(role)
		}
	}
}
