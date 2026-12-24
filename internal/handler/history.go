package handler

import (
	"air-trail-backend/internal/service"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

type TracksQueryParams struct {
	Icao string `form:"icao" binding:"required"`
}

// path returns the path of an aircraft's latest flight: [[longitude, latitude, flightLevel, unixMs], ...]
func (h handlers) path(ctx *gin.Context) {
	var params TracksQueryParams

	if err := ctx.ShouldBindQuery(&params); err != nil {
		message(ctx, http.StatusBadRequest, err.Error())
		return
	}

	result, err := h.Paths.Latest(params.Icao)

	if err != nil {
		message(ctx, http.StatusInternalServerError, err.Error())
		return
	}

	ctx.JSON(http.StatusOK, result)
}

type PlaybackQueryParams struct {
	From int64  `form:"from" binding:"required"` // unix ms
	To   int64  `form:"to" binding:"required"`
	Icao string `form:"icao"` // optional: only this aircraft
}

// playback returns the stored positions of all aircraft, or of one, between two times, for replaying them.
func (h handlers) playback(ctx *gin.Context) {
	var params PlaybackQueryParams

	if err := ctx.ShouldBindQuery(&params); err != nil {
		message(ctx, http.StatusBadRequest, err.Error())
		return
	}

	from, to := time.UnixMilli(params.From), time.UnixMilli(params.To)

	if !to.After(from) || to.Sub(from) > service.MaxPlaybackWindow {
		message(ctx, http.StatusBadRequest, "to must be after from, by at most 15 minutes")
		return
	}

	tracks, err := h.Playback.Tracks(from, to, params.Icao)

	if err != nil {
		message(ctx, http.StatusInternalServerError, err.Error())
		return
	}

	ctx.JSON(http.StatusOK, tracks)
}

type FlightsQueryParams struct {
	Callsign string `form:"callsign" binding:"required_without=Icao"`
	Icao     string `form:"icao"`
}

// flights returns the stored flights with a callsign in the last days, or all of one aircraft, newest first, for playback.
func (h handlers) flights(ctx *gin.Context) {
	var params FlightsQueryParams

	if err := ctx.ShouldBindQuery(&params); err != nil {
		message(ctx, http.StatusBadRequest, err.Error())
		return
	}

	search, term := h.Flights.Search, params.Callsign
	if params.Icao != "" {
		search, term = h.Flights.OfAircraft, params.Icao
	}

	flights, err := search(term)

	if err != nil {
		message(ctx, http.StatusInternalServerError, err.Error())
		return
	}

	ctx.JSON(http.StatusOK, flights)
}
