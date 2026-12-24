package proximity

import (
	"air-trail-backend/internal/model"
	"math"
	"testing"
	"time"
)

var start = time.Date(2026, 12, 24, 5, 0, 0, 0, time.UTC)

// flight is an aircraft on the equator that flies east or west at 480 kt.
type flight struct {
	callsign  string
	longitude float64 // at the start
	heading   float32
	level     func(second int) float32
	speed     func(second int) float32
}

func steady(value float32) func(int) float32 { return func(int) float32 { return value } }

// watch looks every 5 seconds for a while and returns the first second with a mark, or -1, and the last tracks.
func watch(seconds int, flights ...flight) (int, []model.Cat021) {
	watch, first := NewWatch(), -1
	var tracks []model.Cat021

	for second := 0; second <= seconds; second += 5 {
		now := start.Add(time.Duration(second) * time.Second)
		tracks = nil

		for _, f := range flights {
			level, speed, heading, callsign, address := f.level(second), f.speed(second), f.heading, f.callsign, f.callsign+"-address"
			east := math.Sin(float64(heading) * math.Pi / 180)
			tracks = append(tracks, model.Cat021{
				IcaoAddress: &address, Callsign: &callsign, FlightLevel: &level, Speed: &speed, Heading: &heading,
				Longitude: f.longitude + east*480*metersPerSecondPerKnot*float64(second)/metersPerDegree, PositionTime: now,
			})
		}

		if watch.Mark(tracks, now); first < 0 && tracks[0].Near != nil {
			first = second
		}
	}

	return first, tracks
}

func TestMark(t *testing.T) {
	// 80 NM apart and head on: they meet after 5 minutes
	east := flight{"AAA1", 100, 90, steady(350), steady(480)}
	west := flight{"BBB2", 100 + 80.0*metersPerMile/metersPerDegree, 270, steady(350), steady(480)}

	with := func(change func(*flight)) flight {
		changed := west
		change(&changed)
		return changed
	}

	for _, test := range []struct {
		name  string
		other flight
		first int
	}{
		// 2 minutes before they are 3 NM apart, and two looks more
		{"head on", west, 180},
		{"1,000 ft above", with(func(f *flight) { f.level = steady(360) }), -1},
		{"radar mixes up altitudes while they pass", with(func(f *flight) {
			f.level = func(second int) float32 {
				if second > 250 && second < 310 {
					return 350
				}
				return 370
			}
		}), -1},
		{"climbs through its altitude before they meet", with(func(f *flight) {
			f.level = func(second int) float32 { return 330 + float32(second)*0.12 }
		}), -1},
		{"impossible speed", with(func(f *flight) { f.speed = steady(4600) }), -1},
		{"the same aircraft with another address", with(func(f *flight) { f.callsign = "AAA1" }), -1},
	} {
		if first, _ := watch(300, east, test.other); first != test.first {
			t.Errorf("%s: first marked at %d s, want %d", test.name, first, test.first)
		}
	}
}

func TestMarkTellsBoth(t *testing.T) {
	east := flight{"AAA1", 100, 90, steady(350), steady(480)}
	west := flight{"BBB2", 100 + 80.0*metersPerMile/metersPerDegree, 270, steady(353), steady(480)}

	_, tracks := watch(240, east, west)
	a, b := tracks[0].Near, tracks[1].Near

	if a == nil || b == nil || a.IcaoAddress != "BBB2-address" || b.IcaoAddress != "AAA1-address" {
		t.Fatalf("near = %+v and %+v, want each other", a, b)
	}
	// 64 of the 80 NM are flown; they meet in a minute
	if math.Abs(a.Distance-16) > 0.3 || a.Height != 300 || a.Closest > 0.5 || a.Seconds != 60 {
		t.Errorf("near = %+v, want 16 NM and 300 ft now, and to meet in 60 s", a)
	}
}
