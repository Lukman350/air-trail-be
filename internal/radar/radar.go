// Package radar estimates how aircraft move from radar plots. Many radars send no speed or
// heading, and a plot can be hundreds of metres off.
package radar

import (
	"math"
	"math/cmplx"
	"sync"
	"time"
)

const (
	minPlots = 3
	minSpan  = 10 * time.Second
	// Plots further back are only of use to Smooth: for a moment 3 minutes ago it looks 3 more minutes back.
	plotMemory = 6*time.Minute + 30*time.Second
	maxPlotAge = 90 * time.Second
	// Plots that Smooth wants around a moment, to average their errors
	smoothPlots = 7
	// and the least it can do with
	minSmoothPlots = 5
	// Metres that plots must be off the line, or a parabola through fewer plots is as good
	minLineError = 100
	// and how much more than their own scatter that may be. More means the aircraft turned.
	maxLineError = 1.5
	// Faster than any airliner with a jet stream behind it, in knots, plus metres a plot may be off
	maxSpeed = 1000
	maxJump  = 3000

	metersPerDegree = 111_195
	metersPerKnot   = 0.514444 // per second
)

// How far to both sides Smooth looks for plots. Longer cuts the corners of turns, shorter leaves too few from
// slow radars.
var smoothWindows = []time.Duration{30 * time.Second, 45 * time.Second, 70 * time.Second}

// The same for straight flight, longest first. Radars far away send a plot every 20 s that is up to 2.5 km off
// (Palembang, 2026-12-24), so in 70 s there are too few to average.
var lineWindows = []time.Duration{180 * time.Second, 150 * time.Second, 120 * time.Second, 90 * time.Second}

type Plot struct {
	Time      time.Time
	Latitude  float64
	Longitude float64
}

// Motion is an estimated position, speed in knots and heading in degrees.
type Motion struct {
	Latitude  float64
	Longitude float64
	Speed     float64
	Heading   float64
}

type key struct{ radar, address string }

// Tracker remembers the recent plots of each aircraft, per radar because each has its own error.
type Tracker struct {
	lock      sync.Mutex
	plots     map[key][]Plot
	filters   map[key]*filter
	cleanedAt time.Time
}

func NewTracker() *Tracker {
	return &Tracker{plots: make(map[key][]Plot), filters: make(map[key]*filter)}
}

// Add returns the motion at the time of the plot. It is false for a repeated plot, and until there are enough plots.
func (t *Tracker) Add(radar, address string, plot Plot) (Motion, bool) {
	t.lock.Lock()
	defer t.lock.Unlock()

	t.clean(plot.Time)

	id := key{radar, address}
	plots := t.plots[id]

	// Some radars arrive twice, milliseconds apart
	if len(plots) > 0 && plot.Time.Sub(plots[len(plots)-1].Time) < time.Second {
		return Motion{}, false
	}

	// A radar sometimes places an aircraft hundreds of km away (BLI and MAS853, 2026-12-09). Starting
	// over from such a plot keeps it out of every line: alone it is too few plots, and so are the next ones.
	// After a long silence nothing is known either.
	if last := len(plots) - 1; last >= 0 && (jumped(plots[last], plot) || plot.Time.Sub(plots[last].Time) > maxPlotAge) {
		plots = nil
	}

	if len(plots) == 0 {
		t.filters[id] = newFilter(plot)
	} else {
		t.filters[id].add(plot)
	}

	plots = append(plots, plot)

	for plot.Time.Sub(plots[0].Time) > plotMemory {
		plots = plots[1:]
	}

	t.plots[id] = plots

	if len(plots) < minPlots || plot.Time.Sub(plots[0].Time) < minSpan {
		return Motion{}, false
	}

	return t.filters[id].motion(), true
}

// Smooth returns the motion at an earlier moment, from the plots before and after it. That is closer than Add
// can know at the time, most of all in turns. It is false without enough plots around the moment.
func (t *Tracker) Smooth(radar, address string, at time.Time) (Motion, bool) {
	t.lock.Lock()
	defer t.lock.Unlock()

	plots := t.plots[key{radar, address}]

	for _, window := range lineWindows {
		if motion, ok := line(plotsAround(plots, at, window), at, window); ok {
			return motion, true
		}
	}

	for i, window := range smoothWindows {
		around := plotsAround(plots, at, window)

		if len(around) >= smoothPlots || i == len(smoothWindows)-1 && len(around) >= minSmoothPlots {
			return smooth(around, at, window)
		}
	}

	return Motion{}, false
}

func plotsAround(plots []Plot, at time.Time, window time.Duration) []Plot {
	var around []Plot
	for _, plot := range plots {
		if plot.Time.Sub(at).Abs() < window {
			around = append(around, plot)
		}
	}

	return around
}

// weightAt makes plots count less the further they are from the middle of a window, which reaches from -1 to 1.
func weightAt(moment float64) float64 {
	return math.Pow(1-math.Pow(math.Abs(moment), 3), 3)
}

