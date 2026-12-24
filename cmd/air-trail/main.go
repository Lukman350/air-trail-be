package main

import (
	"air-trail-backend/internal/config"
	"air-trail-backend/internal/database"
	"air-trail-backend/internal/handler"
	"air-trail-backend/internal/repository"
	"air-trail-backend/internal/service"
	"air-trail-backend/internal/upstream"
	"log"
	"time"

	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()
	gin.SetMode(cfg.Mode)

	db := database.MustOpen(cfg.Database)

	aircraft := repository.NewAircraft(db)
	trackPoints := repository.NewTrackPoints(db)
	up := upstream.New(cfg.Upstream)

	tracking := service.NewTracking([]service.TrackFeed{
		{Name: "Cat021", Get: up.Cat021, Stream: up.StreamCat021},
		{Name: "Cat062", Get: up.Cat062, Stream: up.StreamCat062},
		{Name: "Cat048", Get: up.Cat048, Stream: up.StreamCat048},
	}, aircraft, trackPoints)
	tracking.Start()

	router := gin.Default()

	cors := cors.New(cors.Config{
		AllowOrigins:     []string{"http://localhost:3000", "http://localhost:5173", "http://localhost:5500"},
		AllowMethods:     []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Authorization"},
		ExposeHeaders:    []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           12 * time.Hour,
	})

	router.Use(cors)

	aircraftIcons := router.Group("/aircraft")
	aircraftIcons.Use(cors)
	aircraftIcons.Static("/", "./web/static/icons/aircraft")

	handler.Register(router, handler.Deps{
		Tracking:     tracking,
		Playback:     service.NewPlayback(trackPoints, aircraft),
		Flights:      service.NewFlights(trackPoints, aircraft),
		Paths:        service.NewPaths(trackPoints),
		Routes:       service.NewRoutes(repository.NewRoutes(db)),
		Metar:        service.NewMetar(up),
		Sigmets:      service.NewSigmets(up),
		Airports:     repository.NewAirports(db),
		AirportStats: service.NewAirportStats(trackPoints),
		Upstream:     up,
	})

	log.Printf("🚀 Starting application in %s mode on localhost:%s", gin.Mode(), cfg.Port)
	if err := router.Run(":" + cfg.Port); err != nil {
		log.Fatal(err)
	}
}
