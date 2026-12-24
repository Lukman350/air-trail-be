package service

import (
	"air-trail-backend/internal/flightpath"
	"air-trail-backend/internal/model"
	"testing"
	"time"
)

// seen is a ground position near pier B of Soekarno-Hatta, at a time after 15:00.
func seen(clock string, latitude, longitude float64, speed float32) model.TrackPoint {
	offset, err := time.Parse("04:05", clock)
	if err != nil {
		panic(err)
	}
	return model.TrackPoint{Time: at(15, offset.Minute()).Add(time.Duration(offset.Second()) * time.Second), Latitude: latitude, Longitude: longitude, Speed: speed}
}

// LNI015 stood at its gate from 15:20:28, while the ground radar moved it up to 70 m (2026-12-11).
func parkedLNI015() []model.TrackPoint {
	return []model.TrackPoint{
		seen("20:05", -6.1336, 106.6570, 10.9), seen("20:10", -6.1335, 106.6572, 10.2), seen("20:16", -6.1334, 106.6573, 5.2),
		seen("20:22", -6.1332, 106.6572, 5), seen("20:28", -6.1331, 106.6571, 4.8),
		seen("23:34", -6.1330, 106.6571, 2.1), seen("24:46", -6.1328, 106.6570, 5.5), seen("25:10", -6.1331, 106.6571, 3.1),
		seen("26:40", -6.1327, 106.6569, 10.1), seen("27:34", -6.1331, 106.6571, 8.9), seen("31:45", -6.1325, 106.6569, 4), seen("32:57", -6.1328, 106.6570, 8.3),
	}
}

func TestCleanPathKeepsParkedAircraftInPlace(t *testing.T) {
	path := cleanPath(parkedLNI015())

	if len(path) < 5 {
		t.Fatalf("got %d points, want the way to the gate", len(path))
	}
	for _, point := range path[5:] {
		if point.Latitude != -6.1331 || point.Longitude != 106.6571 {
			t.Errorf("at %v moved to %v, %v", point.Time, point.Latitude, point.Longitude)
		}
	}
}

func TestCleanPathKeepsWayOutOfGate(t *testing.T) {
	path := cleanPath(append(parkedLNI015(),
		seen("50:00", -6.1331, 106.6571, 2), seen("50:30", -6.1334, 106.6573, 4), seen("51:00", -6.1337, 106.6570, 5), seen("51:30", -6.1342, 106.6562, 9)))

	want := []float64{-6.1331, -6.1334, -6.1337, -6.1342}
	if len(path) < len(want) {
		t.Fatalf("got %d points", len(path))
	}
	for i, point := range path[len(path)-len(want):] {
		if point.Latitude != want[i] {
			t.Errorf("point %d: got %v, want %v", i, point.Latitude, want[i])
		}
	}
}

func TestCleanPathDropsRadarPointWhenADSBReturns(t *testing.T) {
	// CTV915, 2026-12-11. The third point is from radar, 1.7 km off.
	points := []model.TrackPoint{
		{Time: at(15, 51), Latitude: -2.7118, Longitude: 104.8475, FlightLevel: 350, Speed: 464, Heading: 140},
		{Time: at(15, 52), Latitude: -2.8136, Longitude: 104.9313, FlightLevel: 350, Speed: 463, Heading: 140},
		{Time: at(15, 53), Latitude: -2.9606, Longitude: 105.0721, FlightLevel: 350, Speed: 479, Heading: 144},
		{Time: at(15, 53).Add(6 * time.Second), Latitude: -2.9675, Longitude: 105.0580, FlightLevel: 350, Speed: 461, Heading: 140},
	}

	if path := cleanPath(points); len(path) != 3 || path[2] != points[3] {
		t.Errorf("got %+v", path)
	}
}

type savedPoints struct{ saved, moved, recent []model.TrackPoint }

func (s *savedPoints) Save(points []model.TrackPoint) error {
	s.saved = append(s.saved, points...)
	return nil
}
func (s *savedPoints) Move(points []model.TrackPoint) error {
	s.moved = append(s.moved, points...)
	return nil
}
func (*savedPoints) DeleteBefore(time.Time) (int64, error) { return 0, nil }
func (s *savedPoints) Between(time.Time, time.Time, string) ([]model.TrackPoint, error) {
	return s.recent, nil
}
func (*savedPoints) LastHeadings(time.Time, float32) (map[string]float32, error) {
	return nil, nil
}

func TestStorePathPointsSkipsParkedJitter(t *testing.T) {
	store := &savedPoints{}
	tracking := NewTracking(nil, nil, store, nil, nil)
	stored, parked := map[string]flightpath.Point{}, map[string]*parking{}

	for _, point := range parkedLNI015() {
		tracks := []model.Cat021{{IcaoAddress: text("8a097c"), PositionTime: point.Time, Latitude: point.Latitude, Longitude: point.Longitude, Speed: &point.Speed, OnGround: true}}
		tracking.storePathPoints(tracks, stored, parked)

		if isFar := distanceBetween(point, parkedLNI015()[4]) > standingRadius; point.Time.After(at(15, 21)) && isFar != (tracks[0].PathTimeMs == 0) {
			t.Errorf("at %v: path time %d", point.Time, tracks[0].PathTimeMs)
		}
	}

	for _, point := range store.saved {
		if point.Time.After(at(15, 21)) && point.Latitude != -6.1331 {
			t.Errorf("saved %v at %v", point.Latitude, point.Time)
		}
	}
}
