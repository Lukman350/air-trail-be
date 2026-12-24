package radar

import (
	"math"
	"math/cmplx"
)

// What an aircraft may be doing: flying straight, or turning left or right, in degrees a second.
// Airliners turn at 3 at most, and at half of that when they are fast.
var turnRates = [5]float64{0, -3, -1.5, 1.5, 3}

const (
	// Seconds that straight flight and a turn last on average
	straightDuration = 1200
	turnDuration     = 60
	// How many turns end in straight flight; the others go on at another rate
	turnsToStraight = 0.7
	// How far the speed may stray from the hypothesis, in m/s after a second. It grows with the square root of the time.
	straightNoise = 1
	turnNoise     = 2
	// Metres a plot may be off sideways. Each radar and distance has its own, so it is measured on the way.
	firstPlotError = 80
	// At first it is guessed from the time between plots: radars far away send fewer. Metres a second.
	plotErrorPerSecond = 25
	minPlotError       = 20
	maxPlotError       = 800
	// How much of a new measurement goes into that
	plotErrorWeight = 0.12
	// Plots after which the filter knows the speed well enough to measure the error
	settledPlots = 4
	// m/s, any direction
	firstSpeedError = 200
)

// filter estimates how one aircraft moves from the plots of one radar. It is an interacting multiple model filter:
// a Kalman filter for each turn rate, weighed by how well it foretold the plots. So it is steady on straight flight
// and still sees a turn after a few plots. The settings below were chosen next to ADS-B (2026-12-24).
//
// Vectors are complex numbers: north is real and east imaginary, so the angle of a velocity is its heading.
type filter struct {
	last       Plot
	count      int
	hypotheses [5]hypothesis
	// Variance of a plot in each direction, in square metres
	plotVariance float64
}

type hypothesis struct {
	probability float64
	// Metres from the last plot, and metres a second
	position, velocity complex128
	// How unsure both are. Errors are taken as equal in all directions.
	positionVariance, velocityVariance float64
	covariance                         complex128
}

func newFilter(plot Plot) *filter {
	f := &filter{last: plot, count: 1}

	for i, probability := range [5]float64{0.9, 0.025, 0.025, 0.025, 0.025} {
		f.hypotheses[i] = hypothesis{probability: probability, velocityVariance: firstSpeedError * firstSpeedError}
	}

	return f
}

// offset returns how many metres north and east of the last plot a plot is.
func (f *filter) offset(plot Plot) complex128 {
	return complex((plot.Latitude-f.last.Latitude)*metersPerDegree, (plot.Longitude-f.last.Longitude)*metersPerDegree*math.Cos(plot.Latitude*math.Pi/180))
}

func (f *filter) add(plot Plot) {
	seconds := plot.Time.Sub(f.last.Time).Seconds()
	moved := f.offset(plot)

	if f.count == 1 {
		f.plotVariance = math.Pow(math.Min(math.Max(firstPlotError, plotErrorPerSecond*seconds), maxPlotError), 2)
		for i := range f.hypotheses {
			f.hypotheses[i].positionVariance = f.plotVariance
		}
	}

	before := f.hypotheses

	var total, missed, expected float64

	for i := range f.hypotheses {
		h := mix(before, i, seconds)
		h.predict(turnRates[i], seconds)

		missed += h.probability * square(moved-h.position) / 2
		expected += h.probability * h.positionVariance
		h.correct(moved, f.plotVariance)

		// From here on, positions are relative to the new plot
		h.position -= moved
		total += h.probability
		f.hypotheses[i] = h
	}

	for i := range f.hypotheses {
		f.hypotheses[i].probability /= total
	}

	f.last = plot
	f.count++

	if f.count > settledPlots {
		// One plot far off says little about the others
		measured := math.Min(math.Max(missed-expected, 0), 9*f.plotVariance)
		f.plotVariance += plotErrorWeight * (measured - f.plotVariance)
		f.plotVariance = math.Min(math.Max(f.plotVariance, minPlotError*minPlotError), maxPlotError*maxPlotError)
	}
}

