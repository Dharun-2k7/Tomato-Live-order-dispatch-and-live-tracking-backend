package httpapi

import (
	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Read one consistent plan, including the empty case after the last stop.
func riderRoute(pool *pgxpool.Pool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var data []byte
		err := pool.QueryRow(c.Request.Context(), `SELECT json_build_object(
 'stops',coalesce(json_agg(json_build_object('order_id',s.order_id,'kind',s.kind)
    ORDER BY s.seq),'[]'::json),
 'version',coalesce(max(r.version),0),
 'detour_seconds',coalesce(max(r.detour_seconds),0))
 FROM delivery_routes r JOIN delivery_route_stops s ON s.route_id=r.id
 WHERE r.rider_id=$1 AND r.closed_at IS NULL AND s.completed_at IS NULL AND s.cancelled_at IS NULL`, c.Param("id")).Scan(&data)
		if err != nil {
			internalError(c)
			return
		}
		c.Data(200, "application/json", data)
	}
}
