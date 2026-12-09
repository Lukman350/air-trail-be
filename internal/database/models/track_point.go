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

	path := make([]flightpath.Point, len(points))

	for i, point := range points {
		path[i] = point.PathPoint()
	}

	return points[flightpath.LatestFlight(path):], nil
}

// TrackPoint_ByCallsign returns the points with a callsign since a time, without position, by aircraft and then by time.
func TrackPoint_ByCallsign(callsign string, since time.Time) ([]TrackPoint, error) {
	var points []TrackPoint

	err := database.Pgsql.Select("icao_address, time, callsign, flight_level").
		Where("time > ? AND callsign = ?", since, callsign).
		Order("icao_address, time").
		Find(&points).Error

	return points, err
}

// TrackPoint_Between returns the points in a time range, of one aircraft or with an empty address of all, by aircraft and then by time.
func TrackPoint_Between(from, to time.Time, icaoAddress string) ([]TrackPoint, error) {
	var points []TrackPoint

	query := database.Pgsql.Where("time >= ? AND time < ?", from, to)
	if icaoAddress != "" {
		query = query.Where("icao_address = ?", icaoAddress)
	}
	err := query.Order("icao_address, time").Find(&points).Error

	return points, err
}

// TrackPoint_LastHeadings returns the last heading of each aircraft that moved since a time.
func TrackPoint_LastHeadings(since time.Time, minSpeed float32) (map[string]float32, error) {
	var points []TrackPoint

	err := database.Pgsql.
		Raw("SELECT DISTINCT ON (icao_address) icao_address, heading FROM track_points WHERE time > ? AND speed >= ? ORDER BY icao_address, time DESC", since, minSpeed).
		Scan(&points).Error

	headings := make(map[string]float32, len(points))

	for _, point := range points {
		headings[point.IcaoAddress] = point.Heading
	}

	return headings, err
}

func init() {
	log.Println("[DATABASE] Running auto migration for table track_points ...")
	if err := database.Pgsql.AutoMigrate(&TrackPoint{}); err != nil {
		log.Printf("[DATABASE] Auto migration failed for table track_points: %v\n", err)
	}
}
