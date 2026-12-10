package flightpath

import (
	"testing"
	"time"
)

func TestNeedsPoint(t *testing.T) {
	start := time.Now()
	last := Point{Time: start, Callsign: "GIA1", FlightLevel: 300, Speed: 450, Heading: 359}
	at := func(seconds int, change func(*Point)) Point {
		point := last
		point.Time = start.Add(time.Duration(seconds) * time.Second)
		change(&point)
		return point
	}

	for name, test := range map[string]struct {
		point Point
		want  bool
	}{
		"straight and level":         {at(55, func(*Point) {}), false},
		"one minute":                 {at(60, func(*Point) {}), true},
		"small turn across north":    {at(5, func(p *Point) { p.Heading = 1 }), false},
		"turn":                       {at(5, func(p *Point) { p.Heading = 2 }), true},
		"climb":                      {at(5, func(p *Point) { p.FlightLevel = 305 }), true},
		"same report, changed value": {at(0, func(p *Point) { p.Heading = 90 }), false},
	} {
		if got := NeedsPoint(last, test.point); got != test.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestIsNewFlight(t *testing.T) {
	last := Point{Time: time.Now(), Callsign: "GIA1"}

	for name, test := range map[string]struct {
		point Point
		want  bool
	}{
		"same flight":      {Point{Time: last.Time.Add(time.Minute), Callsign: "GIA1"}, false},
		"missing callsign": {Point{Time: last.Time.Add(time.Minute)}, false},
		"other callsign":   {Point{Time: last.Time.Add(time.Minute), Callsign: "GIA2"}, true},
		"long gap":         {Point{Time: last.Time.Add(2 * time.Hour), Callsign: "GIA1"}, true},
		"parked":           {Point{Time: last.Time.Add(30 * time.Minute), Callsign: "GIA1"}, true},
		"lost signal":      {Point{Time: last.Time.Add(30 * time.Minute), Callsign: "GIA1", FlightLevel: 300}, false},
	} {
		if got := IsNewFlight(last, test.point); got != test.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestLatestFlight(t *testing.T) {
	start := time.Now()

	for name, test := range map[string]struct {
		callsigns []string
		want      int
	}{
		"no points":                    {nil, 0},
		"one flight":                   {[]string{"", "GIA1", "", "GIA1", ""}, 0},
		"takeoff without callsign":     {[]string{"GIA1", "GIA1", "", "", "GIA2"}, 2},
		"three flights, only the last": {[]string{"GIA1", "GIA2", "GIA3", "GIA3"}, 2},
		"no callsign known at the end": {[]string{"GIA1", "GIA2", ""}, 1},
	} {
		var points []Point

		for i, callsign := range test.callsigns {
			points = append(points, Point{Time: start.Add(time.Duration(i) * time.Minute), Callsign: callsign})
		}

		if got := LatestFlight(points); got != test.want {
			t.Errorf("%s: got %d, want %d", name, got, test.want)
		}
	}
}

func TestFlightStarts(t *testing.T) {
	start := time.Now()
	at := func(minutes int, flightLevel float32) Point {
		return Point{Time: start.Add(time.Duration(minutes) * time.Minute), Callsign: "GIA1", FlightLevel: flightLevel}
	}
	// Two flights a day apart, and a gap of 30 minutes in cruise that is not a landing
	points := []Point{at(0, 50), at(1, 300), at(31, 300), at(60, 50), at(24*60, 50), at(24*60+5, 200)}

	if got := FlightStarts(points); len(got) != 2 || got[0] != 0 || got[1] != 4 {
		t.Errorf("FlightStarts = %v, want [0 4]", got)
	}
}
