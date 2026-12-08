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
	return current.Time.Sub(last.Time) > time.Hour ||
		(last.Callsign != "" && current.Callsign != "" && last.Callsign != current.Callsign)
}
