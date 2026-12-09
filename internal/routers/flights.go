package routers

import (
	"air-trail-backend/internal/database/models"
	"air-trail-backend/internal/flightpath"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// There is no index on callsign, so the search reads every point of these days
const flightSearchDays = 7

var flightsRoute = Router{
	Name:     "Flights",
	Endpoint: "/flights",
	Handler:  flightsHandler,
	Method:   GET,
}

type FlightsQueryParams struct {
	Callsign string `form:"callsign" binding:"required"`
}

type flightSummary struct {
	IcaoAddress  string  `json:"icaoAddress"`
	Callsign     string  `json:"callsign"`
	Registration *string `json:"registration"`
	AircraftType *string `json:"aircraftType"`
	From         int64   `json:"from"` // unix ms of the first point
	To           int64   `json:"to"`   // unix ms of the last point
}

func init() {
	ROUTERS = append(ROUTERS, flightsRoute)
}

// flightsHandler returns the stored flights with a callsign in the last days, newest first, for playback.
func flightsHandler(ctx *gin.Context) {
	var params FlightsQueryParams

	if err := ctx.ShouldBindQuery(&params); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	callsign := strings.ToUpper(strings.ReplaceAll(params.Callsign, " ", ""))
	points, err := models.TrackPoint_ByCallsign(callsign, time.Now().AddDate(0, 0, -flightSearchDays))

	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}

	flights := []*flightSummary{}

	// Points come by aircraft, so each aircraft's points are one run
	for start := 0; start < len(points); {
		end := start
		for end < len(points) && points[end].IcaoAddress == points[start].IcaoAddress {
			end++
		}

		run := points[start:end]
		path := make([]flightpath.Point, len(run))
		for i, point := range run {
			path[i] = point.PathPoint()
		}

		starts := append(flightpath.FlightStarts(path), len(run))
		for i := 0; i+1 < len(starts); i++ {
			flights = append(flights, &flightSummary{
				IcaoAddress: run[0].IcaoAddress,
				Callsign:    callsign,
				From:        run[starts[i]].Time.UnixMilli(),
				To:          run[starts[i+1]-1].Time.UnixMilli(),
			})
		}

		start = end
	}

	sort.Slice(flights, func(i, j int) bool { return flights[i].From > flights[j].From })

	addresses := make([]string, len(flights))
	for i, flight := range flights {
		addresses[i] = flight.IcaoAddress
	}

	aircrafts, err := models.Aircraft_ByAddress(addresses)

	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}

	for _, flight := range flights {
		aircraft := aircrafts[flight.IcaoAddress]
		flight.Registration, flight.AircraftType = aircraft.Registration, aircraft.TypeCode
	}

	ctx.JSON(http.StatusOK, flights)
}
