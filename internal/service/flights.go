package service

import (
	"air-trail-backend/internal/flightpath"
	"air-trail-backend/internal/model"
	"slices"
	"sort"
	"strings"
	"time"
)

// There is no index on callsign, so the search reads every point of these days
const flightSearchDays = 7

type flightPoints interface {
	ByCallsign(callsign string, since time.Time) ([]model.TrackPoint, error)
	ForAircraftSince(icaoAddress string, since time.Time) ([]model.TrackPoint, error)
}

type FlightSummary struct {
	IcaoAddress  string  `json:"icaoAddress"`
	Callsign     string  `json:"callsign"`
	Registration *string `json:"registration"`
	AircraftType *string `json:"aircraftType"`
	From         int64   `json:"from"` // unix ms of the first point
	To           int64   `json:"to"`   // unix ms of the last point
}

// Flights finds stored flights by callsign or by aircraft, for playback.
type Flights struct {
	points   flightPoints
	aircraft AircraftLookup
}

func NewFlights(points flightPoints, aircraft AircraftLookup) *Flights {
	return &Flights{points, aircraft}
}

// Search returns the stored flights with a callsign in the last days, newest first.
func (f *Flights) Search(callsign string) ([]*FlightSummary, error) {
	callsign = strings.ToUpper(strings.ReplaceAll(callsign, " ", ""))
	points, err := f.points.ByCallsign(callsign, time.Now().AddDate(0, 0, -flightSearchDays))

	if err != nil {
		return nil, err
	}

	return f.summarize(points)
}

// OfAircraft returns every stored flight of an aircraft, newest first.
func (f *Flights) OfAircraft(icaoAddress string) ([]*FlightSummary, error) {
	points, err := f.points.ForAircraftSince(strings.ToLower(strings.TrimSpace(icaoAddress)), time.Now().Add(-pathRetention))

	if err != nil {
		return nil, err
	}

	flights, err := f.summarize(points)

	// Seen only once, there is nothing to play back
	return slices.DeleteFunc(flights, func(flight *FlightSummary) bool { return flight.From == flight.To }), err
}

// summarize splits points into flights, newest first. Points come by aircraft and then by time.
func (f *Flights) summarize(points []model.TrackPoint) ([]*FlightSummary, error) {
	flights := []*FlightSummary{}

	for start := 0; start < len(points); {
		end := start
		for end < len(points) && points[end].IcaoAddress == points[start].IcaoAddress {
			end++
		}

		run := points[start:end]
		path := make([]flightpath.Point, len(run))
		for i, point := range run {
			path[i] = point.PathPoint()
			// Some reports leave the callsign out; a change during a flight must still show
			if i > 0 && path[i].Callsign == "" && !flightpath.IsNewFlight(path[i-1], path[i]) {
				path[i].Callsign = path[i-1].Callsign
			}
		}

		starts := append(flightpath.FlightStarts(path), len(run))
		for i := 0; i+1 < len(starts); i++ {
			flight := run[starts[i]:starts[i+1]]
			summary := &FlightSummary{
				IcaoAddress: flight[0].IcaoAddress,
				From:        flight[0].Time.UnixMilli(),
				To:          flight[len(flight)-1].Time.UnixMilli(),
			}
			if named := slices.IndexFunc(flight, func(point model.TrackPoint) bool { return point.Callsign != "" }); named >= 0 {
				summary.Callsign = flight[named].Callsign
			}
			flights = append(flights, summary)
		}

		start = end
	}

	sort.Slice(flights, func(i, j int) bool { return flights[i].From > flights[j].From })

	addresses := make([]string, len(flights))
	for i, flight := range flights {
		addresses[i] = flight.IcaoAddress
	}

	aircrafts, err := f.aircraft.ByAddress(addresses)

	if err != nil {
		return nil, err
	}

	for _, flight := range flights {
		aircraft := aircrafts[flight.IcaoAddress]
		flight.Registration, flight.AircraftType = aircraft.Registration, aircraft.TypeCode
	}

	return flights, nil
}
