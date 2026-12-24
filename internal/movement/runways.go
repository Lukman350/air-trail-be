// Package movement finds landings, takeoffs, go-arounds and holdings in the positions of an aircraft.
package movement

import (
	_ "embed"
	"encoding/csv"
	"math"
	"strconv"
	"strings"

	"air-trail-backend/internal/model"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geo"
)

// Runways with known ends, from OurAirports (public domain), of the airports in airports_data.
//
//go:embed runways.csv
var runwaysCSV string

// runway is one direction of a runway.
type runway struct {
	airport   string
	name      string
	threshold orb.Point
	heading   float64
	length    float64 // metres
	elevation float64 // hundreds of feet, as flight levels
}

var runways = parseRunways(runwaysCSV)

func parseRunways(text string) []runway {
	rows, err := csv.NewReader(strings.NewReader(text)).ReadAll()
	if err != nil {
		panic(err) // embedded, so the tests catch it
	}

	number := func(text string) float64 {
		value, err := strconv.ParseFloat(text, 64)
		if err != nil {
			panic(err)
		}
		return value
	}
	var result []runway

	for _, row := range rows[1:] {
		start, end := orb.Point{number(row[4]), number(row[3])}, orb.Point{number(row[7]), number(row[6])}
		length, elevation := geo.Distance(start, end), number(row[1])/100
		result = append(result,
			runway{row[0], row[2], start, geo.Bearing(start, end), length, elevation},
			runway{row[0], row[5], end, geo.Bearing(end, start), length, elevation})
	}

	return result
}

// Area returns where to look for the movements of an airport, up to which flight level. False when its runways are unknown.
func Area(airport string) (area orb.Bound, maxFlightLevel float32, ok bool) {
	for _, runway := range runways {
		if runway.airport != airport {
			continue
		}

		around := geo.NewBoundAroundPoint(runway.threshold, approachLength+5_000)
		if ok {
			around = around.Union(area)
		}
		// 6,000 ft above the airport: a takeoff must be seen climbing
		area, maxFlightLevel, ok = around, float32(runway.elevation)+60, true
	}

	return area, maxFlightLevel, ok
}

// near skips the runways that are certainly further than 30 km away, without trigonometry.
func (r runway) near(point model.TrackPoint) bool {
	return math.Abs(r.threshold.Lat()-point.Latitude) < 0.3 && math.Abs(r.threshold.Lon()-point.Longitude) < 0.3
}

// place returns how far a position is past the threshold along the runway, and how far beside its centre line, in metres.
func (r runway) place(point model.TrackPoint) (along, beside float64) {
	position := orb.Point{point.Longitude, point.Latitude}
	distance := geo.Distance(r.threshold, position)
	angle := (geo.Bearing(r.threshold, position) - r.heading) * math.Pi / 180

	return distance * math.Cos(angle), math.Abs(distance * math.Sin(angle))
}

// inLine returns the runway whose centre line an aircraft flies along, from metres before the threshold to
// metres past the other end. Parallel runways can be 500 m apart, so the nearest line counts.
func inLine(point model.TrackPoint, before, past float64) (found runway, along float64, ok bool) {
	nearest := math.Inf(1)

	for _, runway := range runways {
		if !runway.near(point) || math.Abs(math.Remainder(float64(point.Heading)-runway.heading, 360)) > maxCourseError {
			continue
		}

		distance, beside := runway.place(point)
		outside := math.Max(0, math.Max(-distance, distance-runway.length))

		if distance < -before || distance > runway.length+past || beside > maxBeside+outside*maxBesideShare || beside >= nearest {
			continue
		}
		found, along, nearest, ok = runway, distance, beside, true
	}

	return found, along, ok
}

func distance(a, b model.TrackPoint) float64 {
	return geo.Distance(orb.Point{a.Longitude, a.Latitude}, orb.Point{b.Longitude, b.Latitude})
}
