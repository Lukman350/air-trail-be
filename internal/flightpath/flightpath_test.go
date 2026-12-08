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
	} {
		if got := IsNewFlight(last, test.point); got != test.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
