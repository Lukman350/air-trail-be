package service

import (
	"air-trail-backend/internal/model"
	"math"
	"time"
)

const (
	// Turning aircraft are stored every few seconds, so a longer silence in a turn means that data is missing:
	// a restart of this server, or no sensor that sees the aircraft.
	minTurnGap = 15 * time.Second
	// Longer, and the guess was 1 to 3 km off
	maxTurnGap = 4 * time.Minute
	// Degrees. Headings from radar are 3 to 6 off. With that, the curve of a smaller turn was worse than the line.
	minGapTurn = 15
	// How much longer or shorter than the flown distance the curve may be. More means the aircraft flew
	// something else, such as a lap.
	maxCurveError = 0.15
	fillInterval  = 5 * time.Second

	metersPerDegree = 111_195
)

// fillGaps adds estimated points where an aircraft turned while no sensor saw it, instead of a straight line that
// cuts the corner. On hidden stretches of ADS-B this was 149 m off where the line was 749 m off (median of the
// worst point, 30 to 60 s, turns of 30 to 60 degrees, 2026-12-24). The points are not stored.
func fillGaps(points []model.TrackPoint) []model.TrackPoint {
	var filled []model.TrackPoint

	for i, point := range points {
		if i > 0 {
			filled = append(filled, curveBetween(points[i-1], point)...)
		}
		filled = append(filled, point)
	}

	return filled
}

// curveBetween returns points on the smooth curve (cubic Hermite) that leaves from and reaches to with the
// speed and heading they have. None when there is no gap with a turn, or the curve cannot be what was flown.
func curveBetween(from, to model.TrackPoint) []model.TrackPoint {
	gap := to.Time.Sub(from.Time)
	turn := math.Remainder(float64(to.Heading-from.Heading), 360)

	if gap < minTurnGap || gap > maxTurnGap || math.Abs(turn) < minGapTurn || from.Speed < 50 || to.Speed < 50 {
		return nil
	}

	metersPerLongitude := metersPerDegree * math.Cos(from.Latitude*math.Pi/180)
	east, north := (to.Longitude-from.Longitude)*metersPerLongitude, (to.Latitude-from.Latitude)*metersPerDegree

	// The way it would fly in the whole gap, straight on
	ahead := func(point model.TrackPoint) (east, north float64) {
		distance := float64(point.Speed) * metersPerSecondPerKnot * gap.Seconds()
		sin, cos := math.Sincos(float64(point.Heading) * math.Pi / 180)
		return distance * sin, distance * cos
	}
	startEast, startNorth := ahead(from)
	endEast, endNorth := ahead(to)

	steps := int(math.Ceil(float64(gap) / float64(fillInterval)))
	var points []model.TrackPoint
	var length, lastEast, lastNorth float64

	for step := 1; step <= steps; step++ {
		part := float64(step) / float64(steps)
		start, middle, end := part*(1-part)*(1-part), part*part*(3-2*part), part*part*(part-1)
		x := start*startEast + middle*east + end*endEast
		y := start*startNorth + middle*north + end*endNorth
		course := math.Atan2(x-lastEast, y-lastNorth) * 180 / math.Pi

		length += math.Hypot(x-lastEast, y-lastNorth)
		lastEast, lastNorth = x, y

		point := from
		point.Time = from.Time.Add(time.Duration(part * float64(gap)))
		point.Longitude = from.Longitude + x/metersPerLongitude
		point.Latitude = from.Latitude + y/metersPerDegree
		point.FlightLevel += float32(part) * (to.FlightLevel - from.FlightLevel)
		point.Speed += float32(part) * (to.Speed - from.Speed)
		point.Heading = float32(math.Mod(course+360, 360))
		points = append(points, point)
	}

	flown := float64(from.Speed+to.Speed) / 2 * metersPerSecondPerKnot * gap.Seconds()
	if math.Abs(length/flown-1) > maxCurveError {
		return nil
	}

	return points[:steps-1]
}
