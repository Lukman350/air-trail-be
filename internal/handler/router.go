// Package handler turns HTTP requests into service calls and their results or errors into responses.
// Errors are answered as {"message": "..."}.
package handler

import (
	"air-trail-backend/internal/repository"
	"air-trail-backend/internal/service"
	"air-trail-backend/internal/upstream"

	"github.com/gin-gonic/gin"
)

// Deps is what the handlers call. Endpoints that only pass data through use a repository or the upstream client.
type Deps struct {
	Tracking     *service.Tracking
	Playback     *service.Playback
	Flights      *service.Flights
	Paths        *service.Paths
	Routes       *service.Routes
	Metar        *service.Metar
	Sigmets      *service.Sigmets
	Airports     *repository.Airports
	AirportStats *service.AirportStats
	Upstream     *upstream.Client
}

type handlers struct{ Deps }

// Register adds every endpoint to r.
func Register(r gin.IRouter, d Deps) {
	h := handlers{d}

	r.GET("/ws/cat021-track", h.tracksSocket)
	r.GET("/tracks", h.path)
	r.GET("/playback", h.playback)
	r.GET("/flights", h.flights)
	r.GET("/airports", h.airports)
	r.GET("/airport_stats", h.airportStats)
	r.GET("/waypoints", h.waypoints)
	r.GET("/:callsign/aftn", h.aftn)
	r.GET("/:callsign/route", h.usualRoute)
	r.GET("/routes", h.usualRoutes)
	r.GET("/metar", h.metar)
	r.GET("/sigmets", h.sigmets)
	r.GET("/jet_photos", h.jetPhotos)
}

func message(ctx *gin.Context, status int, text string) {
	ctx.JSON(status, gin.H{"message": text})
}

// The names of the binding structs appear in validation errors, which clients see: keep them.
type CallsignBinding struct {
	Callsign string `uri:"callsign" json:"callsign" binding:"required"`
}
