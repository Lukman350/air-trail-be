package movement

import (
	"air-trail-backend/internal/model"
	"math"
	"time"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geo"
)

const (
	// Degrees between the heading and the runway: crosswind turns the nose
	maxCourseError = 15
	// Metres beside the centre line, plus a share of the distance to the runway. Positions are rounded to 11 m.
	maxBeside      = 250
	maxBesideShare = 0.05
	// Metres before the threshold where an approach counts, and past the runway where a takeoff does
	approachLength = 15_000
	takeoffLength  = 15_000

	// Knots. Slower means on the ground, faster than flying means in the air.
	groundSpeed = 50
	flyingSpeed = 80
	// Hundreds of feet above the airport, as flight levels
	groundHeight = 5
	// ADS-B is lost behind terrain and buildings: an approach that was this low has landed
	lostHeight = 20
	// An approach is broken off once it was below maxGoAroundHeight and then climbs this much
	maxGoAroundHeight = 20
	goAroundClimb     = 7
	// Silence that ends an approach
	silence = 5 * time.Minute
)

type Kind string

const (
	Landing  Kind = "landing"
	Takeoff  Kind = "takeoff"
	GoAround Kind = "goAround"
)

// Movement is one use of a runway.
type Movement struct {
	Kind    Kind
	Airport string
	Runway  string
	Time    time.Time
	// Index in the points: the first one on the ground of a landing that was seen to the end,
	// or the last one on the ground before a takeoff. Otherwise -1.
	Ground int
}

type approach struct {
	runway runway
	lowest float64
	at     time.Time
}

// Find returns the movements in the points of one aircraft, oldest first. The last approach counts as a landing
// once the aircraft has been silent until now.
func Find(points []model.TrackPoint, now time.Time) []Movement {
	var movements []Movement
	var final *approach
	ground := -1     // last point on the ground
	waiting := false // on the ground, or not seen yet: the next climb is a takeoff

	landed := func(at time.Time, index int) {
		movements = append(movements, Movement{Landing, final.runway.airport, final.runway.name, at, index})
		final = nil
	}
	// lost ends an approach that was not seen to the end
	lost := func() {
		if final != nil && final.lowest <= lostHeight {
			landed(final.at, -1)
			waiting = true
		}
		final = nil
	}

	for i, point := range points {
		if i == 0 || point.Time.Sub(points[i-1].Time) > silence {
			lost()
			if i == 0 || points[i-1].FlightLevel < 100 {
				waiting = true
			}
		}

		if point.Speed < groundSpeed && (final == nil || float64(point.FlightLevel)-final.runway.elevation < groundHeight) {
			// Slow and high is a helicopter, or a report without speed
			if final != nil {
				landed(point.Time, i)
			}
			if onAirport(point) {
				ground, waiting = i, true
			}
			continue
		}

		if point.Speed < flyingSpeed {
			continue
		}

		if waiting {
			if runway, along, ok := inLine(point, 0, takeoffLength); ok && height(point, runway) < 5+(along/runway.length)*30 && climbs(points[i:], runway) {
				if ground >= 0 && point.Time.Sub(points[ground].Time) > silence {
					ground = -1
				}
				at := point.Time
				if ground >= 0 {
					at = points[ground].Time
				}
				movements = append(movements, Movement{Takeoff, runway.airport, runway.name, at, ground})
				waiting, ground, final = false, -1, nil
				continue
			}
		}

		if final != nil && height(point, final.runway) > final.lowest+goAroundClimb {
			if final.lowest <= maxGoAroundHeight {
				movements = append(movements, Movement{GoAround, final.runway.airport, final.runway.name, final.at, -1})
			}
			final, waiting = nil, false
		}

		if runway, along, ok := inLine(point, approachLength, 0); ok && (along < 0 || final != nil) {
			// Not above the 3 degree path by much, or it flies over
			if h := height(point, runway); h < 10-along/1000*2.2 {
				if final == nil || h <= final.lowest || final.runway.airport != runway.airport {
					final = &approach{runway, h, point.Time}
				}
				waiting = false
			}
		}
	}

	if len(points) > 0 && now.Sub(points[len(points)-1].Time) > silence {
		lost()
	}

	return movements
}

func height(point model.TrackPoint, runway runway) float64 {
	return float64(point.FlightLevel) - runway.elevation
}

func onAirport(point model.TrackPoint) bool {
	for _, runway := range runways {
		if runway.near(point) && geo.Distance(runway.threshold, orb.Point{point.Longitude, point.Latitude}) < 6_000 && height(point, runway) < groundHeight {
			return true
		}
	}
	return false
}

// climbs tells whether an aircraft gains 1,000 ft in the next minutes.
func climbs(points []model.TrackPoint, runway runway) bool {
	highest := math.Inf(-1)
	for _, point := range points {
		if point.Time.Sub(points[0].Time) > 3*time.Minute {
			break
		}
		highest = math.Max(highest, float64(point.FlightLevel))
	}
	return highest >= float64(points[0].FlightLevel)+10
}
