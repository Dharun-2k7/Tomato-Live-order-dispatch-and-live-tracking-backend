package httpapi

import (
	"errors"
	"net/http"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/orders"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type orderAPI struct{ store orders.Store }

type statusInput struct {
	Status string `json:"status"`
}

func (in *statusInput) valid() bool {
	switch in.Status {
	case orders.Placed, orders.Accepted, orders.Ready, orders.PickedUp, orders.Delivered, orders.Cancelled:
		return true
	default:
		return false
	}
}

func currentActor(c *gin.Context) orders.Actor {
	return orders.Actor{ID: c.GetString("subject"), Role: c.GetString("role")}
}

func checkOrderID(c *gin.Context) {
	id := c.Param("id")
	if len(id) != 36 || uuid.Validate(id) != nil {
		fail(c, 400, "INVALID_ORDER_ID", "Expected a UUID order ID.")
		return
	}
	c.Next()
}

func validKey(key string) bool {
	if len(key) == 0 || len(key) > 128 {
		return false
	}
	for _, ch := range key {
		if ch < '!' || ch > '~' || ch == ',' {
			return false
		}
	}
	return true
}

func (api orderAPI) create(c *gin.Context, in orders.CreateInput) {
	keys := c.Request.Header.Values("Idempotency-Key")
	if len(keys) != 1 || !validKey(keys[0]) {
		fail(c, 400, "INVALID_IDEMPOTENCY_KEY", "Supply one key of 1-128 visible ASCII characters excluding commas.")
		return
	}
	body, err := api.store.Create(c.Request.Context(), c.GetString("subject"), keys[0], in)
	if err != nil {
		orderError(c, err)
		return
	}
	c.Data(http.StatusCreated, "application/json; charset=utf-8", body)
}

func (api orderAPI) get(c *gin.Context) {
	order, err := api.store.Get(c.Request.Context(), c.Param("id"), currentActor(c))
	if err != nil {
		orderError(c, err)
		return
	}
	c.JSON(http.StatusOK, order)
}

func (api orderAPI) transition(c *gin.Context, in statusInput) {
	order, err := api.store.Transition(c.Request.Context(), c.Param("id"), currentActor(c), in.Status)
	if err != nil {
		orderError(c, err)
		return
	}
	c.JSON(http.StatusOK, order)
}

func (api orderAPI) pay(c *gin.Context, p orders.Payment) {
	order, err := api.store.ApplyPayment(c.Request.Context(), p)
	if err != nil {
		orderError(c, err)
		return
	}
	c.JSON(http.StatusOK, order)
}

func orderError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, orders.ErrNotFound):
		fail(c, 404, "ORDER_NOT_FOUND", "Order not found.")
	case errors.Is(err, orders.ErrRestaurant):
		fail(c, 404, "RESTAURANT_NOT_FOUND", "Restaurant not found.")
	case errors.Is(err, orders.ErrMenu):
		fail(c, 409, "MENU_CHANGED", "Check the delivery address and refresh the menu. This order could not be priced.")
	case errors.Is(err, orders.ErrForbidden):
		fail(c, 403, "FORBIDDEN", "Access denied.")
	case errors.Is(err, orders.ErrTransition):
		fail(c, 409, "INVALID_TRANSITION", "Order cannot move to that status.")
	case errors.Is(err, orders.ErrUnpaid):
		fail(c, 409, "PAYMENT_REQUIRED", "Payment must succeed before acceptance.")
	case errors.Is(err, orders.ErrKeyConflict):
		fail(c, 409, "IDEMPOTENCY_CONFLICT", "This key already identifies a different order request.")
	case errors.Is(err, orders.ErrAmount):
		fail(c, 422, "AMOUNT_MISMATCH", "Payment amount must match the order total.")
	case errors.Is(err, orders.ErrReplay):
		fail(c, 409, "PAYMENT_REPLAY", "Event or order already paid.")
	case errors.Is(err, orders.ErrCancelled):
		fail(c, 409, "ORDER_CANCELLED", "Cancelled orders cannot receive payment.")
	default:
		internalError(c)
	}
}
