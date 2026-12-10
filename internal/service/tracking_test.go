package service

import (
	"air-trail-backend/internal/model"
	"testing"
)

func newTestTracking(aircraft fakeAircraft) *Tracking {
	return NewTracking(nil, aircraft, nil)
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
