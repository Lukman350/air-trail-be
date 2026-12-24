package service

import (
	"air-trail-backend/internal/model"
	_ "embed"
	"encoding/csv"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geo"
)

const (
	// Times the length of a leg that an aircraft on it may fly
	maxDetour = 1.3
	// Metres. Around an airport every short leg has a detour.
	detourMargin = 50_000
	// Metres and time: from here an aircraft slows down, and flies around to the runway
	approachStart = 100_000
	approachDelay = 12 * time.Minute
)

// The position of airports worldwide: ICAO code, latitude, longitude. The same as in the frontend's
// public/assets/data/airports.json, from VRS standing data (CC0).
//
//go:embed airports.csv
var airportsCSV string

var airportPositions = readAirports()

func readAirports() map[string]orb.Point {
	rows, err := csv.NewReader(strings.NewReader(airportsCSV)).ReadAll()
	if err != nil {
		panic(err) // embedded, so the tests catch it
	}

	airports := make(map[string]orb.Point, len(rows))
	for _, row := range rows {
		latitude, errLatitude := strconv.ParseFloat(row[1], 64)
		longitude, errLongitude := strconv.ParseFloat(row[2], 64)
		if errLatitude != nil || errLongitude != nil {
			panic("airports.csv: bad position of " + row[0])
		}
		airports[row[0]] = orb.Point{longitude, latitude}
	}

	return airports
}

// destinationOf returns where the leg of a route ends that fits an aircraft's position and heading, nil when none does.
func destinationOf(route []string, track model.Cat021) *orb.Point {
	position := orb.Point{track.Longitude, track.Latitude}
	shortest := maxDetour
	var destination *orb.Point

	for i := 0; i+1 < len(route); i++ {
		from, knownFrom := airportPositions[route[i]]
		to, knownTo := airportPositions[route[i+1]]

		if !knownFrom || !knownTo || math.Abs(math.Remainder(geo.Bearing(position, to)-float64(*track.Heading), 360)) > 90 {
			continue
		}

		detour := (geo.Distance(from, position) + geo.Distance(position, to)) / (geo.Distance(from, to) + detourMargin)
		if detour < shortest {
			shortest, destination = detour, &to
		}
	}

	return destination
}

// timeTo returns how long an aircraft still flies, like the arrival time in the frontend (flightTimes.ts).
func timeTo(destination orb.Point, track model.Cat021) time.Duration {
	left := geo.Distance(orb.Point{track.Longitude, track.Latitude}, destination)
	cruise := left / (float64(*track.Speed) * metersPerSecondPerKnot)

	return time.Duration(cruise*float64(time.Second)) + time.Duration(min(left/approachStart, 1)*float64(approachDelay))
}
