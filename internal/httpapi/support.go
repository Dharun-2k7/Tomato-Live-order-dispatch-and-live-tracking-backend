package httpapi

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Dharun-2k7/Tomato-Live-order-dispatch-and-live-tracking-backend/internal/support"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type question struct {
	OrderID  string `json:"order_id"`
	Question string `json:"question"`
}

func (q *question) valid() bool {
	return len(q.OrderID) == 36 && uuid.Validate(q.OrderID) == nil && strings.TrimSpace(q.Question) != "" && utf8.RuneCountInString(q.Question) <= 500
}

type supportAPI struct{ service *support.Service }

func (a supportAPI) ask(c *gin.Context, q question) {
	service := a.service
	if c.GetBool("tour") || c.GetHeader("X-Support-Mode") == "fallback" {
		service = service.LocalOnly()
	}
	out, err := service.Ask(c.Request.Context(), currentActor(c), q.OrderID, q.Question, c.Writer.Header().Get("X-Request-ID"))
	if err != nil {
		orderError(c, err)
		return
	}
	c.JSON(200, out)
}
func (a supportAPI) delays(c *gin.Context) {
	params := c.Request.URL.Query()
	for k, v := range params {
		if len(v) != 1 || (k != "limit" && k != "cursor" && k != "classification") {
			fail(c, 400, "INVALID_QUERY", "Use limit, cursor and classification once each.")
			return
		}
	}
	limit, err := strconv.Atoi(c.DefaultQuery("limit", "20"))
	cursor, filter := c.Query("cursor"), c.Query("classification")
	if err != nil || limit < 1 || limit > 100 || (cursor != "" && (len(cursor) != 36 || uuid.Validate(cursor) != nil)) || !support.ValidFilter(filter) {
		fail(c, 400, "INVALID_QUERY", "Check limit (1-100), cursor UUID and classification.")
		return
	}
	page, err := a.service.Delays(c.Request.Context(), currentActor(c), cursor, filter, limit)
	if err != nil {
		orderError(c, err)
		return
	}
	c.JSON(200, page)
}
