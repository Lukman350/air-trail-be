package service

import (
	"air-trail-backend/internal/model"
	"math"
	"testing"
	"time"
)

func TestFillGaps(t *testing.T) {
	// TGW157 turned in a holding while this server restarted (2026-12-24)
	before := model.TrackPoint{Time: at(9, 39).Add(12 * time.Second), Latitude: 1.92297, Longitude: 104.19776, FlightLevel: 200, Speed: 350, Heading: 65}
	after := model.TrackPoint{Time: at(9, 40).Add(4 * time.Second), Latitude: 1.99273, Longitude: 104.24114, FlightLevel: 200, Speed: 350, Heading: 14}

	path := fillGaps([]model.TrackPoint{before, after})

	if len(path) < 10 || path[0] != before || path[len(path)-1] != after {
		t.Fatalf("got %d points: %+v", len(path), path)
	}
	for i, point := range path[1:] {
		if turn := math.Abs(math.Remainder(float64(point.Heading-path[i].Heading), 360)); turn > 12 || !point.Time.After(path[i].Time) {
			t.Errorf("point %d turns %.0f degrees at %v", i+1, turn, point.Time)
		}
	}

	change := func(change func(*model.TrackPoint)) model.TrackPoint {
		point := after
		change(&point)
		return point
	}
	for name, next := range map[string]model.TrackPoint{
		"small turn":           change(func(p *model.TrackPoint) { p.Heading = 55 }),
		"no gap":               change(func(p *model.TrackPoint) { p.Time = before.Time.Add(10 * time.Second) }),
		"too long to guess":    change(func(p *model.TrackPoint) { p.Time = before.Time.Add(5 * time.Minute) }),
		"a lap in between":     change(func(p *model.TrackPoint) { p.Time = before.Time.Add(3 * time.Minute) }),
		"landed":               change(func(p *model.TrackPoint) { p.Speed = 20 }),
		"position far too far": change(func(p *model.TrackPoint) { p.Latitude = 3 }),
	} {
		if path := fillGaps([]model.TrackPoint{before, next}); len(path) != 2 {
			t.Errorf("%s: got %d points", name, len(path))
		}
	}
}
