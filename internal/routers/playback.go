package routers

import (
	"air-trail-backend/internal/database/models"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// About 9,000 points, at 750,000 a day
const maxPlaybackWindow = 15 * time.Minute

var playbackRoute = Router{
	Name:     "Playback",
	Endpoint: "/playback",
	Handler:  playbackHandler,
	Method:   GET,
}

type PlaybackQueryParams struct {
	From int64  `form:"from" binding:"required"` // unix ms
	To   int64  `form:"to" binding:"required"`
	Icao string `form:"icao"` // optional: only this aircraft
}

type playbackTrack struct {
	IcaoAddress  string  `json:"icaoAddress"`
	Callsign     string  `json:"callsign"`
	Registration *string `json:"registration"`
	AircraftType *string `json:"aircraftType"`
	// [unixMs, longitude, latitude, flightLevel, speed, heading], oldest first
	Points [][6]float64 `json:"points"`
}

func init() {
	ROUTERS = append(ROUTERS, playbackRoute)
}

// playbackHandler returns the stored positions of all aircraft, or of one, between two times, for replaying them.
func playbackHandler(ctx *gin.Context) {
	var params PlaybackQueryParams

	if err := ctx.ShouldBindQuery(&params); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	from, to := time.UnixMilli(params.From), time.UnixMilli(params.To)

	if !to.After(from) || to.Sub(from) > maxPlaybackWindow {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": "to must be after from, by at most 15 minutes"})
		return
	}

	points, err := models.TrackPoint_Between(from, to, params.Icao)

	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}

	tracks := []*playbackTrack{}

	for _, point := range points {
		if len(tracks) == 0 || tracks[len(tracks)-1].IcaoAddress != point.IcaoAddress {
			tracks = append(tracks, &playbackTrack{IcaoAddress: point.IcaoAddress})
		}

		track := tracks[len(tracks)-1]
		track.Points = append(track.Points, [6]float64{float64(point.Time.UnixMilli()), point.Longitude, point.Latitude, float64(point.FlightLevel), float64(point.Speed), float64(point.Heading)})

		// The latest callsign; a blank one does not replace it
		if point.Callsign != "" {
			track.Callsign = point.Callsign
		}
	}

	addresses := make([]string, len(tracks))
	for i, track := range tracks {
		addresses[i] = track.IcaoAddress
	}

	aircrafts, err := models.Aircraft_ByAddress(addresses)

	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}

	for _, track := range tracks {
		aircraft := aircrafts[track.IcaoAddress]
		track.Registration, track.AircraftType = aircraft.Registration, aircraft.TypeCode
	}

	ctx.JSON(http.StatusOK, tracks)
}
