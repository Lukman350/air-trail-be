// Package radar estimates how aircraft move from radar plots. Many radars send no speed or
// heading, and a plot can be kilometres off.
package radar

import (
	"math"
	"sync"
	"time"
)

const (
	minPlots = 3
	minSpan  = 10 * time.Second
	// How far to both sides of a moment plots are of use
	reach = 3 * time.Minute
	// Smooth is asked for moments 3 minutes ago, and looks as far back from there
	plotMemory = 2*reach + 30*time.Second
	maxPlotAge = 90 * time.Second
	// What Smooth needs around a moment
	minSmoothPlots = 5
	// This many plots in a row far from the others, and the aircraft is there
	maxOutliers = 3
	// Faster than any airliner with a jet stream behind it, in knots, plus metres a plot may be off
	maxSpeed = 1000
	maxJump  = 3000

	metersPerDegree = 111_195
	metersPerKnot   = 0.514444 // per second
)

type Plot struct {
	Time      time.Time
	Latitude  float64
	Longitude float64
	// Metres it is usually off
	Error float64
}

// Motion is an estimated position, speed in knots and heading in degrees.
type Motion struct {
	Latitude  float64
	Longitude float64
	Speed     float64
	Heading   float64
}

// Tracker remembers the recent plots of each aircraft, of all radars together.
type Tracker struct {
	lock      sync.Mutex
	plots     map[string][]Plot
	outliers  map[string]int
	cleanedAt time.Time
}

func NewTracker() *Tracker {
	return &Tracker{plots: make(map[string][]Plot), outliers: make(map[string]int)}
}

// Add returns the motion at the time of the plot. It is false for a repeated plot, and until there are enough plots.
func (t *Tracker) Add(address string, plot Plot) (Motion, bool) {
	t.lock.Lock()
	defer t.lock.Unlock()

	t.clean(plot.Time)

	plots := t.plots[address]

	// Some radars arrive twice, milliseconds apart
	if len(plots) > 0 && plot.Time.Sub(plots[len(plots)-1].Time) < time.Second {
		return Motion{}, false
	}

	// After a long silence nothing is known
	if last := len(plots) - 1; last >= 0 && plot.Time.Sub(plots[last].Time) > maxPlotAge {
		plots = nil
	}

	// A radar sometimes places an aircraft hundreds of km away (BLI and MAS853, 2026-12-09)
	if last := len(plots) - 1; last >= 0 && jumped(plots[last], plot) {
		if t.outliers[address]++; t.outliers[address] < maxOutliers {
			return Motion{}, false
		}
		plots = nil
	}
	delete(t.outliers, address)

	plots = append(plots, plot)

	for plot.Time.Sub(plots[0].Time) > plotMemory {
		plots = plots[1:]
	}

	t.plots[address] = plots

	if len(plots) < minPlots || plot.Time.Sub(plots[0].Time) < minSpan {
		return Motion{}, false
	}

	return follow(plotsAround(plots, plot.Time), plot.Time), true
}

// Smooth returns the motion at an earlier moment, from the plots before and after it. That is closer than Add
// can know at the time, most of all in turns. It is false without enough plots around the moment.
func (t *Tracker) Smooth(address string, at time.Time) (Motion, bool) {
	t.lock.Lock()
	defer t.lock.Unlock()

	plots := t.plots[address]

	// Further on, it would be a guess
	if len(plots) == 0 || at.Before(plots[0].Time) || at.After(plots[len(plots)-1].Time) {
		return Motion{}, false
	}

	around := plotsAround(plots, at)
	if len(around) < minSmoothPlots {
		return Motion{}, false
	}

	return follow(around, at), true
}

func plotsAround(plots []Plot, at time.Time) []Plot {
	var around []Plot
	for _, plot := range plots {
		if plot.Time.Sub(at).Abs() < reach {
			around = append(around, plot)
		}
	}

	return around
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

	for address, plots := range t.plots {
		if now.Sub(plots[len(plots)-1].Time) > maxPlotAge {
			delete(t.plots, address)
			delete(t.outliers, address)
		}
	}
}
