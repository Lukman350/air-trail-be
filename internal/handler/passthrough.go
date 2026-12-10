package handler

import (
	"air-trail-backend/internal/model"
	"errors"
	"log"
	"net/http"

	"github.com/gin-gonic/gin"
)

func (h handlers) airports(ctx *gin.Context) {
	result, err := h.Airports.All()

	if err != nil {
		message(ctx, http.StatusInternalServerError, err.Error())
		return
	}

	ctx.JSON(http.StatusOK, result)
}

func (h handlers) waypoints(ctx *gin.Context) {
	waypoints, err := h.Upstream.Waypoints()

	if err != nil {
		message(ctx, http.StatusInternalServerError, err.Error())
		return
	}

	ctx.JSON(http.StatusOK, waypoints)
}

func (h handlers) aftn(ctx *gin.Context) {
	var params CallsignBinding

	if err := ctx.ShouldBindUri(&params); err != nil {
		message(ctx, http.StatusBadRequest, err.Error())
		return
	}

	result, err := h.Upstream.Aftn(params.Callsign)
	var notFound *model.NotFoundError

	switch {
	case errors.As(err, &notFound):
		message(ctx, http.StatusNotFound, err.Error())
	case err != nil:
		message(ctx, http.StatusInternalServerError, err.Error())
	default:
		ctx.JSON(http.StatusOK, result)
	}
}

type JetPhotosQueryParams struct {
	Registration string `form:"reg" json:"reg" binding:"required"`
}

func (h handlers) jetPhotos(ctx *gin.Context) {
	var params JetPhotosQueryParams

	if err := ctx.ShouldBind(&params); err != nil {
		message(ctx, http.StatusBadRequest, err.Error())
		return
	}

	result, err := h.Upstream.JetPhotos(params.Registration)

	if err != nil {
		message(ctx, http.StatusInternalServerError, "There was an error when get jet photos")
		log.Printf("%s", err.Error())
		return
	}

	ctx.JSON(http.StatusOK, result)
}
