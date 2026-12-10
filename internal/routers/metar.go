package routers

import (
	"air-trail-backend/internal/api"
	"air-trail-backend/internal/model"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

var metarRouter = Router{
	Name:     "METAR",
	Endpoint: "/metar",
	Handler:  metarHandler,
	Method:   GET,
}

type MetarQueryParams struct {
	Icao string `form:"icao" binding:"required,len=4,alpha"`
}

// A METAR changes every 30 to 60 minutes, and aviationweather.gov allows 100 requests a minute
const metarMaxAge = 5 * time.Minute

type cachedMetar struct {
	metar *model.Metar
	at    time.Time
}

// ICAO code to cachedMetar
var metarCache sync.Map

func init() {
	ROUTERS = append(ROUTERS, metarRouter)
}

func metarHandler(ctx *gin.Context) {
	var params MetarQueryParams
	if err := ctx.ShouldBind(&params); err != nil {
		ctx.JSON(http.StatusBadRequest, gin.H{"message": err.Error()})
		return
	}
	icao := strings.ToUpper(params.Icao)

	if cached, ok := metarCache.Load(icao); ok && time.Since(cached.(cachedMetar).at) < metarMaxAge {
		ctx.JSON(http.StatusOK, cached.(cachedMetar).metar)
		return
	}

	metar, err := api.Metar_Get(icao)
	var notFound *model.NotFoundError
	switch {
	case errors.As(err, &notFound):
		ctx.JSON(http.StatusNotFound, gin.H{"message": "No METAR for " + icao})
	case err != nil:
		log.Printf("METAR %s: %v", icao, err)
		ctx.JSON(http.StatusBadGateway, gin.H{"message": "Weather is not available right now"})
	default:
		metarCache.Store(icao, cachedMetar{metar, time.Now()})
		ctx.JSON(http.StatusOK, metar)
	}
}
