package model

import (
	"air-trail-backend/internal/flightpath"
	"time"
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
