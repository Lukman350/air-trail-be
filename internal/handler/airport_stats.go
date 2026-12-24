package handler

import (
	"air-trail-backend/internal/model"
	"air-trail-backend/internal/service"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type AirportStatsQueryParams struct {
	Icao string `form:"icao" binding:"required,len=4,alpha"`
	From int64  `form:"from"` // unix ms; the 24 hours from here instead of the last ones
}

func (h handlers) airportStats(ctx *gin.Context) {
	var params AirportStatsQueryParams
	if err := ctx.ShouldBind(&params); err != nil {
		message(ctx, http.StatusBadRequest, err.Error())
		return
	}

	var stats *service.AirportTraffic
	var err error
	if params.From != 0 {
		stats, err = h.AirportStats.Day(params.Icao, time.UnixMilli(params.From))
	} else {
		stats, err = h.AirportStats.Get(params.Icao)
	}

	var notFound *model.NotFoundError
	switch {
	case errors.As(err, &notFound):
		message(ctx, http.StatusNotFound, err.Error())
	case err != nil:
		log.Printf("Airport statistics %s: %v", params.Icao, err)
		message(ctx, http.StatusInternalServerError, "Statistics are not available right now")
	default:
		ctx.JSON(http.StatusOK, stats)
	}
}
