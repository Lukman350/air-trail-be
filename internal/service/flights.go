package service

import (
	"air-trail-backend/internal/flightpath"
	"air-trail-backend/internal/model"
	"sort"
	"strings"
	"time"
)

// There is no index on callsign, so the search reads every point of these days
const flightSearchDays = 7

type pointsByCallsign interface {
	ByCallsign(callsign string, since time.Time) ([]model.TrackPoint, error)
}

type FlightSummary struct {
	IcaoAddress  string  `json:"icaoAddress"`
	Callsign     string  `json:"callsign"`
	Registration *string `json:"registration"`
	AircraftType *string `json:"aircraftType"`
	From         int64   `json:"from"` // unix ms of the first point
	To           int64   `json:"to"`   // unix ms of the last point
}

// Flights finds stored flights by callsign, for playback.
type Flights struct {
	points   pointsByCallsign
	aircraft AircraftLookup
}

func NewFlights(points pointsByCallsign, aircraft AircraftLookup) *Flights {
	return &Flights{points, aircraft}
}

// Search returns the stored flights with a callsign in the last days, newest first.
func (f *Flights) Search(callsign string) ([]*FlightSummary, error) {
	callsign = strings.ToUpper(strings.ReplaceAll(callsign, " ", ""))
	points, err := f.points.ByCallsign(callsign, time.Now().AddDate(0, 0, -flightSearchDays))

	if err != nil {
		return nil, err
	}

	flights := []*FlightSummary{}

	// Points come by aircraft, so each aircraft's points are one run
	for start := 0; start < len(points); {
		end := start
		for end < len(points) && points[end].IcaoAddress == points[start].IcaoAddress {
			end++
		}

		run := points[start:end]
		path := make([]flightpath.Point, len(run))
		for i, point := range run {
			path[i] = point.PathPoint()
		}

		starts := append(flightpath.FlightStarts(path), len(run))
		for i := 0; i+1 < len(starts); i++ {
			flights = append(flights, &FlightSummary{
				IcaoAddress: run[0].IcaoAddress,
				Callsign:    callsign,
				From:        run[starts[i]].Time.UnixMilli(),
				To:          run[starts[i+1]-1].Time.UnixMilli(),
			})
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
