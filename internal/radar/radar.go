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
	// Slow radars need older plots to have this many, or the heading swings.
	goodPlots = 5
	minSpan   = 10 * time.Second
	// A line through the plots of this long. Longer is smoother, but lags behind in turns.
	window     = 25 * time.Second
	maxPlotAge = 90 * time.Second

	metersPerDegree = 111_195
	metersPerKnot   = 0.514444 // per second
)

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
	cleanedAt time.Time
}

func NewTracker() *Tracker {
	return &Tracker{plots: make(map[key][]Plot)}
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

	plots = append(plots, plot)

	for age := plot.Time.Sub(plots[0].Time); age > maxPlotAge || (age > window && len(plots) > goodPlots); age = plot.Time.Sub(plots[0].Time) {
		plots = plots[1:]
	}

	t.plots[id] = plots

	if len(plots) < minPlots || plot.Time.Sub(plots[0].Time) < minSpan {
		return Motion{}, false
	}

	return fit(plots), true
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
		}
	}
}

// fit draws the best straight line through the plots (least squares).
func fit(plots []Plot) Motion {
	last := plots[len(plots)-1]
	metersPerLongitude := metersPerDegree * math.Cos(last.Latitude*math.Pi/180)
	count := float64(len(plots))

	var meanTime, meanEast, meanNorth float64

	// Seconds and metres from the last plot
	relative := func(plot Plot) (seconds, east, north float64) {
		return plot.Time.Sub(last.Time).Seconds(),
			(plot.Longitude - last.Longitude) * metersPerLongitude,
			(plot.Latitude - last.Latitude) * metersPerDegree
	}

	for _, plot := range plots {
		seconds, east, north := relative(plot)
		meanTime += seconds / count
		meanEast += east / count
		meanNorth += north / count
	}

	var spread, speedEast, speedNorth float64

	for _, plot := range plots {
		seconds, east, north := relative(plot)
		spread += (seconds - meanTime) * (seconds - meanTime)
		speedEast += (seconds - meanTime) * (east - meanEast)
		speedNorth += (seconds - meanTime) * (north - meanNorth)
	}

	speedEast /= spread
	speedNorth /= spread

	return Motion{
		Latitude:  last.Latitude + (meanNorth-speedNorth*meanTime)/metersPerDegree,
		Longitude: last.Longitude + (meanEast-speedEast*meanTime)/metersPerLongitude,
		Speed:     math.Hypot(speedEast, speedNorth) / metersPerKnot,
		Heading:   math.Mod(math.Atan2(speedEast, speedNorth)*180/math.Pi+360, 360),
	}
}
