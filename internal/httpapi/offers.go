package httpapi

import (
	"errors"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/dispatch"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type offerAPI struct{ service *dispatch.Service }

func (a offerAPI) list(c *gin.Context) {
	offers, err := a.service.Offers(c.Request.Context(), c.Param("id"))
	if err != nil {
		internalError(c)
		return
	}
	if offers == nil {
		offers = []dispatch.Offer{}
	}
	c.JSON(200, gin.H{"offers": offers})
}

func (a offerAPI) accept(c *gin.Context) {
	id := c.Param("offerId")
	if len(id) != 36 || uuid.Validate(id) != nil {
		fail(c, 400, "INVALID_OFFER_ID", "Expected a UUID offer ID.")
		return
	}
	offer, err := a.service.Accept(c.Request.Context(), c.Param("id"), id)
	switch {
	case err == nil:
		c.JSON(200, offer)
	case errors.Is(err, dispatch.ErrMissing):
		fail(c, 404, "OFFER_NOT_FOUND", "Offer not found.")
	case errors.Is(err, dispatch.ErrOwner):
		fail(c, 403, "FORBIDDEN", "Offer belongs to another rider.")
	case errors.Is(err, dispatch.ErrExpired):
		fail(c, 409, "OFFER_EXPIRED", "The offer deadline has passed.")
	case errors.Is(err, dispatch.ErrUnavailable):
		fail(c, 409, "OFFER_UNAVAILABLE", "Offer is no longer pending.")
	case errors.Is(err, dispatch.ErrIneligible):
		fail(c, 409, "RIDER_INELIGIBLE", "Check rider location and reserved capacity.")
	default:
		internalError(c)
	}
}
