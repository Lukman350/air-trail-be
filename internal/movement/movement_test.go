package movement

import (
	"air-trail-backend/internal/model"
	"math"
	"testing"
	"time"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geo"
)

var start = time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)

type row struct {
	seconds              int
	lon, lat             float64
	level, speed, course float32
}

func path(rows []row) []model.TrackPoint {
	points := make([]model.TrackPoint, len(rows))
	for i, r := range rows {
		points[i] = model.TrackPoint{Time: start.Add(time.Duration(r.seconds) * time.Second), Longitude: r.lon, Latitude: r.lat, FlightLevel: r.level, Speed: r.speed, Heading: r.course}
	}
	return points
}

// Approaches at Soekarno-Hatta, as stored
var (
	// GIA647, 2026-12-10: broke off at 450 ft
	brokenOff = []row{
		{0, 106.5539, -6.1498, 21.25, 190, 67}, {27, 106.5753, -6.1413, 16.25, 176, 68}, {61, 106.601, -6.1312, 10.75, 171, 69},
		{95, 106.6249, -6.1216, 5, 167, 64}, {101, 106.6291, -6.1197, 4.5, 171, 67}, {136, 106.6563, -6.1088, 10.75, 191, 63},
		{141, 106.66, -6.1061, 12, 198, 48}, {152, 106.6653, -6.0975, 15.75, 199, 22}, {180, 106.6699, -6.0705, 23.75, 223, 7},
	}
	// AXM351, 2026-12-24: landed on 24 and taxied to its stand
	landed = []row{
		{0, 106.7428, -6.0746, 15.75, 141, 248}, {46, 106.7147, -6.0858, 10.25, 141, 248}, {92, 106.6869, -6.097, 5, 139, 248},
		{139, 106.6585, -6.1084, 1, 118, 248}, {157, 106.653, -6.1106, 2, 61, 249}, {175, 106.6498, -6.1119, 0, 36, 248},
		{207, 106.6471, -6.1142, 0, 21, 215}, {241, 106.6482, -6.1154, 0, 12, 67}, {301, 106.6516, -6.1157, 0, 11, 170},
		{349, 106.65, -6.1175, 0, 12, 214}, {409, 106.6516, -6.1179, 0, 12, 71},
	}
	// SVA821, 2026-12-24: from the queue onto 25R
	departed = []row{
		{0, 106.6687, -6.1111, 0, 3, 72}, {94, 106.6696, -6.1107, 0, 4, 69}, {118, 106.6698, -6.11, 0, 8, 347},
		{154, 106.6685, -6.1091, 0, 8, 287}, {257, 106.668, -6.1094, 0, 4, 247}, {268, 106.6664, -6.11, 0, 42, 248},
		{274, 106.6644, -6.1108, 1.75, 78, 248}, {285, 106.6592, -6.1129, 1.5, 123, 248}, {302, 106.6475, -6.1176, 2, 180, 248},
		{322, 106.6315, -6.1239, 8.25, 187, 248}, {338, 106.6186, -6.129, 14.75, 188, 249}, {391, 106.5729, -6.1193, 23.75, 236, 294},
	}
)

func TestFind(t *testing.T) {
	for name, test := range map[string]struct {
		rows   []row
		kind   Kind
		runway string
	}{
		"broken off approach": {brokenOff, GoAround, "06"},
		"landing":             {landed, Landing, "24"},
		"takeoff":             {departed, Takeoff, "25R"},
		// ADS-B is often lost before the runway
		"approach lost at 500 ft": {landed[:3], Landing, "24"},
	} {
		found := Find(path(test.rows), start.Add(time.Hour))
		if len(found) != 1 || found[0].Kind != test.kind || found[0].Runway != test.runway || found[0].Airport != "WIII" {
			t.Errorf("%s: got %+v, want one %s on %s", name, found, test.kind, test.runway)
		}
	}

	if found := Find(path(landed[:3]), start.Add(2*time.Minute)); len(found) != 0 {
		t.Errorf("still approaching: got %+v", found)
	}
}

func TestTaxiTime(t *testing.T) {
	for name, test := range map[string]struct {
		rows     []row
		from, to time.Duration
		want     time.Duration
		ok       bool
	}{
		// Until it came within 100 m of its stand
		"to the stand":                {landed, -time.Hour, time.Hour, 174 * time.Second, true},
		"still taxiing":               {landed, -time.Hour, 8 * time.Minute, 0, false},
		"from the stand":              {departed, -time.Hour, time.Hour, 174 * time.Second, true},
		"not seen from the beginning": {departed, -time.Minute, time.Hour, 0, false},
	} {
		points := path(test.rows)
		found := Find(points, start.Add(time.Hour))
		if len(found) != 1 {
			t.Fatalf("%s: %+v", name, found)
		}
		if got, ok := found[0].TaxiTime(points, start.Add(test.from), start.Add(test.to)); got != test.want || ok != test.ok {
			t.Errorf("%s: got %v %v, want %v %v", name, got, ok, test.want, test.ok)
		}
	}
}

// fly makes a point every 10 s, turning by the given degrees in each step.
func fly(level float32, turns ...float32) []model.TrackPoint {
	position, heading := orb.Point{106.86, -5.38}, float32(90)
	points := make([]model.TrackPoint, len(turns))
	for i, turn := range turns {
		heading = float32(math.Mod(float64(heading+turn+360), 360))
		position = geo.PointAtBearingAndDistance(position, float64(heading), 1100)
		points[i] = model.TrackPoint{Time: start.Add(time.Duration(i) * 10 * time.Second), Longitude: position.Lon(), Latitude: position.Lat(), FlightLevel: level, Speed: 220, Heading: heading}
	}
	return points
}

func climb(points []model.TrackPoint) []model.TrackPoint {
	for i := range points {
		points[i].FlightLevel += float32(3 * i)
	}
	return points
}

func repeat(turn float32, times int) []float32 {
	turns := make([]float32, times)
	for i := range turns {
		turns[i] = turn
	}
	return turns
}

func TestIsHolding(t *testing.T) {
	leg := repeat(0, 6)
	turn := repeat(30, 6)
	lap := append(append(append(append([]float32{}, leg...), turn...), leg...), turn...)
	left := append(append([]float32{}, lap...), repeat(0, 16)...)

	for name, test := range map[string]struct {
		points []model.TrackPoint
		want   bool
	}{
		"a lap":                       {fly(150, lap...), true},
		"half a lap":                  {fly(150, lap[:14]...), false},
		"the second turn, up high":    {fly(150, lap[:21]...), true},
		"the second turn, low":        {fly(80, lap[:21]...), false},
		"a climbing turn":             {climb(fly(110, lap[:21]...)), false},
		"left the holding":            {fly(150, left...), false},
		"turns that cancel out":       {fly(150, append(repeat(30, 6), repeat(-30, 6)...)...), false},
		"low circuits at an airfield": {fly(20, lap...), false},
		"no points":                   {nil, false},
	} {
		if got := IsHolding(test.points); got != test.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}

func TestArea(t *testing.T) {
	area, level, ok := Area("WIII")
	if !ok || !area.Contains(orb.Point{106.55, -6.15}) || area.Contains(orb.Point{107.5, -6.9}) || level < 60 {
		t.Errorf("Area(WIII) = %v %v %v", area, level, ok)
	}
	if _, _, ok := Area("XXXX"); ok {
		t.Error("Area(XXXX) exists")
	}
}
