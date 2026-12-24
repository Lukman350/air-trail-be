package radar

import (
	_ "embed"
	"encoding/csv"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Radars err in a fixed way: the antenna points a little beside north, more in some directions than in others, and
// plots arrive late. That puts aircraft up to 7 km off, but it hardly changes, so it can be learned next to ADS-B
// (2026-12-24). Of radars not in the file nothing is corrected.
//
// Columns: radar, latitude, longitude, degrees that plots scatter, and the errors as in bias.errors.
//
//go:embed radars.csv
var radarsCSV string

const (
	errorTerms = 10
	// An ADS-B position is foretold in a straight line for at most this long
	maxReferenceAge = 10 * time.Second
	// Metres. Further off is a plot of something else.
	maxMeasuredError = 15_000
	// Metres a plot is usually off after correction. Much more counts less, because the aircraft may have turned.
	usualError = 400
	// What is left after correction: metres, and degrees
	nearError    = 50
	unknownError = 1500
	maxStretch   = 10.0
	// Metres in a degree at 100 km. Nearby, the direction says nothing.
	minScatterArc = 1750
	maxScatter    = 1
	// The scatter in the file counts as this many plots
	scatterPlots = 50
	// Plots of one flight have nearly the same error, so they count as this many times fewer
	alike = 20
	// How long it remembers, and how often it computes the errors again
	learningTime     = 3 * time.Hour
	learningInterval = time.Minute
)

// How far the errors may be from those in the file, in their units. More takes more evidence.
var errorSpread = [errorTerms]float64{0.5, 0.35, 0.35, 0.15, 0.15, 300, 0.3, 300, 300, 1}

type vector [errorTerms]float64

// bias is what is known about the errors of one radar.
type bias struct {
	latitude, longitude float64
	// Degrees clockwise: fixed, by sine and cosine of the direction, and of twice the direction. Metres and percent
	// too far. Metres east and north. Seconds late.
	initial, errors vector
	// Degrees that plots are still off after correction: as in the file, and sums to measure it
	scatter, scatterSum, scatterCount float64
	// Weighted sums of what was measured, for least squares
	squares [errorTerms]vector
	sums    vector
}

type reference struct {
	plot Plot
	// Metres a second
	east, north float64
}

// Calibration corrects the plots of each radar, and keeps learning how it errs from aircraft that also send ADS-B.
type Calibration struct {
	lock       sync.Mutex
	radars     map[string]*bias
	references map[string]reference
	learnedAt  time.Time
}

func NewCalibration() *Calibration {
	rows, err := csv.NewReader(strings.NewReader(radarsCSV)).ReadAll()
	if err != nil {
		panic(err) // embedded, so the tests catch it
	}

	c := &Calibration{radars: make(map[string]*bias), references: make(map[string]reference)}

	for _, row := range rows {
		var values [errorTerms + 3]float64
		for i := range values {
			if values[i], err = strconv.ParseFloat(row[i+1], 64); err != nil {
				panic(err)
			}
		}

		b := &bias{latitude: values[0], longitude: values[1], initial: vector(values[3:]), scatter: values[2]}
		b.errors = b.initial
		c.radars[row[0]] = b
	}

	return c
}

// See remembers where ADS-B has an aircraft. Speed is in knots.
func (c *Calibration) See(address string, plot Plot, speed, heading float64) {
	sin, cos := math.Sincos(heading * math.Pi / 180)
	speed *= metersPerKnot

	c.lock.Lock()
	defer c.lock.Unlock()

	c.references[address] = reference{plot, speed * sin, speed * cos}
}

// Correct returns where and when an aircraft really was when a radar saw it. Height is in metres.
func (c *Calibration) Correct(radar, address string, plot Plot, height float64) Plot {
	c.lock.Lock()
	defer c.lock.Unlock()

	c.learn(plot.Time)

	b := c.radars[radar]
	if b == nil {
		plot.Error = unknownError
		return plot
	}

	plot, stretch := b.toGround(plot, height)
	metersPerLongitude := metersPerDegree * math.Cos(plot.Latitude*math.Pi/180)
	east, north := b.terms(plot)
	// The first term is a degree
	plot.Error = nearError*stretch + b.usualScatter()*math.Hypot(east[0], north[0])

	if known, ok := c.references[address]; ok {
		seconds := plot.Time.Sub(known.plot.Time).Seconds()
		offEast := (plot.Longitude-known.plot.Longitude)*metersPerLongitude - seconds*known.east
		offNorth := (plot.Latitude-known.plot.Latitude)*metersPerDegree - seconds*known.north

		if math.Abs(seconds) <= maxReferenceAge.Seconds() && math.Hypot(offEast, offNorth) <= maxMeasuredError {
			east[errorTerms-1], north[errorTerms-1] = -known.east, -known.north
			b.measure(east, north, offEast, offNorth)
			east[errorTerms-1], north[errorTerms-1] = 0, 0
		}
	}

	plot.Longitude -= b.errors.times(east) / metersPerLongitude
	plot.Latitude -= b.errors.times(north) / metersPerDegree
	plot.Time = plot.Time.Add(-time.Duration(b.errors[errorTerms-1] * float64(time.Second)))

	return plot
}

func (v vector) times(other vector) float64 {
	var sum float64
	for i := range v {
		sum += v[i] * other[i]
	}
	return sum
}

// toGround moves a plot closer to its radar. A radar measures the distance in a straight line up to the aircraft, and
// upstream takes that as the distance over the ground: at 40,000 ft and 18 km away, that puts it 4 km too far out.
// Stretch is how much an error of the distance grows by this.
func (b *bias) toGround(plot Plot, height float64) (moved Plot, stretch float64) {
	metersPerLongitude := metersPerDegree * math.Cos(b.latitude*math.Pi/180)
	x, y := (plot.Longitude-b.longitude)*metersPerLongitude, (plot.Latitude-b.latitude)*metersPerDegree
	distance := math.Hypot(x, y)
	// Right above the radar, the distance says nothing
	part := math.Sqrt(math.Max(1-height*height/distance/distance, 1/maxStretch/maxStretch))

	plot.Longitude = b.longitude + x*part/metersPerLongitude
	plot.Latitude = b.latitude + y*part/metersPerDegree

	return plot, 1 / part
}

// terms returns how many metres east and north each error moves a plot, per unit. The last, the delay, needs the speed.
func (b *bias) terms(plot Plot) (east, north vector) {
	x := (plot.Longitude - b.longitude) * metersPerDegree * math.Cos(b.latitude*math.Pi/180)
	y := (plot.Latitude - b.latitude) * metersPerDegree
	distance := math.Max(math.Hypot(x, y), 1)
	sin, cos := x/distance, y/distance
	arc := distance * math.Pi / 180

	for i, part := range [5]float64{1, sin, cos, 2 * sin * cos, cos*cos - sin*sin} {
		east[i], north[i] = arc*part*cos, -arc*part*sin
	}
	for i, part := range [2]float64{1, distance / 100} {
		east[5+i], north[5+i] = part*sin, part*cos
	}
	east[7], north[8] = 1, 1

	return east, north
}

func (b *bias) usualScatter() float64 {
	return (b.scatter*scatterPlots + b.scatterSum) / (scatterPlots + b.scatterCount)
}

func (b *bias) measure(east, north vector, offEast, offNorth float64) {
	missed := math.Hypot(offEast-b.errors.times(east), offNorth-b.errors.times(north))
	weight := 1 / (1 + missed*missed/usualError/usualError) / (usualError * usualError * alike)

	// Of a normal error, the mean distance is 1.25 times the error in one direction
	if arc := math.Hypot(east[0], north[0]); arc > minScatterArc {
		b.scatterSum += math.Min(missed/arc/1.25, maxScatter) / alike
		b.scatterCount += 1.0 / alike
	}

	for i := range b.squares {
		for j := range b.squares[i] {
			b.squares[i][j] += weight * (east[i]*east[j] + north[i]*north[j])
		}
		b.sums[i] += weight * (east[i]*offEast + north[i]*offNorth)
	}
}

// learn computes the errors that fit best to what was measured, and slowly forgets that.
func (c *Calibration) learn(now time.Time) {
	passed := now.Sub(c.learnedAt)
	if passed < learningInterval {
		return
	}

	c.learnedAt = now

	for address, known := range c.references {
		if now.Sub(known.plot.Time) > learningInterval {
			delete(c.references, address)
		}
	}

	kept := math.Exp(-passed.Seconds() / learningTime.Seconds())

	for _, b := range c.radars {
		equations, right := b.squares, b.sums
		for i, spread := range errorSpread {
			equations[i][i] += 1 / spread / spread
			right[i] += b.initial[i] / spread / spread
		}
		b.errors = solve(equations, right)

		for i := range b.squares {
			for j := range b.squares[i] {
				b.squares[i][j] *= kept
			}
			b.sums[i] *= kept
		}
		b.scatterSum *= kept
		b.scatterCount *= kept
	}
}

// solve returns x for which equations·x is right (Gauss-Jordan). The equations are positive definite, so it needs no pivots.
func solve(equations [errorTerms]vector, right vector) vector {
	for i := range equations {
		for row := range equations {
			if row == i {
				continue
			}
			factor := equations[row][i] / equations[i][i]
			for column := i; column < errorTerms; column++ {
				equations[row][column] -= factor * equations[i][column]
			}
			right[row] -= factor * right[i]
		}
	}
	for i := range right {
		right[i] /= equations[i][i]
	}

	return right
}
