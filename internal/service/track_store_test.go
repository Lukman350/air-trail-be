package service

import (
	"air-trail-backend/internal/asmgcs"
	"air-trail-backend/internal/model"
	"math"
	"testing"
	"time"

	"github.com/paulmach/orb"
)

// northbound is an aircraft flying north at 360 kt, 0.1 degree a minute, as a source with an error sees it.
func northbound(source, radar string, seconds int, errorLatitude, errorLongitude float64) model.Cat021 {
	address, speed, heading, level := "8a05ef", float32(360), float32(0), float32(360)

	return model.Cat021{
		AsterixType: &source, SacSicName: &radar, IcaoAddress: &address, Speed: &speed, Heading: &heading, FlightLevel: &level,
		Latitude:     float64(seconds)/600 + errorLatitude,
		Longitude:    102 + errorLongitude,
		PositionTime: time.Date(2026, 12, 11, 9, 50, seconds, 0, time.UTC),
	}
}

func TestUpdateKeepsRadarOnCourse(t *testing.T) {
	store := trackStore{tracks: map[string]model.Cat021{}, groundUpdates: map[string]time.Time{}, headings: asmgcs.Headings{}, radarOffsets: map[string]map[string]orb.Point{}, courses: map[string]course{}}
	shown := func(name, radar string, seconds int, errorLatitude, errorLongitude float64) {
		t.Helper()
		track := store.tracks["8a05ef"]
		want := northbound("", "", seconds, errorLatitude, errorLongitude)

		if textOf(track.SacSicName) != radar || math.Abs(track.Latitude-want.Latitude) > 0.001 || math.Abs(track.Longitude-want.Longitude) > 0.001 {
			t.Errorf("%s: got %s at %.4f, %.4f, want %s at %.4f, %.4f", name, textOf(track.SacSicName), track.Latitude, track.Longitude, radar, want.Latitude, want.Longitude)
		}
	}

	store.update(northbound("Cat021", "adsb", 0, 0, 0))
	// 5 km off, and another radar 20 km off, which must be another aircraft
	store.update(northbound("Cat048", "SMG", 4, 0.03, -0.035))
	store.update(northbound("Cat048", "FAR", 5, 0.2, 0))
	shown("ADS-B is live", "adsb", 0, 0, 0)

	store.update(northbound("Cat048", "SMG", 40, 0.03, -0.035))
	shown("radar takes over", "SMG", 40, 0, 0)
	if c := store.tracks["8a05ef"].Coordinates; c == nil || math.Abs(c[0]-102) > 0.001 {
		t.Errorf("coordinates not corrected: %v", c)
	}

	// One plot 3 km aside, then back
	store.update(northbound("Cat048", "SMG", 44, 0.03, -0.008))
	shown("one plot off course", "SMG", 44, 0, 0)
	store.update(northbound("Cat048", "SMG", 48, 0.03, -0.034))
	shown("on course again", "SMG", 48, 0, 0)

	store.update(northbound("Cat048", "SMG", 52, 0.03, -0.008))
	shown("in doubt", "SMG", 52, 0, 0)
	store.update(northbound("Cat048", "SMG", 62, 0.03, -0.008))
	shown("left the course", "SMG", 62, 0, 0.027)

	store.update(northbound("Cat048", "FAR", 100, 0.2, 0))
	shown("too far off to correct", "FAR", 100, 0.2, 0)
}
