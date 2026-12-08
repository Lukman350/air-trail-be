package routers

import (
	"air-trail-backend/internal/database/models"
	"net/http"

	"github.com/gin-gonic/gin"
)

var tracksRoute = Router{
	Name:     "Track Path",
	Endpoint: "/tracks",
	Handler:  tracksHandler,
	Method:   GET,
}

type TracksQueryParams struct {
	Icao string `form:"icao" binding:"required"`
}

func init() {
	ROUTERS = append(ROUTERS, tracksRoute)
}

// tracksHandler returns the path of an aircraft's latest flight: [[longitude, latitude, flightLevel, unixMs], ...]
func tracksHandler(ctx *gin.Context) {
	var params TracksQueryParams

	if err := ctx.ShouldBindQuery(&params); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}

	points, err := models.TrackPoint_CurrentFlight(params.Icao)

	if err != nil {
		ctx.JSON(http.StatusInternalServerError, gin.H{"message": err.Error()})
		return
	}

	result := make([][4]float64, len(points))

	for i, point := range points {
		result[i] = [4]float64{point.Longitude, point.Latitude, float64(point.FlightLevel), float64(point.Time.UnixMilli())}
	}

	ctx.JSON(http.StatusOK, result)
}
