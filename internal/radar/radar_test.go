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

		if math.Abs(motion.Speed-360) > 5 || math.Abs(motion.Heading-270) > 3 || math.Abs(motion.Longitude-109.84) > 0.001 || math.Abs(motion.Latitude) > 0.002 {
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
