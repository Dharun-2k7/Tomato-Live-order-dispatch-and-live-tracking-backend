package httpapi

import (
	"context"
	"strconv"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/dispatch"
	"github.com/gin-gonic/gin"
)

func surgeArea(measure func(context.Context, float64, float64) (dispatch.Pressure, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		lat, a := strconv.ParseFloat(c.DefaultQuery("lat", "12.9716"), 64)
		lng, b := strconv.ParseFloat(c.DefaultQuery("lng", "77.5946"), 64)
		params := c.Request.URL.Query()
		if a != nil || b != nil || !(lat >= -90 && lat <= 90 && lng >= -180 && lng <= 180) || (len(params) > 0 && (len(params) != 2 || len(params["lat"]) != 1 || len(params["lng"]) != 1)) {
			fail(c, 400, "INVALID_QUERY", "Supply a valid latitude and longitude together.")
			return
		}
		stats, err := measure(c.Request.Context(), lat, lng)
		if err != nil {
			internalError(c)
			return
		}
		c.JSON(200, stats)
	}
}
