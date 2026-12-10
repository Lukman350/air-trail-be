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

var usualRoutesRouter = Router{
	Name:     "Usual Routes",
	Endpoint: "/routes",
	Method:   GET,
	Handler:  usualRoutesHandler,
}

// About twice the live aircraft, so one request covers them all
const maxRouteCallsigns = 1000

type RoutesQueryParams struct {
	Callsigns string `form:"callsigns" binding:"required"` // comma separated
}

func init() {
	ROUTERS = append(ROUTERS, usualRouteRouter, usualRoutesRouter)
}

// usualRoutesHandler returns the usual routes of many callsigns: {"GIA408": ["WIII", "WARR"]}. Unknown callsigns are left out.
func usualRoutesHandler(ctx *gin.Context) {
	var params RoutesQueryParams

	if err := ctx.ShouldBindQuery(&params); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	var callsigns []string
	for callsign := range strings.SplitSeq(params.Callsigns, ",") {
		if callsign = strings.TrimSpace(callsign); callsign != "" {
			callsigns = append(callsigns, callsign)
		}
	}

	if len(callsigns) > maxRouteCallsigns {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "At most 1000 callsigns"})
		return
	}

	found, err := models.Route_GetMany(callsigns)

	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}

	routes := make(map[string][]string, len(found))
	for callsign, airports := range found {
		routes[callsign] = strings.Split(airports, "-")
	}

	ctx.JSON(http.StatusOK, routes)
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
