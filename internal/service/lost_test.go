package service

import (
	"air-trail-backend/internal/asmgcs"
	"air-trail-backend/internal/model"
	"testing"
	"time"

	"github.com/paulmach/orb"
)

func flying(level, speed, heading float32, at time.Time) model.Cat021 {
	return model.Cat021{IcaoAddress: text("8a0001"), SystemTrackID: text("a"), AsterixType: text("Cat021"), FlightLevel: &level, Speed: &speed, Heading: &heading, PositionTime: at}
}

func TestLostAircraftStayInTheStore(t *testing.T) {
	for name, test := range map[string]struct {
		track model.Cat021
		age   time.Duration
		want  bool
	}{
		"high":               {flying(350, 450, 0, time.Time{}), 29 * time.Minute, true},
		"high, long ago":     {flying(350, 450, 0, time.Time{}), 31 * time.Minute, false},
		"low":                {flying(80, 250, 0, time.Time{}), 3 * time.Minute, false},
		"a test transponder": {flying(680, 0, 0, time.Time{}), 3 * time.Minute, false},
	} {
		store := trackStore{tracks: map[string]model.Cat021{}, groundUpdates: map[string]time.Time{}, headings: asmgcs.Headings{}, radarOffsets: map[string]map[string]orb.Point{}, courses: map[string]course{}}
		test.track.PositionTime = time.Now().Add(-test.age)
		store.update(test.track)

		// Upstream deletes a track soon after its last report, also when the aircraft comes back
		deleted := test.track
		deleted.UpdateDelete = text("DELETE")
		deleted.PositionTime = deleted.PositionTime.Add(time.Second)
		if test.want {
			store.update(deleted)
		}

		if tracks := store.snapshot(); (len(tracks) == 1 && !tracks[0].IsDelete()) != test.want {
			t.Errorf("%s: got %+v", name, tracks)
		}
	}
}

// QFA37 (2026-12-24): after a restart radar was silent, and upstream still listed ADS-B from 8 minutes earlier.
func TestRestartDoesNotMoveAircraftBack(t *testing.T) {
	now := time.Now().Round(time.Millisecond)
	stored := func(address string, level float32) model.TrackPoint {
		return model.TrackPoint{IcaoAddress: address, Time: now.Add(-time.Minute), Latitude: 1.17, Longitude: 105.1, FlightLevel: level, Speed: 330, Heading: 317}
	}
	tracking := NewTracking(nil, nil, &savedPoints{recent: []model.TrackPoint{stored("8a0001", 195), stored("8a0002", 20)}}, nil, nil)
	tracking.live.restore(tracking.recentManeuvers(now))

	tracking.live.update(flying(322, 445, 287, now.Add(-8*time.Minute)))

	// Not the low one: it may have landed
	if tracks := tracking.live.snapshot(); len(tracks) != 1 || *tracks[0].FlightLevel != 195 || tracks[0].Latitude != 1.17 {
		t.Fatalf("got %+v, want the stored position", tracks)
	}

	// Radar does not have to wait, and a report of the same moment brings the squawk
	radar := flying(195, 330, 317, now.Add(-time.Minute))
	radar.AsterixType, radar.Mode3A = text("Cat048"), text("1350")
	tracking.live.update(radar)

	if tracks := tracking.live.snapshot(); len(tracks) != 1 || textOf(tracks[0].Mode3A) != "1350" {
		t.Errorf("got %+v, want the radar report", tracks)
	}
}

