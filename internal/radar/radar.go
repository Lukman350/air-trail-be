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
	// The line's heading is that of the plots' mean time, in a turn often 10 s or more behind. A parabola
	// tells how much it turned since. Correcting this many seconds of it, rather than all, keeps the heading
	// steady on straight flights (measured on recorded plots, 2026-12-09).
	turnLag = 10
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

	// A radar sometimes places an aircraft hundreds of km away (BLI and MAS853, 2026-12-09). Starting
	// over from such a plot keeps it out of every line: alone it is too few plots, and so are the next ones.
	if len(plots) > 0 && jumped(plots[len(plots)-1], plot) {
		plots = nil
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
		Heading:   math.Mod(math.Atan2(speedEast, speedNorth)*180/math.Pi+confirmedTurn(plots)+720, 360),
	}
}

// confirmedTurn is the smallest turn of the parabolas through the plots without the last none, one
// and two plots, and 0 when they disagree. A parabola's end follows one plot that is off, and on its
// own swung a landing's heading 40° (J992G, 2026-12-09).
func confirmedTurn(plots []Plot) float64 {
	smallest := 0.0

	for drop := range 3 {
		// Three plots always fit a parabola exactly, so it needs more
		if len(plots)-drop <= minPlots {
			return 0
		}

		turn := parabolaTurn(plots[:len(plots)-drop])

		if drop > 0 && turn*smallest <= 0 {
			return 0
		}

		if drop == 0 || math.Abs(turn) < math.Abs(smallest) {
			smallest = turn
		}
	}

	return smallest
}

// parabolaTurn fits east and north as a + bt + ct² (least squares), and returns the degrees
// turned in the turnLag seconds before the last plot.
func parabolaTurn(plots []Plot) float64 {
	last := plots[len(plots)-1]
	metersPerLongitude := metersPerDegree * math.Cos(last.Latitude*math.Pi/180)
	// Sums of time to the power 0 to 4, and of east and north times time to the power 0 to 2
	var powers [5]float64
	var eastPowers, northPowers [3]float64

	for _, plot := range plots {
		seconds := plot.Time.Sub(last.Time).Seconds()
		east := (plot.Longitude - last.Longitude) * metersPerLongitude
		north := (plot.Latitude - last.Latitude) * metersPerDegree
		power := 1.0

		for k := range powers {
			powers[k] += power
			if k < 3 {
				eastPowers[k] += east * power
				northPowers[k] += north * power
			}
			power *= seconds
		}
	}

	det := func(m [3][3]float64) float64 {
		return m[0][0]*(m[1][1]*m[2][2]-m[1][2]*m[2][1]) - m[0][1]*(m[1][0]*m[2][2]-m[1][2]*m[2][0]) + m[0][2]*(m[1][0]*m[2][1]-m[1][1]*m[2][0])
	}
	matrix := [3][3]float64{{powers[0], powers[1], powers[2]}, {powers[1], powers[2], powers[3]}, {powers[2], powers[3], powers[4]}}
	whole := det(matrix)

	if math.Abs(whole) < 1e-9 {
		return 0
	}

	// Cramer's rule for b and c, so the speed at time t is b + 2ct
	solve := func(sums [3]float64) (b, c float64) {
		withB, withC := matrix, matrix
		for row := range 3 {
			withB[row][1], withC[row][2] = sums[row], sums[row]
		}
		return det(withB) / whole, det(withC) / whole
	}

	eastB, eastC := solve(eastPowers)
	northB, northC := solve(northPowers)
	now := math.Atan2(eastB, northB)
	before := math.Atan2(eastB-2*eastC*turnLag, northB-2*northC*turnLag)

	return math.Remainder(now-before, 2*math.Pi) * 180 / math.Pi
}
