package radar

import (
	"math"
	"math/cmplx"
	"time"
)

// The settings below were chosen next to ADS-B (2026-12-24).
const (
	// How readily the path turns, in m/s. More follows turns closer, and also the errors of the plots.
	turnReadiness = 20
	// The least change of speed that counts, in m/s
	minTurn = 0.3
	// Plots err alike for a while, which an error that is new for each plot does not allow for
	alikeErrors  = 1.5
	minPlotError = 20
	// Plots this many times further off than usual count less
	strayPlot = 2.5
	// Rounds of deciding where the aircraft turned
	rounds = 8

	unsurePlace = 1e10
	unsureSpeed = 1e6
)

// moment is where an aircraft is, in metres north (real) and east (imaginary) of the first plot, and its velocity in
// metres a second, so the angle of the velocity is the heading. The variances are the same in all directions.
type moment struct {
	place, velocity                          complex128
	placeVariance, covariance, speedVariance float64
}

// follow returns the motion at a moment from the plots around it. An aircraft flies straight on for minutes, turns, and
// flies straight on again. So this looks for the path near the plots with the least change of velocity in all (total
// variation): one turn costs as much as its angle, weaving between plots costs more and gains little. That needs a
// Kalman smoother over all plots, a few times, each time allowing turns where the path turned before.
//
// All moments of a flight lie on the same path, so neighbouring points do not jump from one curve to another.
func follow(plots []Plot, at time.Time) Motion {
	origin := plots[0]
	metersPerLongitude := metersPerDegree * math.Cos(origin.Latitude*math.Pi/180)

	// The moment itself is among them, without a place
	nodes, asked := make([]Plot, 0, len(plots)+1), -1
	for _, plot := range plots {
		if asked < 0 && !plot.Time.Before(at) {
			asked = len(nodes)
			nodes = append(nodes, Plot{Time: at, Error: math.Inf(1)})
		}
		nodes = append(nodes, plot)
	}
	if asked < 0 {
		asked = len(nodes)
		nodes = append(nodes, Plot{Time: at, Error: math.Inf(1)})
	}

	places, usual := make([]complex128, len(nodes)), make([]float64, len(nodes))
	// Variances of each plot, and of the change of velocity since the one before
	noise, turn := make([]float64, len(nodes)), make([]float64, len(nodes))

	for i, node := range nodes {
		places[i] = complex((node.Latitude-origin.Latitude)*metersPerDegree, (node.Longitude-origin.Longitude)*metersPerLongitude)
		usual[i] = math.Max(node.Error*alikeErrors, minPlotError)
		noise[i] = usual[i] * usual[i]
		turn[i] = turnReadiness * turnReadiness
	}

	var path []moment
	for range rounds {
		path = smooth(nodes, places, noise, turn)

		for i := range nodes {
			if i > 0 {
				turn[i] = turnReadiness * math.Max(minTurn, cmplx.Abs(path[i].velocity-path[i-1].velocity))
			}
			if off := cmplx.Abs(places[i]-path[i].place) / usual[i] / strayPlot; off > 1 {
				noise[i] = usual[i] * usual[i] * off * off
			} else {
				noise[i] = usual[i] * usual[i]
			}
		}
	}

	found := path[asked]

	return Motion{
		Latitude:  origin.Latitude + real(found.place)/metersPerDegree,
		Longitude: origin.Longitude + imag(found.place)/metersPerLongitude,
		Speed:     cmplx.Abs(found.velocity) / metersPerKnot,
		Heading:   math.Mod(cmplx.Phase(found.velocity)*180/math.Pi+360, 360),
	}
}

// smooth is a Kalman filter forwards, and Rauch, Tung and Striebel's smoother back.
func smooth(nodes []Plot, places []complex128, noise, turn []float64) []moment {
	foretold, path := make([]moment, len(nodes)), make([]moment, len(nodes))

	for i := range nodes {
		m := moment{placeVariance: unsurePlace, speedVariance: unsureSpeed}
		if i > 0 {
			before, seconds := path[i-1], nodes[i].Time.Sub(nodes[i-1].Time).Seconds()
			m = moment{
				place:         before.place + complex(seconds, 0)*before.velocity,
				velocity:      before.velocity,
				placeVariance: before.placeVariance + 2*seconds*before.covariance + seconds*seconds*(before.speedVariance+turn[i]/3),
				covariance:    before.covariance + seconds*(before.speedVariance+turn[i]/2),
				speedVariance: before.speedVariance + turn[i],
			}
		}
		foretold[i] = m

		if !math.IsInf(noise[i], 1) {
			placeGain, speedGain := m.placeVariance/(m.placeVariance+noise[i]), m.covariance/(m.placeVariance+noise[i])
			missed := places[i] - m.place
			m = moment{
				place:         m.place + complex(placeGain, 0)*missed,
				velocity:      m.velocity + complex(speedGain, 0)*missed,
				placeVariance: m.placeVariance * (1 - placeGain),
				covariance:    m.covariance * (1 - placeGain),
				speedVariance: m.speedVariance - speedGain*m.covariance,
			}
		}
		path[i] = m
	}

	for i := len(nodes) - 2; i >= 0; i-- {
		m, next, seconds := path[i], foretold[i+1], nodes[i+1].Time.Sub(nodes[i].Time).Seconds()
		missedPlace, missedVelocity := path[i+1].place-next.place, path[i+1].velocity-next.velocity
		determinant := next.placeVariance*next.speedVariance - next.covariance*next.covariance

		// The covariances of this place or velocity with the next place and velocity
		correct := func(withPlace, withVelocity float64) complex128 {
			return complex((withPlace*next.speedVariance-withVelocity*next.covariance)/determinant, 0)*missedPlace +
				complex((withVelocity*next.placeVariance-withPlace*next.covariance)/determinant, 0)*missedVelocity
		}
		path[i].place += correct(m.placeVariance+seconds*m.covariance, m.covariance)
		path[i].velocity += correct(m.covariance+seconds*m.speedVariance, m.speedVariance)
	}

	return path
}
