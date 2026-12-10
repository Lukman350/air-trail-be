package service

import (
	"air-trail-backend/internal/model"
	"reflect"
	"testing"
	"time"
)

type fakeBetween []model.TrackPoint

func (f fakeBetween) Between(from, to time.Time, icao string) ([]model.TrackPoint, error) {
	return f, nil
}

func TestTracksGroupsByAircraft(t *testing.T) {
	points := fakeBetween{
		{IcaoAddress: "A", Time: at(3, 0), Longitude: 106, Latitude: -6, FlightLevel: 100, Speed: 250, Heading: 90},
		{IcaoAddress: "A", Time: at(3, 1), Longitude: 107, Latitude: -6.5, FlightLevel: 110, Speed: 260, Heading: 95},
		{IcaoAddress: "B", Time: at(3, 0)},
	}

	tracks, err := NewPlayback(points, fakeAircraft{}).Tracks(at(3, 0), at(3, 10), "")

	if err != nil || len(tracks) != 2 {
		t.Fatalf("got %d tracks, %v; want 2", len(tracks), err)
	}
	want := [][6]float64{
		{float64(at(3, 0).UnixMilli()), 106, -6, 100, 250, 90},
		{float64(at(3, 1).UnixMilli()), 107, -6.5, 110, 260, 95},
	}
	if tracks[0].IcaoAddress != "A" || !reflect.DeepEqual(tracks[0].Points, want) {
		t.Errorf("track A = %+v, want points %v", tracks[0], want)
	}
	if tracks[1].IcaoAddress != "B" || len(tracks[1].Points) != 1 {
		t.Errorf("track B = %+v", tracks[1])
	}
}

func TestTracksKeepsLatestCallsign(t *testing.T) {
	for _, c := range []struct {
		callsigns []string
		want      string
	}{
		{[]string{"GIA1", ""}, "GIA1"},
		{[]string{"GIA1", "GIA2"}, "GIA2"},
	} {
		points := fakeBetween{
			{IcaoAddress: "A", Time: at(3, 0), Callsign: c.callsigns[0]},
			{IcaoAddress: "A", Time: at(3, 1), Callsign: c.callsigns[1]},
		}

		tracks, _ := NewPlayback(points, fakeAircraft{}).Tracks(at(3, 0), at(3, 10), "")

		if tracks[0].Callsign != c.want {
			t.Errorf("callsigns %v: got %q, want %q", c.callsigns, tracks[0].Callsign, c.want)
		}
	}
}

func TestTracksJoinsAircraft(t *testing.T) {
	points := fakeBetween{{IcaoAddress: "A", Time: at(3, 0)}, {IcaoAddress: "B", Time: at(3, 0)}}
	aircraft := fakeAircraft{"A": {Icao24: "A", Registration: text("PK-GPG"), TypeCode: text("A333")}}

	tracks, _ := NewPlayback(points, aircraft).Tracks(at(3, 0), at(3, 10), "")

	if *tracks[0].Registration != "PK-GPG" || *tracks[0].AircraftType != "A333" {
		t.Errorf("track A = %+v", tracks[0])
	}
	if tracks[1].Registration != nil || tracks[1].AircraftType != nil {
		t.Errorf("track B = %+v, want no registration and type", tracks[1])
	}
}

func TestTracksEmpty(t *testing.T) {
	tracks, err := NewPlayback(fakeBetween{}, fakeAircraft{}).Tracks(at(3, 0), at(3, 10), "")

	if err != nil || tracks == nil || len(tracks) != 0 {
		t.Errorf("got %#v, %v; want an empty slice", tracks, err)
	}
}
