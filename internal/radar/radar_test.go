package radar

import (
	"math"
	"testing"
	"time"
)

var start = time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)

// westbound flies 360 kt, or 0.1 degree a minute, along the equator. Plots are up to 0.001 degree (110 m) off.
func westbound(seconds int) Plot {
	return Plot{
		Time:      start.Add(time.Duration(seconds) * time.Second),
		Latitude:  0.001 * math.Sin(float64(seconds)),
		Longitude: 110 - float64(seconds)/600,
		Error:     100,
	}
}

func TestAddEstimatesMotion(t *testing.T) {
	for name, interval := range map[string]int{"fast radar": 4, "slow radar": 16} {
		tracker := NewTracker()
		var motion Motion
		var ok bool

		for seconds := 0; seconds <= 96; seconds += interval {
			motion, ok = tracker.Add("1", westbound(seconds))

			if enough := seconds >= 2*interval && seconds >= 10; ok != enough {
				t.Errorf("%s: at %d s got %v", name, seconds, ok)
			}
		}

		if math.Abs(motion.Speed-360) > 5 || math.Abs(motion.Heading-270) > 4 || math.Abs(motion.Longitude-109.84) > 0.001 || math.Abs(motion.Latitude) > 0.002 {
			t.Errorf("%s: got %+v", name, motion)
		}
	}
}

func TestAddSkipsRepeats(t *testing.T) {
	tracker := NewTracker()

	for seconds := 0; seconds <= 8; seconds += 4 {
		tracker.Add("1", westbound(seconds))
	}

	if _, ok := tracker.Add("1", westbound(8)); ok {
		t.Error("repeated plot accepted")
	}
	if _, ok := tracker.Add("2", westbound(12)); ok {
		t.Error("plots of another aircraft used")
	}
	if _, ok := tracker.Add("1", westbound(12)); !ok {
		t.Error("no motion after enough plots")
	}
}

func TestAddForgets(t *testing.T) {
	tracker := NewTracker()
	tracker.Add("1", westbound(0))
	tracker.Add("2", westbound(200))

	if len(tracker.plots) != 1 {
		t.Errorf("got %d aircraft", len(tracker.plots))
	}
}

func TestAddFollowsTurns(t *testing.T) {
	tracker := NewTracker()
	var motion Motion

	// 120 kt in a turn to the right of 3 degrees a second, from north. Plots every 4 s, up to 0.0005 degree (55 m) off.
	const radius = 120 * metersPerKnot / (3 * math.Pi / 180)
	for seconds := 0; seconds <= 40; seconds += 4 {
		angle := 3 * float64(seconds) * math.Pi / 180
		motion, _ = tracker.Add("1", Plot{
			Time:      start.Add(time.Duration(seconds) * time.Second),
			Latitude:  radius*math.Sin(angle)/metersPerDegree + 0.0005*math.Sin(float64(seconds)),
			Longitude: radius * (1 - math.Cos(angle)) / metersPerDegree,
			Error:     50,
		})
	}

	// The line through the last plots alone gives about 84 degrees, the heading of 12 s before
	if math.Abs(motion.Heading-120) > 25 {
		t.Errorf("got heading %.1f, want 120", motion.Heading)
	}
}

func TestAddIgnoresOnePlotOff(t *testing.T) {
	tracker := NewTracker()
	var motion Motion

	// A landing at 70 kt to the west, whose last plot is 200 m south, as radars near the ground send
	for seconds := 0; seconds <= 36; seconds += 4 {
		south := 0.0
		if seconds == 36 {
			south = 200
		}
		motion, _ = tracker.Add("1", Plot{
			Time:      start.Add(time.Duration(seconds) * time.Second),
			Latitude:  -south / metersPerDegree,
			Longitude: 110 - float64(seconds)*70*metersPerKnot/metersPerDegree,
			Error:     100,
		})
	}

	if math.Abs(motion.Heading-270) > 15 {
		t.Errorf("got heading %.1f, want 270", motion.Heading)
	}
}

