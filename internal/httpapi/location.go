package httpapi

import (
	"errors"
	"net/http"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/auth"
	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/locations"
	"github.com/gin-gonic/gin"
)

func updateLocation(store locations.Store) gin.HandlerFunc {
	return validate((*auth.Point).Valid, func(c *gin.Context, point auth.Point) {
		update, err := store.Save(c.Request.Context(), c.GetString("subject"), *point.Lat, *point.Lng)
		if errors.Is(err, locations.ErrNoRider) {
			fail(c, http.StatusNotFound, "RIDER_NOT_FOUND", "Rider profile not found.")
			return
		}
		if err != nil {
			internalError(c)
			return
		}
		c.JSON(http.StatusOK, update)
	})
}
