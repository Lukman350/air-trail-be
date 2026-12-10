package handler

import (
	"air-trail-backend/internal/model"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type MetarQueryParams struct {
	Icao string `form:"icao" binding:"required,len=4,alpha"`
}

func (h handlers) metar(ctx *gin.Context) {
	var params MetarQueryParams
	if err := ctx.ShouldBind(&params); err != nil {
		message(ctx, http.StatusBadRequest, err.Error())
		return
	}
	icao := strings.ToUpper(params.Icao)

	metar, err := h.Metar.Get(icao)
	var notFound *model.NotFoundError
	switch {
	case errors.As(err, &notFound):
		message(ctx, http.StatusNotFound, "No METAR for "+icao)
	case err != nil:
		log.Printf("METAR %s: %v", icao, err)
		message(ctx, http.StatusBadGateway, "Weather is not available right now")
	default:
		ctx.JSON(http.StatusOK, metar)
	}
}