func TestAddSkipsPlotsFarAway(t *testing.T) {
	tracker := NewTracker()

	for seconds := 0; seconds <= 40; seconds += 4 {
		tracker.Add("1", westbound(seconds))
	}

	// 700 km away, as BLI once placed an aircraft, then back where it flies
	far := westbound(44)
	far.Longitude -= 6.3
	if _, ok := tracker.Add("1", far); ok {
		t.Error("motion from a plot 700 km away")
	}

	if motion, ok := tracker.Add("1", westbound(48)); !ok || math.Abs(motion.Speed-360) > 20 {
		t.Errorf("after one stray plot: got %+v, %v", motion, ok)
	}

	// When it stays there, that is where it is, and what was known before is of no use
	for i := range 6 {
		far = westbound(52 + 4*i)
		far.Longitude -= 6.3
		motion, ok := tracker.Add("1", far)

		if ok != (i == 5) || ok && math.Abs(motion.Speed-360) > 30 {
			t.Errorf("plot %d after the jump: got %+v, %v", i, motion, ok)
		}
	}
}

func TestAddSmoothsFarRadar(t *testing.T) {
	tracker := NewTracker()

	// CEO99 flew straight at 372 kt while Makassar sent a plot every 20 s, up to 1.2 km aside (2026-12-11)
	for i, aside := range []float64{0, 500, -400, 700, -900, -1200, -300, 600, 1200, 900} {
		motion, ok := tracker.Add("1", Plot{
			Time:      start.Add(time.Duration(20*i) * time.Second),
			Latitude:  aside / metersPerDegree,
			Longitude: 117 - float64(20*i)*372*metersPerKnot/metersPerDegree,
			Error:     800,
		})

		// The last 5 plots alone swing it by 9 degrees
		if i >= 6 && (!ok || math.Abs(motion.Heading-270) > 5) {
			t.Errorf("plot %d: got heading %.1f, want 270", i, motion.Heading)
		}
	}
}

func TestAddFollowsHolding(t *testing.T) {
	tracker := NewTracker()

	// MXD807 held at 290 kt near Karimun, 3 degrees a second to the right after two minutes straight to the
	// north (2026-12-11). Plots every 4 s, up to 60 m off.
	const speed, rate = 290 * metersPerKnot, 3 * math.Pi / 180
	const radius = speed / rate

	for seconds := 0; seconds <= 220; seconds += 4 {
		angle := math.Max(0, float64(seconds-120)) * rate
		north := math.Min(float64(seconds), 120)*speed + radius*math.Sin(angle)
		east := radius * (1 - math.Cos(angle))

		motion, _ := tracker.Add("1", Plot{
			Time:      start.Add(time.Duration(seconds) * time.Second),
			Latitude:  (north + 60*math.Sin(float64(seconds))) / metersPerDegree,
			Longitude: 103 + (east+60*math.Cos(2*float64(seconds)))/metersPerDegree,
			Error:     60,
		})

		// The turn shows after a few plots, and one or two plots late
		if seconds < 140 {
			continue
		}

		turn := math.Remainder(motion.Heading-angle*180/math.Pi, 360)
		off := math.Hypot(motion.Latitude*metersPerDegree-north, (motion.Longitude-103)*metersPerDegree-east)

		if math.Abs(turn) > 25 || off > 150 {
			t.Errorf("at %d s: heading %.0f degrees and position %.0f m off", seconds, turn, off)
		}
	}
}

func TestAddIgnoresWeavingPlots(t *testing.T) {
	tracker := NewTracker()

	// CEO99's plots near Kendari, which weave so that they look like a turn
	for i, plot := range []Plot{{Latitude: -2.4013, Longitude: 123.3754}, {Latitude: -2.4044, Longitude: 123.3698}, {Latitude: -2.4071, Longitude: 123.3634}, {Latitude: -2.4093, Longitude: 123.3563}, {Latitude: -2.4113, Longitude: 123.3487}} {
		plot.Time, plot.Error = start.Add(time.Duration(4*i)*time.Second), 200

		if motion, ok := tracker.Add("1", plot); ok && math.Abs(motion.Heading-246) > 10 {
			t.Errorf("plot %d: got heading %.0f, want 246", i, motion.Heading)
		}
	}
}

