package movement

import (
	"air-trail-backend/internal/model"
	"time"
)

const (
	// Standing aircraft are not stored, so a queue for the runway looks like silence. A longer one is a stand.
	parkedAfter = 10 * time.Minute
	// Metres around a stand: buildings reflect the radar, which moves parked aircraft
	standRadius = 100
)

// TaxiTime returns how long an aircraft taxied: from the landing to its stand, or from its stand to the takeoff,
// queueing included. False when that was not seen to the end, which needs a ground radar.
// from and to are the time range of the points.
func (m Movement) TaxiTime(points []model.TrackPoint, from, to time.Time) (time.Duration, bool) {
	if m.Ground < 0 {
		return 0, false
	}

	step := 1
	if m.Kind == Takeoff {
		step = -1
	}

	// To where the aircraft stood
	stand := m.Ground
	for next := stand + step; next >= 0 && next < len(points); next = stand + step {
		if points[next].Speed >= groundSpeed || points[next].Time.Sub(points[stand].Time).Abs() > parkedAfter {
			break
		}
		stand = next
	}
	if points[stand].Time.Sub(from) < parkedAfter || to.Sub(points[stand].Time) < parkedAfter {
		return 0, false // not seen standing before from, or not yet
	}

	// And back to where it arrived there or left it
	edge := stand
	for edge != m.Ground && distance(points[edge], points[stand]) <= standRadius {
		edge -= step
	}

	taxi := points[edge].Time.Sub(points[m.Ground].Time).Abs()

	return taxi, taxi >= time.Minute
}
