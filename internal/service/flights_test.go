package service

import (
	"air-trail-backend/internal/model"
	"testing"
	"time"
)

type fakeByCallsign struct {
	points   []model.TrackPoint
	callsign string // the callsign asked for
}

func (f *fakeByCallsign) ByCallsign(callsign string, since time.Time) ([]model.TrackPoint, error) {
	f.callsign = callsign
	return f.points, nil
}

func TestSearchSplitsFlights(t *testing.T) {
	points := &fakeByCallsign{points: []model.TrackPoint{
		{IcaoAddress: "A", Time: at(10, 0), Callsign: "GIA408", FlightLevel: 300},
		{IcaoAddress: "A", Time: at(10, 5), Callsign: "GIA408", FlightLevel: 300},
		{IcaoAddress: "A", Time: at(12, 0), Callsign: "GIA408", FlightLevel: 300}, // an hour's silence
	}}

	flights, err := NewFlights(points, fakeAircraft{}).Search("GIA408")

	if err != nil || len(flights) != 2 {
		t.Fatalf("got %d flights, %v; want 2", len(flights), err)
	}
	if flights[0].From != at(12, 0).UnixMilli() || flights[0].To != at(12, 0).UnixMilli() {
		t.Errorf("newest flight = %+v, want 12:00 to 12:00", flights[0])
	}
	if flights[1].From != at(10, 0).UnixMilli() || flights[1].To != at(10, 5).UnixMilli() {
		t.Errorf("older flight = %+v, want 10:00 to 10:05", flights[1])
	}
}

func TestSearchNormalisesCallsign(t *testing.T) {
	points := &fakeByCallsign{points: []model.TrackPoint{{IcaoAddress: "A", Time: at(10, 0), Callsign: "GIA408"}}}

	flights, _ := NewFlights(points, fakeAircraft{}).Search("gia 408")

	if points.callsign != "GIA408" || flights[0].Callsign != "GIA408" {
		t.Errorf("asked for %q, summary has %q; want GIA408", points.callsign, flights[0].Callsign)
	}
}
