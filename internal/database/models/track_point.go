package models

import (
	"air-trail-backend/internal/database"
	"air-trail-backend/internal/flightpath"
	"log"
	"time"

	"gorm.io/gorm/clause"
)

// TrackPoint is one stored aircraft position, for flight paths and playback.
type TrackPoint struct {
	IcaoAddress string    `gorm:"primaryKey"`
	Time        time.Time `gorm:"primaryKey;index:idx_track_points_time"`
	Callsign    string
	Latitude    float64
	Longitude   float64
	FlightLevel float32
	Speed       float32
	Heading     float32
}

func (TrackPoint) TableName() string {
	return "track_points"
}

func (point TrackPoint) PathPoint() flightpath.Point {
	return flightpath.Point{
		Time:        point.Time,
		Callsign:    point.Callsign,
		FlightLevel: point.FlightLevel,
		Speed:       point.Speed,
		Heading:     point.Heading,
	}
}

func TrackPoint_Save(points []TrackPoint) error {
	if len(points) == 0 {
		return nil
	}

	return database.Pgsql.Clauses(clause.OnConflict{DoNothing: true}).CreateInBatches(points, 1000).Error
}

// TrackPoint_DeleteBefore deletes older points and returns how many.
func TrackPoint_DeleteBefore(limit time.Time) (int64, error) {
	result := database.Pgsql.Where("time < ?", limit).Delete(&TrackPoint{})

	return result.RowsAffected, result.Error
}

// TrackPoint_CurrentFlight returns the points of an aircraft's latest flight, oldest first.
func TrackPoint_CurrentFlight(icaoAddress string) ([]TrackPoint, error) {
	var points []TrackPoint

	err := database.Pgsql.
		Where("icao_address = ? AND time > ?", icaoAddress, time.Now().Add(-24*time.Hour)).
		Order("time").
		Find(&points).Error

	if err != nil {
		return nil, err
	}

	for i := len(points) - 1; i > 0; i-- {
		if flightpath.IsNewFlight(points[i-1].PathPoint(), points[i].PathPoint()) {
			return points[i:], nil
		}
	}

	return points, nil
}

func init() {
	log.Println("[DATABASE] Running auto migration for table track_points ...")
	if err := database.Pgsql.AutoMigrate(&TrackPoint{}); err != nil {
		log.Printf("[DATABASE] Auto migration failed for table track_points: %v\n", err)
	}
}
