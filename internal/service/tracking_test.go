package service

import (
	"air-trail-backend/internal/model"
	"air-trail-backend/internal/radar"
	"testing"
	"time"
)

func newTestTracking(aircraft fakeAircraft) *Tracking {
	return NewTracking(nil, aircraft, nil, nil, nil)
}

func TestAddAircraftFillsRegistrationAndType(t *testing.T) {
	tracking := newTestTracking(fakeAircraft{"8a003c": {Icao24: "8a003c", Registration: text("PK-GPG"), TypeCode: text("A333")}})
	tracks := []model.Cat021{{IcaoAddress: text("8a003c")}}

	tracking.addAircraft(tracks)

	if tracks[0].Registration == nil || *tracks[0].Registration != "PK-GPG" || tracks[0].AircraftType == nil || *tracks[0].AircraftType != "A333" {
		t.Errorf("track = %+v, want PK-GPG and A333", tracks[0])
	}
}

func TestAddAircraftVehicleKeepsItsOwn(t *testing.T) {
	// Some vehicles send the address of an aircraft
	tracking := newTestTracking(fakeAircraft{"8a003c": {Icao24: "8a003c", Registration: text("PK-GPG"), TypeCode: text("A333")}})
	tracks := []model.Cat021{{IcaoAddress: text("8a003c"), Vehicle: true, Registration: text("FLTH01")}}

	tracking.addAircraft(tracks)

	if *tracks[0].Registration != "FLTH01" || tracks[0].AircraftType != nil {
		t.Errorf("track = %+v, want FLTH01 and no type", tracks[0])
	}
}

func TestAddAircraftKeepsUpstreamWhenUnknown(t *testing.T) {
	tracking := newTestTracking(fakeAircraft{})
	tracks := []model.Cat021{{IcaoAddress: text("8a0000"), AircraftType: text("B738")}}

	tracking.addAircraft(tracks)

	if tracks[0].AircraftType == nil || *tracks[0].AircraftType != "B738" {
		t.Errorf("track = %+v, want B738 from upstream", tracks[0])
	}
}

func TestCheck(t *testing.T) {
	now := at(12, 0)
	old := now.Add(-2 * time.Minute)
	track := func(source string, updated time.Time, age time.Duration) *[]model.Cat021 {
		return &[]model.Cat021{{AsterixType: text(source), UpdateTimestamp: &updated, PositionTime: updated.Add(-age)}}
	}

	for _, test := range []struct {
		name    string
		latest  *[]model.Cat021
		healthy bool
	}{
		{"before the first batch", nil, false},
		{"no aircraft", &[]model.Cat021{}, false},
		{"only radar", track("Cat048", now, 0), false},
		{"publishing hangs", track("Cat021", old, 0), false},
		{"only lost aircraft", track("Cat021", now, 3*time.Minute), false},
		{"fresh ADS-B", track("Cat021", now, 0), true},
	} {
		tracking := newTestTracking(nil)
		tracking.latest.Store(test.latest)

		if err := tracking.Check(now); (err == nil) != test.healthy {
			t.Errorf("%s: Check() = %v, want healthy %v", test.name, err, test.healthy)
		}
	}
}

type fakeSmoother struct{}

func (fakeSmoother) SmoothRadar(radarName, _ string, _ time.Time) (radar.Motion, bool) {
	return radar.Motion{Latitude: 1, Longitude: 104, Heading: 90}, radarName == "TPG2"
}

func TestSmoothRadarPoints(t *testing.T) {
	store := &savedPoints{}
	tracking := NewTracking(nil, nil, store, fakeSmoother{}, nil)
	now := at(12, 0)
	track := func(address, radarName string, age time.Duration, change func(*model.Cat021)) model.Cat021 {
		track := model.Cat021{IcaoAddress: text(address), SacSicName: text(radarName), PositionTime: now.Add(-age), Latitude: 1.5, Longitude: 104.5, PathTimeMs: 1, RadarOffset: &[2]float64{0.25, -0.5}}
		change(&track)
		return track
	}
	same := func(*model.Cat021) {}

	waiting := tracking.smoothRadarPoints([]model.Cat021{
		track("due", "TPG2", time.Minute, same),
		track("new", "TPG2", 30*time.Second, same),
		track("no plots", "PKU2", time.Minute, same),
		track("not stored", "TPG2", time.Minute, func(t *model.Cat021) { t.PathTimeMs = 0 }),
		track("ADS-B", "TPG2", time.Minute, func(t *model.Cat021) { t.RadarOffset = nil }),
	}, now, time.Minute)

	if len(waiting) != 1 || *waiting[0].IcaoAddress != "new" {
		t.Errorf("waiting = %+v", waiting)
	}
	// The radar's offset stays
	if len(store.moved) != 1 || store.moved[0].IcaoAddress != "due" || !store.moved[0].Time.Equal(now.Add(-time.Minute)) ||
		store.moved[0].Latitude != 0.5 || store.moved[0].Longitude != 104.25 || store.moved[0].Heading != 90 {
		t.Errorf("moved = %+v", store.moved)
	}
}
