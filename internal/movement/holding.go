package movement

import (
	"air-trail-backend/internal/model"
	"math"
	"time"
)

const (
	// HoldingWindow is how far back a holding looks: a lap takes 4 to 6 minutes, longer up high.
	HoldingWindow = 12 * time.Minute
	// Degrees. A lap turns 360, but its first and last heading differ a little.
	fullLap = 340
	// Metres from where the lap began. An aircraft that leaves the holding is further away within a minute or two.
	holdingRadius = 8_000
	// Up high two thirds of a lap is enough while the second turn goes on: airliners do not circle there for another
	// reason. Lower down it may be the way to a runway. The far end of the lap is further from where it began.
	partLap         = 240
	partLapRadius   = 15_000
	minPartLapLevel = 100
	// An aircraft that climbs this many flight levels on the way is departing
	maxHoldingClimb = 10
	// Degrees in the last minute. Less means that the turn is over, perhaps because the aircraft left.
	minCurrentTurn = 30
	// Below this flight level, circling is flying circuits around an airfield
	minHoldingLevel = 30
	// An aircraft cannot turn faster than about 3 degrees a second; heading errors do
	maxTurnRate = 5
)

// IsHolding tells whether an aircraft just flew a whole lap and is back near where it began, or up high most of a lap.
// Points are oldest first.
func IsHolding(points []model.TrackPoint) bool {
	if len(points) == 0 {
		return false
	}

	last := points[len(points)-1]
	if last.FlightLevel < minHoldingLevel || last.Speed < flyingSpeed {
		return false
	}

	turned, isTurning := 0.0, false
	for i := len(points) - 1; i > 0; i-- {
		point, next := points[i-1], points[i]
		if last.Time.Sub(point.Time) > HoldingWindow || point.FlightLevel < minHoldingLevel {
			return false
		}

		turn := math.Remainder(float64(next.Heading-point.Heading), 360)
		// Points at least a minute apart may hide a turn, but not its direction
		if math.Abs(turn) > maxTurnRate*next.Time.Sub(point.Time).Seconds()+10 {
			return false
		}
		turned += turn
		if math.Abs(turned) >= minCurrentTurn && last.Time.Sub(point.Time) <= time.Minute {
			isTurning = true
		}

		if math.Abs(turned) >= fullLap && distance(point, last) <= holdingRadius {
			return true
		}
		if isTurning && math.Abs(turned) >= partLap && last.FlightLevel >= minPartLapLevel &&
			last.FlightLevel-point.FlightLevel < maxHoldingClimb && distance(point, last) <= partLapRadius {
			return true
		}
	}

	return false
}