func TestWithoutLanded(t *testing.T) {
	seen := at(12, 0)
	// Points every 30 seconds until the aircraft is lost, with the change of level and heading a minute
	path := func(minutes int, level, climb, turn float32) *recentPath {
		path := &recentPath{}
		for i := -2 * minutes; i <= 0; i++ {
			path.points = append(path.points, model.TrackPoint{Time: seen.Add(time.Duration(i) * 30 * time.Second), FlightLevel: level + climb*float32(i)/2, Heading: 90 + turn*float32(i)/2})
		}
		return path
	}
	holding := path(10, 200, 0, 0)
	holding.holding = seen.Add(-2 * time.Minute)
	later := path(10, 350, 0, 0)
	later.points = append(later.points, model.TrackPoint{Time: seen.Add(time.Minute), FlightLevel: 80})

	for name, test := range map[string]struct {
		path            *recentPath
		level           float32
		lost            time.Duration
		shown, circling bool
	}{
		"cruise":                     {path(10, 350, 0, 0), 350, 9 * time.Minute, true, false},
		"climbing":                   {path(10, 150, 20, 0), 150, 9 * time.Minute, true, false},
		"descending, still high":     {path(10, 200, -20, 0), 200, 4 * time.Minute, true, false},
		"descending, low by now":     {path(10, 200, -20, 0), 200, 6 * time.Minute, false, false},
		"descending, but still seen": {path(10, 101, -20, 0), 101, time.Minute, true, false},
		"turning":                    {path(10, 200, 0, 90), 200, 3 * time.Minute, true, true},
		"straight leg of a holding":  {holding, 200, 3 * time.Minute, true, true},
		"just appeared":              {path(1, 350, 0, 0), 350, 3 * time.Minute, false, false},
		"never stored":               {nil, 350, 3 * time.Minute, false, false},
		"seen later than this":       {later, 350, 3 * time.Minute, false, false},
	} {
		paths := maneuvers{}
		if test.path != nil {
			paths["8a0001"] = test.path
		}

		tracks := paths.withoutLanded([]model.Cat021{flying(test.level, 400, 90, seen)}, seen.Add(test.lost))

		if (len(tracks) == 1) != test.shown || (len(tracks) == 1 && tracks[0].Circling != test.circling) {
			t.Errorf("%s: got %+v", name, tracks)
		}
	}
}

func TestFindDestinations(t *testing.T) {
	seen := at(12, 0)
	// Over the Java Sea on the way to the east, about 350 km from Surabaya: 25 minutes and the approach
	eastbound := func(callsign string) model.Cat021 {
		track := flying(350, 450, 100, seen)
		track.Callsign, track.Latitude, track.Longitude = &callsign, -6.6, 109.6
		return track
	}
	westbound := eastbound("GIA409")
	*westbound.Heading = 280

	tracking := NewTracking(nil, nil, nil, nil, NewRoutes(fakeRoutes{"GIA408": "WIII-WARR-WAMM", "GIA409": "WIII-WARR", "UAE358": "WIII-OMDB"}))

	for name, test := range map[string]struct {
		track    model.Cat021
		circling bool
		lost     time.Duration
		shown    bool
		to       string
	}{
		"to the next airport":    {eastbound("GIA408 "), false, 29 * time.Minute, true, "WARR"},
		"longer than 30 minutes": {eastbound("GIA408"), false, 31 * time.Minute, false, ""},
		"the other way":          {westbound, false, 9 * time.Minute, true, ""},
		"unknown route":          {eastbound("XXX999"), false, 11 * time.Minute, false, ""},
		"not on its route":       {eastbound("UAE358"), false, 9 * time.Minute, true, ""},
		"circling":               {eastbound("GIA408"), true, 9 * time.Minute, true, ""},
		"circling for long":      {eastbound("GIA408"), true, 11 * time.Minute, false, ""},
	} {
		path := &recentPath{}
		for i := -10; i <= 0; i++ {
			path.points = append(path.points, model.TrackPoint{Time: seen.Add(time.Duration(i) * time.Minute), FlightLevel: 350, Heading: *test.track.Heading})
		}
		if test.circling {
			path.holding = seen
		}
		paths, now := maneuvers{"8a0001": path}, seen.Add(test.lost)

		tracks := []model.Cat021{test.track}
		tracking.findDestinations(paths, tracks, now)
		tracks = paths.withoutLanded(tracks, now)

		if (len(tracks) == 1) != test.shown {
			t.Errorf("%s: got %d tracks", name, len(tracks))
			continue
		}
		if len(tracks) == 0 {
			continue
		}

		airport, known := airportPositions[test.to]
		if got := tracks[0].Destination; (got != nil) != known || (known && orb.Point(*got) != airport) {
			t.Errorf("%s: destination %v, want %s", name, got, test.to)
		}
	}
}

func TestTimeToArrival(t *testing.T) {
	track := flying(120, 300, 90, at(12, 0))
	track.Latitude, track.Longitude = -6.1, 106.2

	// 50 km: 5.4 minutes, and half of the approach
	if got := timeTo(airportPositions["WIII"], track); got < 11*time.Minute || got > 12*time.Minute {
		t.Errorf("got %v", got)
	}
}