// change returns how likely an aircraft that does one thing does another some seconds later.
func change(from, to int, seconds float64) float64 {
	duration := float64(turnDuration)
	if from == 0 {
		duration = straightDuration
	}
	same := math.Exp(-seconds / duration)

	switch {
	case from == to:
		return same
	case from == 0:
		return (1 - same) / 4
	case to == 0:
		return (1 - same) * turnsToStraight
	default:
		return (1 - same) * (1 - turnsToStraight) / 3
	}
}

// mix returns what is known about the aircraft if it now does what hypothesis `to` says, whatever it did before.
func mix(before [5]hypothesis, to int, seconds float64) hypothesis {
	var weights [5]float64
	var mixed hypothesis

	for from, h := range before {
		weights[from] = change(from, to, seconds) * h.probability
		mixed.probability += weights[from]
	}
	for from, h := range before {
		weights[from] /= mixed.probability
		mixed.position += complex(weights[from], 0) * h.position
		mixed.velocity += complex(weights[from], 0) * h.velocity
	}
	for from, h := range before {
		// Where the hypotheses disagree, less is known
		position, velocity := h.position-mixed.position, h.velocity-mixed.velocity
		mixed.positionVariance += weights[from] * (h.positionVariance + square(position)/2)
		mixed.velocityVariance += weights[from] * (h.velocityVariance + square(velocity)/2)
		mixed.covariance += complex(weights[from], 0) * (h.covariance + position*cmplx.Conj(velocity)/2)
	}

	return mixed
}

// predict flies on for some seconds, turning at a rate.
func (h *hypothesis) predict(turnRate, seconds float64) {
	// The velocity turns by this, and moves the aircraft by that times itself
	turn, move, noise := complex(1, 0), complex(seconds, 0), float64(straightNoise)

	if turnRate != 0 {
		rate := complex(0, turnRate*math.Pi/180)
		turn = cmplx.Exp(rate * complex(seconds, 0))
		move = (turn - 1) / rate
		noise = turnNoise
	}

	h.position += move * h.velocity
	h.velocity *= turn
	h.positionVariance += 2*real(cmplx.Conj(move)*h.covariance) + square(move)*h.velocityVariance + noise*noise*seconds*seconds*seconds/3
	h.covariance = (h.covariance+move*complex(h.velocityVariance, 0))*cmplx.Conj(turn) + complex(noise*noise*seconds*seconds/2, 0)
	h.velocityVariance += noise * noise * seconds
}

// correct moves the prediction towards a plot, and makes the hypothesis less likely the further it was off.
func (h *hypothesis) correct(plot complex128, plotVariance float64) {
	off := plot - h.position
	variance := h.positionVariance + plotVariance
	known := complex(plotVariance/variance, 0)

	// The small number keeps every hypothesis alive when a plot is far from all of them
	h.probability *= math.Exp(-square(off)/2/variance)/variance + 1e-12
	h.position += complex(h.positionVariance/variance, 0) * off
	h.velocity += cmplx.Conj(h.covariance) / complex(variance, 0) * off
	h.velocityVariance -= square(h.covariance) / variance
	h.covariance *= known
	h.positionVariance *= real(known)
}

func square(vector complex128) float64 { return real(vector)*real(vector) + imag(vector)*imag(vector) }

func (f *filter) motion() Motion {
	var position, velocity complex128

	for _, h := range f.hypotheses {
		position += complex(h.probability, 0) * h.position
		velocity += complex(h.probability, 0) * h.velocity
	}

	return Motion{
		Latitude:  f.last.Latitude + real(position)/metersPerDegree,
		Longitude: f.last.Longitude + imag(position)/(metersPerDegree*math.Cos(f.last.Latitude*math.Pi/180)),
		Speed:     cmplx.Abs(velocity) / metersPerKnot,
		Heading:   math.Mod(cmplx.Phase(velocity)*180/math.Pi+360, 360),
	}
}
