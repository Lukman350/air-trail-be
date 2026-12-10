package handler

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

// About twice the live aircraft, so one request covers them all
const maxRouteCallsigns = 1000

type RoutesQueryParams struct {
	Callsigns string `form:"callsigns" binding:"required"` // comma separated
}

// usualRoutes returns the usual routes of many callsigns: {"GIA408": ["WIII", "WARR"]}. Unknown callsigns are left out.
func (h handlers) usualRoutes(ctx *gin.Context) {
	var params RoutesQueryParams

	if err := ctx.ShouldBindQuery(&params); err != nil {
		message(ctx, http.StatusBadRequest, err.Error())
		return
	}

	var callsigns []string
	for callsign := range strings.SplitSeq(params.Callsigns, ",") {
		if callsign = strings.TrimSpace(callsign); callsign != "" {
			callsigns = append(callsigns, callsign)
		}
	}

	if len(callsigns) > maxRouteCallsigns {
		message(ctx, http.StatusBadRequest, "At most 1000 callsigns")
		return
	}

	routes, err := h.Routes.UsualMany(callsigns)

	if err != nil {
		message(ctx, http.StatusInternalServerError, err.Error())
		return
	}

	ctx.JSON(http.StatusOK, routes)
}

// usualRoute returns the airports a callsign usually flies between: ["WIII", "WARR", "WAMM"]
func (h handlers) usualRoute(ctx *gin.Context) {
	var params CallsignBinding

	if err := ctx.ShouldBindUri(&params); err != nil {
		message(ctx, http.StatusBadRequest, err.Error())
		return
	}

	route, err := h.Routes.Usual(params.Callsign)

	if err != nil {
		message(ctx, http.StatusInternalServerError, err.Error())
		return
	}

	if route == nil {
		message(ctx, http.StatusNotFound, "No usual route found for "+params.Callsign)
		return
	}

	ctx.JSON(http.StatusOK, route)
}
