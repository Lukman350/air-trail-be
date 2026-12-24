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

func (f *fakeByCallsign) ForAircraftSince(icaoAddress string, since time.Time) ([]model.TrackPoint, error) {
	f.callsign = icaoAddress
	return f.points, nil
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

func TestOfAircraftNamesEachFlight(t *testing.T) {
	points := &fakeByCallsign{points: []model.TrackPoint{
		{IcaoAddress: "8a0448", Time: at(8, 0), FlightLevel: 300}, // the callsign comes later
		{IcaoAddress: "8a0448", Time: at(8, 1), Callsign: "GIA408", FlightLevel: 300},
		{IcaoAddress: "8a0448", Time: at(8, 30), Callsign: "GIA408", FlightLevel: 300},
		{IcaoAddress: "8a0448", Time: at(10, 0), Callsign: "GIA409", FlightLevel: 300},
		{IcaoAddress: "8a0448", Time: at(10, 30), Callsign: "GIA409", FlightLevel: 300},
		{IcaoAddress: "8a0448", Time: at(14, 0), Callsign: "GIA410", FlightLevel: 300}, // seen once: nothing to play back
	}}

	flights, err := NewFlights(points, fakeAircraft{"8a0448": {Registration: text("PK-GPG")}}).OfAircraft("8A0448")

	if err != nil || len(flights) != 2 {
		t.Fatalf("got %d flights, %v; want 2", len(flights), err)
	}
	if points.callsign != "8a0448" {
		t.Errorf("asked for %q, want the address in lower case, as it is stored", points.callsign)
	}
	if flights[0].Callsign != "GIA409" || flights[1].Callsign != "GIA408" || flights[1].From != at(8, 0).UnixMilli() {
		t.Errorf("flights = %+v, %+v; want GIA409, then GIA408 from 8:00", flights[0], flights[1])
	}
	if flights[0].Registration == nil || *flights[0].Registration != "PK-GPG" {
		t.Errorf("registration = %v, want PK-GPG", flights[0].Registration)
	}
}

func TestOfAircraftKeepsAFlightThatStartsWithoutCallsign(t *testing.T) {
	points := &fakeByCallsign{points: []model.TrackPoint{
		{IcaoAddress: "8a0ae7", Time: at(1, 0), Callsign: "GIA8201", FlightLevel: 300},
		{IcaoAddress: "8a0ae7", Time: at(1, 30), Callsign: "GIA8201", FlightLevel: 300},
		{IcaoAddress: "8a0ae7", Time: at(5, 0), FlightLevel: 100}, // hours later, still without callsign
		{IcaoAddress: "8a0ae7", Time: at(5, 40), FlightLevel: 300},
		{IcaoAddress: "8a0ae7", Time: at(5, 50), Callsign: "GIA109", FlightLevel: 100},
	}}

	flights, _ := NewFlights(points, fakeAircraft{}).OfAircraft("8a0ae7")

	if len(flights) != 2 || flights[0].Callsign != "GIA109" || flights[0].From != at(5, 0).UnixMilli() {
		t.Errorf("got %d flights, newest %+v; want 2, newest GIA109 from 5:00", len(flights), flights[0])
	}
}
