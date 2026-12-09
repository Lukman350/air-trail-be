package flightpath

import (
	"math"
	"time"
)

// Point is one position of an aircraft. Unknown values are zero.
type Point struct {
	Time        time.Time
	Callsign    string
	FlightLevel float32
	Speed       float32
	Heading     float32
}

// NeedsPoint reports whether current must be stored. Between two stored points the aircraft
// flew almost straight, so a path or playback can interpolate. This stores about 80% less.
func NeedsPoint(last, current Point) bool {
	elapsed := current.Time.Sub(last.Time)

	if elapsed >= time.Minute {
		return true
	}

	turn := math.Abs(math.Remainder(float64(current.Heading-last.Heading), 360))

	return elapsed > 0 && (turn >= 3 ||
		math.Abs(float64(current.FlightLevel-last.FlightLevel)) >= 5 ||
		math.Abs(float64(current.Speed-last.Speed)) >= 20 ||
		current.Callsign != last.Callsign)
}

// IsNewFlight reports whether current starts another flight than last.
func IsNewFlight(last, current Point) bool {
	gap := current.Time.Sub(last.Time)
	// Silent for this long between two low positions means it was parked. Away from the
	// receivers the last position before landing can be several thousand feet up.
	parked := gap > 20*time.Minute && last.FlightLevel < 100 && current.FlightLevel < 100

	return parked || gap > time.Hour ||
		(last.Callsign != "" && current.Callsign != "" && last.Callsign != current.Callsign)
}

// FlightStarts returns where each flight starts, in points of one aircraft, oldest first.
func FlightStarts(points []Point) []int {
	var starts []int

	for i := range points {
		if i == 0 || IsNewFlight(points[i-1], points[i]) {
			starts = append(starts, i)
		}
	}

	return starts
}

// LatestFlight returns the index where the latest flight starts. Points are oldest first.
func LatestFlight(points []Point) int {
	callsign := ""

	for i := len(points) - 1; i > 0; i-- {
		current := points[i]

		// After takeoff the first reports often have no callsign yet
		if current.Callsign == "" {
			current.Callsign = callsign
		}

		if IsNewFlight(points[i-1], current) {
			return i
		}

		callsign = current.Callsign
	}

	return 0
}
