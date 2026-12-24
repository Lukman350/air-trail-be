package radar

import (
	"math"
	"testing"
	"time"
)

func TestCalibrationLearnsHowARadarErrs(t *testing.T) {
	c := NewCalibration()
	c.radars["NEW"] = &bias{latitude: 0, longitude: 110}

	// An aircraft that flies a circle around the radar, 200 km away, at 450 kt
	const radius = 200_000.0 / metersPerDegree
	fly := func(seconds float64) (latitude, longitude, heading float64) {
		angle := seconds * 450 * metersPerKnot / 200_000
		return radius * math.Cos(angle), 110 + radius*math.Sin(angle), angle*180/math.Pi + 90
	}
	// The radar's antenna points 1 degree too far clockwise: 3.5 km there
	see := func(seconds float64) Plot {
		latitude, longitude, _ := fly(seconds + 200_000.0/450/metersPerKnot*math.Pi/180)
		return Plot{Time: start.Add(time.Duration(seconds) * time.Second), Latitude: latitude, Longitude: longitude}
	}
	missed := func(seconds float64) float64 {
		latitude, longitude, _ := fly(seconds)
		plot := c.Correct("NEW", "only radar", see(seconds), 0)
		return math.Hypot(plot.Latitude-latitude, plot.Longitude-longitude) * metersPerDegree
	}

	if off := missed(0); off < 3000 {
		t.Fatalf("%.0f m off before it learned anything", off)
	}

	for seconds := 0.0; seconds < 3600; seconds += 10 {
		latitude, longitude, heading := fly(seconds)
		c.See("ADS-B", Plot{Time: start.Add(time.Duration(seconds) * time.Second), Latitude: latitude, Longitude: longitude}, 450, heading)
		c.Correct("NEW", "ADS-B", see(seconds), 0)
	}

	if off := missed(3660); off > 600 {
		t.Errorf("still %.0f m off after an hour", off)
	}
}

func TestCalibrationMeasuresOverTheGround(t *testing.T) {
	c := NewCalibration()
	c.radars["NEW"] = &bias{latitude: 0, longitude: 110}

	// 16 km east and 12 km up is 20 km from the radar
	plot := c.Correct("NEW", "1", Plot{Time: start, Longitude: 110 + 20_000.0/metersPerDegree}, 12_000)

	if off := (plot.Longitude-110)*metersPerDegree - 16_000; math.Abs(off) > 1 {
		t.Errorf("%.0f m off", off)
	}
	if plot := c.Correct("NEW", "1", Plot{Time: start, Longitude: 110.01}, 12_000); math.IsNaN(plot.Longitude) || math.IsNaN(plot.Error) {
		t.Errorf("right above the radar: %+v", plot)
	}
}

func TestCalibrationLeavesOutOtherAircraft(t *testing.T) {
	c := NewCalibration()
	before := c.radars["PLB2"].errors

	// 60 km from where ADS-B sees it
	for seconds := range 600 {
		at := start.Add(time.Duration(seconds) * time.Second)
		c.See("1", Plot{Time: at, Latitude: -1, Longitude: 105}, 0, 0)
		c.Correct("PLB2", "1", Plot{Time: at, Latitude: -1.5, Longitude: 105}, 0)
	}

	for i, value := range c.radars["PLB2"].errors {
		if math.Abs(value-before[i]) > 1e-6 {
			t.Errorf("error %d went from %f to %f", i, before[i], value)
		}
	}
	if plot := c.Correct("unknown", "1", westbound(0), 0); plot.Latitude != westbound(0).Latitude || plot.Error != unknownError {
		t.Errorf("got %+v from a radar that is not in the file", plot)
	}
}