// line fits a straight line through noisy plots. It is false when they do not lie around one: when they are further
// off than they scatter from one plot to the next, the aircraft turned. As in filter, north is real and east imaginary.
func line(plots []Plot, at time.Time, window time.Duration) (Motion, bool) {
	if len(plots) < minSmoothPlots {
		return Motion{}, false
	}

	origin := plots[0]
	metersPerLongitude := metersPerDegree * math.Cos(origin.Latitude*math.Pi/180)
	moments, places := make([]float64, len(plots)), make([]complex128, len(plots))

	// Weighted sums of time^n, and of the place times time^n
	var times [3]float64
	var sums [2]complex128

	for i, plot := range plots {
		moment := float64(plot.Time.Sub(at)) / float64(window)
		place := complex((plot.Latitude-origin.Latitude)*metersPerDegree, (plot.Longitude-origin.Longitude)*metersPerLongitude)
		moments[i], places[i] = moment, place

		weight := weightAt(moment)
		for n := range times {
			times[n] += weight
			if n < len(sums) {
				sums[n] += complex(weight, 0) * place
			}
			weight *= moment
		}
	}

	determinant := times[0]*times[2] - times[1]*times[1]
	if determinant < 1e-6 {
		return Motion{}, false
	}

	position := (complex(times[2], 0)*sums[0] - complex(times[1], 0)*sums[1]) / complex(determinant, 0)
	velocity := (complex(times[0], 0)*sums[1] - complex(times[1], 0)*sums[0]) / complex(determinant, 0)

	// Mean squares, per direction: off the line, and of each plot off the line between its neighbours
	var missed, scatter float64

	for i, place := range places {
		missed += weightAt(moments[i]) * square(place-position-complex(moments[i], 0)*velocity) / 2

		if i > 0 && i < len(places)-1 {
			part := (moments[i] - moments[i-1]) / (moments[i+1] - moments[i-1])
			between := places[i-1] + complex(part, 0)*(places[i+1]-places[i-1])
			scatter += square(place-between) / 2 / (1 + part*part + (1-part)*(1-part))
		}
	}

	count := float64(len(plots))
	missed = math.Sqrt(missed / times[0] * count / (count - 2))
	scatter = math.Sqrt(scatter / (count - 2))

	if missed < minLineError || missed > maxLineError*scatter {
		return Motion{}, false
	}

	return Motion{
		Latitude:  origin.Latitude + real(position)/metersPerDegree,
		Longitude: origin.Longitude + imag(position)/metersPerLongitude,
		Speed:     cmplx.Abs(velocity) / window.Seconds() / metersPerKnot,
		Heading:   math.Mod(cmplx.Phase(velocity)*180/math.Pi+360, 360),
	}, true
}

// smooth fits a parabola in which plots count less the further they are from the moment, so one plot more or
// less at the ends does not shift it (LOESS).
func smooth(plots []Plot, at time.Time, window time.Duration) (Motion, bool) {
	origin := plots[0]
	metersPerLongitude := metersPerDegree * math.Cos(origin.Latitude*math.Pi/180)

	// Weighted sums of time^n, and of metres from the origin times time^n. Times are parts of the window.
	var times [5]float64
	var east, north [3]float64

	for _, plot := range plots {
		moment := float64(plot.Time.Sub(at)) / float64(window)
		weight := weightAt(moment)

		for n := range times {
			times[n] += weight
			if n < len(east) {
				east[n] += weight * (plot.Longitude - origin.Longitude) * metersPerLongitude
				north[n] += weight * (plot.Latitude - origin.Latitude) * metersPerDegree
			}
			weight *= moment
		}
	}

	// Cramer's rule for position + speed·t + bend·t²; only the first two matter, at t = 0
	a, b, c := times[2]*times[4]-times[3]*times[3], times[2]*times[3]-times[1]*times[4], times[1]*times[3]-times[2]*times[2]
	d, e := times[0]*times[4]-times[2]*times[2], times[1]*times[2]-times[0]*times[3]
	determinant := times[0]*a + times[1]*b + times[2]*c

	if determinant < 1e-6 {
		return Motion{}, false
	}

	solve := func(sums [3]float64) (position, speed float64) {
		return (a*sums[0] + b*sums[1] + c*sums[2]) / determinant, (b*sums[0] + d*sums[1] + e*sums[2]) / determinant
	}
	x, speedEast := solve(east)
	y, speedNorth := solve(north)

	return Motion{
		Latitude:  origin.Latitude + y/metersPerDegree,
		Longitude: origin.Longitude + x/metersPerLongitude,
		Speed:     math.Hypot(speedEast, speedNorth) / window.Seconds() / metersPerKnot,
		Heading:   math.Mod(math.Atan2(speedEast, speedNorth)*180/math.Pi+360, 360),
	}, true
}

// jumped tells whether reaching the plot would need more than maxSpeed, beyond a few km of radar error.
func jumped(from, to Plot) bool {
	east := (to.Longitude - from.Longitude) * metersPerDegree * math.Cos(to.Latitude*math.Pi/180)
	north := (to.Latitude - from.Latitude) * metersPerDegree

	return math.Hypot(east, north) > maxJump+maxSpeed*metersPerKnot*to.Time.Sub(from.Time).Seconds()
}

// clean forgets aircraft that are gone, once a minute.
func (t *Tracker) clean(now time.Time) {
	if now.Sub(t.cleanedAt) < time.Minute {
		return
	}

	t.cleanedAt = now

	for id, plots := range t.plots {
		if now.Sub(plots[len(plots)-1].Time) > maxPlotAge {
			delete(t.plots, id)
			delete(t.filters, id)
		}
	}
}
