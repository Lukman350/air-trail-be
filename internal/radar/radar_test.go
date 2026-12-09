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
	}
}

func TestAddEstimatesMotion(t *testing.T) {
	for name, interval := range map[string]int{"fast radar": 4, "slow radar": 16} {
		tracker := NewTracker()
		var motion Motion
		var ok bool

		for seconds := 0; seconds <= 96; seconds += interval {
			motion, ok = tracker.Add("A", "1", westbound(seconds))

			if enough := seconds >= 2*interval && seconds >= 10; ok != enough {
				t.Errorf("%s: at %d s got %v", name, seconds, ok)
			}
		}

		if math.Abs(motion.Speed-360) > 5 || math.Abs(motion.Heading-270) > 4 || math.Abs(motion.Longitude-109.84) > 0.001 || math.Abs(motion.Latitude) > 0.002 {
			t.Errorf("%s: got %+v", name, motion)
		}
	}
}

func TestAddKeepsRadarsApartAndSkipsRepeats(t *testing.T) {
	tracker := NewTracker()

	for seconds := 0; seconds <= 8; seconds += 4 {
		tracker.Add("A", "1", westbound(seconds))
	}

	if _, ok := tracker.Add("A", "1", westbound(8)); ok {
		t.Error("repeated plot accepted")
	}
	if _, ok := tracker.Add("B", "1", westbound(12)); ok {
		t.Error("plots of another radar used")
	}
	if _, ok := tracker.Add("A", "1", westbound(12)); !ok {
		t.Error("no motion after enough plots")
	}
}

func TestAddForgets(t *testing.T) {
	tracker := NewTracker()
	tracker.Add("A", "1", westbound(0))
	tracker.Add("A", "2", westbound(200))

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
		motion, _ = tracker.Add("A", "1", Plot{
			Time:      start.Add(time.Duration(seconds) * time.Second),
			Latitude:  radius*math.Sin(angle)/metersPerDegree + 0.0005*math.Sin(float64(seconds)),
			Longitude: radius * (1 - math.Cos(angle)) / metersPerDegree,
		})
	}

	// The line through the plots alone gives about 84 degrees, the heading of 12 s before
	if math.Abs(motion.Heading-120) > 15 {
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
		motion, _ = tracker.Add("A", "1", Plot{
			Time:      start.Add(time.Duration(seconds) * time.Second),
			Latitude:  -south / metersPerDegree,
			Longitude: 110 - float64(seconds)*70*metersPerKnot/metersPerDegree,
		})
	}

	// The line leans 9 degrees towards it; the parabola alone swung it 28
	if math.Abs(motion.Heading-270) > 15 {
		t.Errorf("got heading %.1f, want 270", motion.Heading)
	}
}

func TestAddSkipsPlotsFarAway(t *testing.T) {
	tracker := NewTracker()

	for seconds := 0; seconds <= 40; seconds += 4 {
		tracker.Add("A", "1", westbound(seconds))
	}

	// 700 km away, as BLI once placed an aircraft, then back where it flies
	far := westbound(44)
	far.Longitude -= 6.3
	if _, ok := tracker.Add("A", "1", far); ok {
		t.Error("motion from a plot 700 km away")
	}

	for seconds := 48; seconds <= 56; seconds += 4 {
		if _, ok := tracker.Add("A", "1", westbound(seconds)); ok {
			t.Errorf("motion at %d s from too few plots after the jump", seconds)
		}
	}

	if motion, ok := tracker.Add("A", "1", westbound(60)); !ok || math.Abs(motion.Speed-360) > 20 {
		t.Errorf("got %+v, %v", motion, ok)
	}
}
