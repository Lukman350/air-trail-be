package service

import (
	"air-trail-backend/internal/asmgcs"
	"air-trail-backend/internal/model"
	"testing"
	"time"
)

// northbound is an aircraft flying north at 360 kt, 0.1 degree a minute, as a source with an error sees it.
func northbound(source string, seconds int, errorLatitude float64) model.Cat021 {
	speed, heading, level := float32(360), float32(0), float32(360)

	return model.Cat021{
		AsterixType: &source, IcaoAddress: text("8a05ef"), Speed: &speed, Heading: &heading, FlightLevel: &level,
		Latitude:     float64(seconds)/600 + errorLatitude,
		Longitude:    102,
		PositionTime: time.Date(2026, 12, 11, 9, 50, seconds, 0, time.UTC),
	}
}

func TestUpdateTakesRadarOnlyWithoutADSB(t *testing.T) {
	store := trackStore{tracks: map[string]model.Cat021{}, groundUpdates: map[string]time.Time{}, headings: asmgcs.Headings{}}

	for _, step := range []struct {
		name  string
		track model.Cat021
		taken bool
	}{
		{"first", northbound("Cat021", 0, 0), true},
		{"ADS-B is live", northbound("Cat048", 4, 0.01), false},
		{"320 km away, as Bali once placed one", northbound("Cat048", 100, 2.9), false},
		{"ADS-B is silent", northbound("Cat048", 101, 0.01), true},
		{"the next plot", northbound("Cat048", 105, 0.01), true},
		{"ADS-B is back", northbound("Cat021", 106, 0), true},
	} {
		store.update(step.track)

		if taken := store.tracks["8a05ef"].PositionTime.Equal(step.track.PositionTime); taken != step.taken {
			t.Errorf("%s: taken = %v", step.name, taken)
		}
	}
}
