package service

import (
	"air-trail-backend/internal/model"
	"errors"
	"testing"
	"time"

	"github.com/paulmach/orb"
)

type fakeAround struct {
	points []model.TrackPoint
	calls  int
}

func (f *fakeAround) Around(_ orb.Bound, _ float32, from, to time.Time) ([]model.TrackPoint, error) {
	f.calls++
	var points []model.TrackPoint
	for _, point := range f.points {
		if !point.Time.Before(from) && !point.Time.After(to) {
			points = append(points, point)
		}
	}
	return points, nil
}

// approach is an aircraft on the way to runway 24 of Soekarno-Hatta, that lands or breaks off.
func approach(address string, from time.Time, land bool) []model.TrackPoint {
	at := func(seconds int, lon, lat float64, level, speed float32) model.TrackPoint {
		return model.TrackPoint{IcaoAddress: address, Callsign: "GIA1", Time: from.Add(time.Duration(seconds) * time.Second), Longitude: lon, Latitude: lat, FlightLevel: level, Speed: speed, Heading: 248}
	}
	points := []model.TrackPoint{at(0, 106.7428, -6.0746, 15.75, 141), at(46, 106.7147, -6.0858, 10.25, 141), at(92, 106.6869, -6.097, 5, 139)}
	if land {
		return append(points, at(175, 106.6498, -6.1119, 0, 36))
	}
	return append(points, at(140, 106.6585, -6.1084, 15, 150))
}

func TestAirportStats(t *testing.T) {
	source := &fakeAround{points: append(approach("8a0001", at(9, 10), true), approach("8a0002", at(11, 30), false)...)}
	stats := NewAirportStats(source)
	stats.now = func() time.Time { return at(12, 5) }

	got, err := stats.Get("wiii")
	if err != nil {
		t.Fatal(err)
	}
	// 24 hours end with the current one, 12:00
	if len(got.Hours) != 24 || got.Hours[23].From != at(12, 0).UnixMilli() || got.Hours[20].Arrivals != 1 {
		t.Errorf("hours = %+v, want an arrival at 9", got.Hours)
	}
	if len(got.Runways) != 1 || got.Runways[0] != (RunwayTraffic{Name: "24", Arrivals: 1}) {
		t.Errorf("runways = %+v, want one arrival on 24, not in use", got.Runways)
	}
	if len(got.GoArounds) != 1 || got.GoArounds[0].IcaoAddress != "8a0002" || got.GoArounds[0].Callsign != "GIA1" {
		t.Errorf("go-arounds = %+v, want 8a0002", got.GoArounds)
	}

	if stats.Get("WIII"); source.calls != 1 {
		t.Errorf("%d queries, want 1", source.calls)
	}

	if day, err := stats.Day("wiii", at(0, 0)); err != nil || day.Hours[0].From != at(0, 0).UnixMilli() || day.Hours[9].Arrivals != 1 {
		t.Errorf("today = %+v, %v; want an arrival at 9", day, err)
	}
	if day, err := stats.Day("WIII", at(0, 0).Add(-24*time.Hour)); err != nil || len(day.Hours) != 24 || len(day.Runways) != 0 {
		t.Errorf("yesterday = %+v, %v; want nothing", day, err)
	}

	var notFound *model.NotFoundError
	if _, err := stats.Get("XXXX"); !errors.As(err, &notFound) {
		t.Errorf("unknown airport: %v", err)
	}
}

func TestManeuversMarkGoAround(t *testing.T) {
	// As after a restart: the points are stored, and the first batch has no aircraft yet
	marks := NewTracking(nil, nil, &savedPoints{recent: approach("8a0002", at(11, 30), false)}, nil, nil).recentManeuvers(at(11, 33))
	marks.mark(nil, at(11, 33))
	tracks := []model.Cat021{{IcaoAddress: text("8a0002")}, {IcaoAddress: text("8a0003")}}

	marks.mark(tracks, at(11, 33))
	if tracks[0].Maneuver != "goAround" || tracks[1].Maneuver != "" {
		t.Errorf("maneuvers = %q and %q, want goAround and none", tracks[0].Maneuver, tracks[1].Maneuver)
	}

	tracks[0].Maneuver = ""
	marks.mark(tracks, at(11, 50))
	if tracks[0].Maneuver != "" {
		t.Error("still marked after 18 minutes")
	}

	if marks.mark(nil, at(12, 30)); len(marks) != 0 {
		t.Error("a gone aircraft is kept")
	}
}
