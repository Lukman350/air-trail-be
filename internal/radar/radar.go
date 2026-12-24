// Package radar estimates how aircraft move from radar plots. Many radars send no speed or
// heading, and a plot can be hundreds of metres off.
package radar

import (
	"math"
	"sync"
	"time"
)

const (
	minPlots = 3
	minSpan  = 10 * time.Second
	// Plots further back are only of use to Smooth, which looks 2 minutes back at most.
	plotMemory = 3 * time.Minute
	maxPlotAge = 90 * time.Second
	// Plots that Smooth wants around a moment, to average their errors
	smoothPlots = 7
	// and the least it can do with
	minSmoothPlots = 5
	// Faster than any airliner with a jet stream behind it, in knots, plus metres a plot may be off
	maxSpeed = 1000
	maxJump  = 3000

	metersPerDegree = 111_195
	metersPerKnot   = 0.514444 // per second
)

// How far to both sides Smooth looks for plots. Longer cuts the corners of turns, shorter leaves too few from
// slow radars.
var smoothWindows = []time.Duration{30 * time.Second, 45 * time.Second, 70 * time.Second}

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

	for i, window := range smoothWindows {
		var around []Plot
		for _, plot := range plots {
			if plot.Time.Sub(at).Abs() < window {
				around = append(around, plot)
			}
		}

		if len(around) >= smoothPlots || i == len(smoothWindows)-1 && len(around) >= minSmoothPlots {
			return smooth(around, at, window)
		}
	}

	return Motion{}, false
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
		weight := math.Pow(1-math.Pow(math.Abs(moment), 3), 3)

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