func TestAddDoesNotTurnForOnePlot(t *testing.T) {
	tracker := NewTracker()

	// CTV492 flew straight to 106 degrees, but the last plot from Banjarmasin, which sends no heading, bends the curve to 124
	for _, plot := range []struct{ seconds, latitude, longitude float64 }{
		{0, -3.3719, 114.4246}, {6, -3.3750, 114.4309}, {12, -3.3757, 114.4375}, {18, -3.3796, 114.4434}, {23.9, -3.3803, 114.4500},
		{29.9, -3.3806, 114.4565}, {35.9, -3.3830, 114.4626}, {41.9, -3.3857, 114.4688}, {47.8, -3.3891, 114.4745},
	} {
		at := start.Add(time.Duration(plot.seconds * float64(time.Second)))

		if motion, ok := tracker.Add("1", Plot{Time: at, Latitude: plot.latitude, Longitude: plot.longitude, Error: 200}); ok && plot.seconds > 30 && math.Abs(motion.Heading-109) > 10 {
			t.Errorf("at %.0f s: got heading %.0f, want 109", plot.seconds, motion.Heading)
		}
	}
}

func TestSmoothFollowsTurn(t *testing.T) {
	// 2 degrees a second at 300 kt: a circle of 4.4 km around 0, 110. Plots are up to 100 m off.
	const radius = 300 * metersPerKnot / (2 * math.Pi / 180)
	position := func(seconds float64) (latitude, longitude float64) {
		sin, cos := math.Sincos(seconds * 2 * math.Pi / 180)
		return radius * sin / metersPerDegree, 110 - radius*cos/metersPerDegree
	}
	missed := func(motion Motion, seconds float64) float64 {
		latitude, longitude := position(seconds)
		return math.Hypot(motion.Latitude-latitude, motion.Longitude-longitude) * metersPerDegree
	}

	for name, test := range map[string]struct{ interval, limit float64 }{"fast radar": {4, 60}, "slow radar": {15, 450}} {
		tracker := NewTracker()

		for seconds := 0.0; seconds <= 150; seconds += test.interval {
			latitude, longitude := position(seconds)
			tracker.Add("1", Plot{Time: start.Add(time.Duration(seconds) * time.Second), Latitude: latitude + 100*math.Sin(seconds*seconds)/metersPerDegree, Longitude: longitude, Error: 100})
		}

		motion, ok := tracker.Smooth("1", start.Add(60*time.Second))
		if off := missed(motion, 60); !ok || off > test.limit || math.Abs(math.Remainder(motion.Heading-120, 360)) > 8 {
			t.Errorf("%s: %v, %.0f m off, %+v", name, ok, off, motion)
		}
		for _, seconds := range []time.Duration{-10, 160} {
			if _, ok := tracker.Smooth("1", start.Add(seconds*time.Second)); ok {
				t.Errorf("%s: a guess at %d s, outside the plots", name, seconds)
			}
		}
	}
}

func TestSmoothStraightensFarRadar(t *testing.T) {
	tracker := NewTracker()
	plots := [][3]float64{
		{1, -0.3211, 104.7937}, {17, -0.3504, 104.8030}, {41, -0.3917, 104.8403}, {57, -0.4237, 104.8470}, {81, -0.4701, 104.8573}, {97, -0.5013, 104.8907}, {121, -0.5468, 104.9097}, {137, -0.5768, 104.9237},
		{161, -0.6214, 104.9336}, {177, -0.6515, 104.9474}, {201, -0.6969, 104.9622}, {217, -0.7271, 104.9735},
	}

	// TNU678 flew straight when only Palembang saw it, 280 km away (2026-12-24). Here it is new to the radar.
	for _, plot := range plots {
		tracker.Add("1", Plot{Time: start.Add(time.Duration(plot[0]) * time.Second), Latitude: plot[1], Longitude: plot[2], Error: 1000})
	}

	var last Motion
	least, most := 360.0, 0.0
	for i, plot := range plots[:9] {
		motion, ok := tracker.Smooth("1", start.Add(time.Duration(plot[0])*time.Second))
		course := math.Atan2(motion.Longitude-last.Longitude, motion.Latitude-last.Latitude) * 180 / math.Pi

		if !ok {
			t.Errorf("at %.0f s: not smoothed", plot[0])
		}
		if i > 0 {
			least, most = min(least, course), max(most, course)
		}
		last = motion
	}

	// Through the plots of 70 seconds alone, it swings from 148 to 163
	if most-least > 5 {
		t.Errorf("course swings from %.0f to %.0f", least, most)
	}
}
