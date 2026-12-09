package routers

import (
	"air-trail-backend/internal/database/models"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

var usualRouteRouter = Router{
	Name:     "Usual Route",
	Endpoint: "/:callsign/route",
	Method:   GET,
	Handler:  usualRouteHandler,
}

func init() {
	ROUTERS = append(ROUTERS, usualRouteRouter)
}

// usualRouteHandler returns the airports a callsign usually flies between: ["WIII", "WARR", "WAMM"]
func usualRouteHandler(ctx *gin.Context) {
	var params CallsignBinding

	if err := ctx.ShouldBindUri(&params); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	route, err := models.Route_Get(strings.TrimSpace(params.Callsign))

	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}

	if route == nil {
		ctx.JSON(http.StatusNotFound, gin.H{"message": "No usual route found for " + params.Callsign})
		return
	}

	ctx.JSON(http.StatusOK, strings.Split(route.Airports, "-"))
}
