package service

import (
	"air-trail-backend/internal/flightpath"
	"air-trail-backend/internal/model"
	"time"
)

type pointsOfAircraft interface {
	ForAircraftSince(icaoAddress string, since time.Time) ([]model.TrackPoint, error)
}

// Paths gives the path of an aircraft's latest flight.
type Paths struct {
	points pointsOfAircraft
}

func NewPaths(points pointsOfAircraft) *Paths {
	return &Paths{points}
}

// Latest returns the path of the latest flight in the last day: [[longitude, latitude, flightLevel, unixMs], ...]
func (p *Paths) Latest(icaoAddress string) ([][4]float64, error) {
	points, err := p.points.ForAircraftSince(icaoAddress, time.Now().Add(-24*time.Hour))

	if err != nil {
		return nil, err
	}

	path := make([]flightpath.Point, len(points))
	for i, point := range points {
		path[i] = point.PathPoint()
	}

	points = cleanPath(points[flightpath.LatestFlight(path):])
	result := make([][4]float64, len(points))

	for i, point := range points {
		result[i] = [4]float64{point.Longitude, point.Latitude, float64(point.FlightLevel), float64(point.Time.UnixMilli())}
	}

	return result, nil
}
