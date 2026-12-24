package service

import (
	"air-trail-backend/internal/model"
	"math"
	"time"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geo"
)

const (
	// Buildings reflect the ground radar, which moves aircraft at their gate up to 90 m, at up to 18 kt
	// (pier B, 2026-12-11). An aircraft that stood still this long is parked until it is this many metres away.
	parkedAfter  = 2 * time.Minute
	parkedRadius = 100
	// Metres. Ground positions are rounded to 11 m.
	standingRadius = 15
	// Reports this close together cannot lie beside the course, not even in a turn.
	maxSidewaysGap = 10 * time.Second
	// Degrees between the course and the way to the next point.
	maxSideways = 60
)

func distanceBetween(a, b model.TrackPoint) float64 {
	return geo.Distance(orb.Point{a.Longitude, a.Latitude}, orb.Point{b.Longitude, b.Latitude})
}

func isOnGround(point model.TrackPoint) bool {
	return point.FlightLevel < 5 && point.Speed < 50
}

// parking leaves out the positions of a parked aircraft.
type parking struct {
	// Where the aircraft last came to a stop, or is now
	place    model.TrackPoint
	lastSeen time.Time
	parked   bool
	// Positions away from the place: the way out, once the aircraft is far enough
	waiting []model.TrackPoint
}

// add returns the points that belong to the path now that the aircraft is at this one.
func (p *parking) add(point model.TrackPoint) []model.TrackPoint {
	if !isOnGround(point) {
		*p = parking{}
		return []model.TrackPoint{point}
	}

	// Aircraft that stand still are not stored, so in stored points silence means the same
	silent := !p.lastSeen.IsZero() && point.Time.Sub(p.lastSeen) >= parkedAfter
	moved := distanceBetween(p.place, point)
	p.lastSeen = point.Time

	if moved <= parkedRadius && (silent || (moved <= standingRadius && point.Time.Sub(p.place.Time) >= parkedAfter)) {
		p.parked = true
	}

	if p.parked && moved <= parkedRadius {
		if moved <= standingRadius {
			p.waiting = nil
			point.Latitude, point.Longitude = p.place.Latitude, p.place.Longitude
			return []model.TrackPoint{point}
		}

		for len(p.waiting) > 0 && point.Time.Sub(p.waiting[0].Time) > parkedAfter {
			p.waiting = p.waiting[1:]
		}
		p.waiting = append(p.waiting, point)
		return nil
	}

	path := append(p.waiting, point)

	if p.parked || moved > standingRadius {
		*p = parking{place: point, lastSeen: point.Time}
	}

	return path
}

// isSideways tells whether an aircraft in the air would have flown beside its course from one point to the
// next. Then the first one is wrong: radar was up to 2 km off when ADS-B returned (CTV915, 2026-12-11).
func isSideways(from, to model.TrackPoint) bool {
	if isOnGround(from) || isOnGround(to) || to.Time.Sub(from.Time) > maxSidewaysGap || distanceBetween(from, to) < standingRadius {
		return false
	}

	course := geo.Bearing(orb.Point{from.Longitude, from.Latitude}, orb.Point{to.Longitude, to.Latitude})

	return math.Abs(math.Remainder(course-float64(to.Heading), 360)) > maxSideways
}

// cleanPath leaves out the points of one aircraft that only show errors of the sensors, and fills gaps in turns.
// Oldest first.
func cleanPath(points []model.TrackPoint) []model.TrackPoint {
	var parking parking
	var path []model.TrackPoint

	for _, next := range points {
		for _, point := range parking.add(next) {
			for len(path) > 0 && isSideways(path[len(path)-1], point) {
				path = path[:len(path)-1]
			}
			path = append(path, point)
		}
	}

	return fillGaps(path)
}
