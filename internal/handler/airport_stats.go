package handler

import (
	"air-trail-backend/internal/model"
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

type AirportStatsQueryParams struct {
	Icao string `form:"icao" binding:"required,len=4,alpha"`
}

func (h handlers) airportStats(ctx *gin.Context) {
	var params AirportStatsQueryParams
	if err := ctx.ShouldBind(&params); err != nil {
		message(ctx, http.StatusBadRequest, err.Error())
		return
	}

	stats, err := h.AirportStats.Get(params.Icao)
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
