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
	// In a turn, a parabola through the plots of this long. Longer is smoother, but follows the turn later.
	window = 30 * time.Second
	// Plots further apart are too few to tell a turn from noise: Makassar sends one every 20 s.
	maxTurnWindow = 40 * time.Second
	// Degrees. When a radar's own heading changes less, the aircraft flies straight, however its plots weave
	// (CEO99 near Kendari, 2026-12-11).
	steadyHeading = 3
	maxPlotAge    = 90 * time.Second
	// Plots that Smooth wants around a moment, to average their errors
	smoothPlots = 7
	// As long as the aircraft flies straight. Far from a radar each plot is a km or more off, 20 s apart.
	straightWindow = 3 * time.Minute
	// How much better than a line a parabola must fit before it is a turn (the F of an F-test). Measured on
	// 22,000 plots next to ADS-B, 2026-12-11: less bends straight flights, more is late in turns.
	turnEvidence = 8
	// The same for only the newest plots, in which noise looks like a turn more often
	newTurnEvidence = 15
	// Metres. Plots are rounded to 11 m, so a smaller error says nothing.
	minPlotError = 15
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
	// Heading is the radar's own, nil when it sends none.
	Heading *float32
}

// Motion is an estimated position, speed in knots and heading in degrees.
type Motion struct {
	Latitude  float64
	Longitude float64
	Speed     float64
	Heading   float64
	// Turning means the plots follow a curve.
	Turning bool
	// bend is how the curve turns: positive to the right, negative to the left.
	bend float64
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

	// A radar sometimes places an aircraft hundreds of km away (BLI and MAS853, 2026-12-09). Starting
	// over from such a plot keeps it out of every line: alone it is too few plots, and so are the next ones.
	if len(plots) > 0 && jumped(plots[len(plots)-1], plot) {
		plots = nil
	}

	plots = append(plots, plot)

	for plot.Time.Sub(plots[0].Time) > straightWindow {
		plots = plots[1:]
	}

	t.plots[id] = plots

	if len(plots) < minPlots || plot.Time.Sub(plots[0].Time) < minSpan {
		return Motion{}, false
	}

	age := func(plots []Plot) time.Duration { return plot.Time.Sub(plots[0].Time) }

	// The start of a turn hardly shows among minutes of straight flight
	newest := newestOf(plots)
	canTurn := age(newest) <= maxTurnWindow && !steady(newest)
	_, curve, evidence := fit(newest)

	// One plot that is off bends the end of the curve. Without the radar's own heading to confirm the turn,
	// the plots before it must bend the same way.
	if canTurn && plot.Heading == nil {
		_, before, evidenceBefore := fit(newestOf(plots[:len(plots)-1]))
		canTurn = evidenceBefore > turnEvidence && before.bend*curve.bend > 0
	}
	if canTurn && evidence > newTurnEvidence {
		return curve, true
	}

	for {
		for len(plots) <= goodPlots && age(plots) > maxPlotAge {
			plots = plots[1:]
		}
		if len(plots) < minPlots {
			return Motion{}, false
		}

		line, curve, evidence := fit(plots)
		short := len(newestOf(plots)) == len(plots)

		if evidence <= turnEvidence || short && !canTurn {
			return line, true
		}
		if short {
			return curve, true
		}

		plots = plots[1:]
	}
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

		if len(around) >= smoothPlots || i == len(smoothWindows)-1 && len(around) >= goodPlots {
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

// newestOf returns the last plots, as many as show a turn best.
func newestOf(plots []Plot) []Plot {
	last := plots[len(plots)-1]
	for len(plots) > goodPlots && last.Time.Sub(plots[0].Time) > window {
		plots = plots[1:]
	}

	return plots
}

// steady tells whether the radar's own heading stayed the same over the plots. False when it sends none.
func steady(plots []Plot) bool {
	first, last := plots[0].Heading, plots[len(plots)-1].Heading

	return first != nil && last != nil && math.Abs(math.Remainder(float64(*last-*first), 360)) < steadyHeading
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
		}
	}
}

// fit draws the best straight line and the best parabola through the plots (least squares), and returns the
// motion at the last plot along each. The evidence tells how much better the parabola fits than noise would
// let it; it is 0 for fewer than goodPlots, which are too few to tell.
func fit(plots []Plot) (line, curve Motion, evidence float64) {
	last, count := plots[len(plots)-1], float64(len(plots))
	metersPerLongitude := metersPerDegree * math.Cos(last.Latitude*math.Pi/180)

	// Metres from the last plot
	relative := func(plot Plot) (east, north float64) {
		return (plot.Longitude - last.Longitude) * metersPerLongitude, (plot.Latitude - last.Latitude) * metersPerDegree
	}

	var meanTime, spread, skew float64

	for _, plot := range plots {
		meanTime += plot.Time.Sub(last.Time).Seconds() / count
	}

	// Seconds from the mean time
	when := func(plot Plot) float64 { return plot.Time.Sub(last.Time).Seconds() - meanTime }

	for _, plot := range plots {
		seconds := when(plot)
		spread += seconds * seconds
		skew += seconds * seconds * seconds
	}

	// The line is mean + speed·t. The parabola adds bend·shape(t), which is independent of the other two, so
	// each can be fitted on its own.
	shape := func(seconds float64) float64 { return seconds*seconds - skew/spread*seconds - spread/count }

	var shapeSpread float64
	var east, north struct{ mean, speed, bend float64 }

	for _, plot := range plots {
		seconds := when(plot)
		e, n := relative(plot)
		shapeSpread += shape(seconds) * shape(seconds)
		east.mean += e / count
		north.mean += n / count
		east.speed += e * seconds / spread
		north.speed += n * seconds / spread
		east.bend += e * shape(seconds)
		north.bend += n * shape(seconds)
	}

	now := when(last)
	speed := math.Hypot(east.speed, north.speed) / metersPerKnot
	motion := func(east, north, speedEast, speedNorth float64) Motion {
		return Motion{
			Latitude:  last.Latitude + north/metersPerDegree,
			Longitude: last.Longitude + east/metersPerLongitude,
			// The line's, also for the parabola: the speed at its end swings with every plot
			Speed:   speed,
			Heading: math.Mod(math.Atan2(speedEast, speedNorth)*180/math.Pi+360, 360),
		}
	}

	line = motion(east.mean+east.speed*now, north.mean+north.speed*now, east.speed, north.speed)

	if len(plots) < goodPlots {
		return line, line, 0
	}

	var lineError float64

	for _, plot := range plots {
		seconds := when(plot)
		e, n := relative(plot)
		lineError += math.Pow(e-east.mean-east.speed*seconds, 2) + math.Pow(n-north.mean-north.speed*seconds, 2)
	}

	gain := (east.bend*east.bend + north.bend*north.bend) / shapeSpread
	noise := math.Max(lineError-gain, 0)/(2*count-6) + minPlotError*minPlotError

	east.bend /= shapeSpread
	north.bend /= shapeSpread
	slope := 2*now - skew/spread

	curve = motion(
		east.mean+east.speed*now+east.bend*shape(now), north.mean+north.speed*now+north.bend*shape(now),
		east.speed+east.bend*slope, north.speed+north.bend*slope,
	)
	curve.Turning = true
	curve.bend = east.bend*north.speed - north.bend*east.speed

	return line, curve, gain / 2 / noise
}
