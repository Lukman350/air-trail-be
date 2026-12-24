package service

import (
	"air-trail-backend/internal/asmgcs"
	"air-trail-backend/internal/model"
	"math"
	"sync"
	"time"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geo"
)

// Older positions are hidden, unless canBeLost. Keep in sync with getMaxPositionAge in the frontend's interpolator.ts.
const (
	maxTrackAge = 2 * time.Minute
	// Below 3,000 ft reports come every few seconds, so silence means the aircraft landed.
	maxLowTrackAge = 20 * time.Second
	lowFlightLevel = 30
	// The ground radar takes over once Cat021 is silent this long, as it is after landing.
	// Near the airport Cat021 reports every 6 seconds.
	groundRadarDelay = 8 * time.Second
	// Radar is the least precise. Each radar has its own error, so switching between them waits as long.
	radarDelay = 30 * time.Second
	// A radar's offset is measured against a position at most this old, because it is predicted in a straight line.
	maxOffsetGap = 10 * time.Second
	// Metres. Radars are up to 8 km off (2026-12-11); more is a plot of something else.
	maxRadarOffset = 10_000
	// How much of a new measurement goes into the offset. A single plot can be 2 km off.
	offsetWeight = 0.2
	// While radar sees an aircraft within this many metres and degrees of its last ADS-B course, it flies on
	// along that course, which is more precise than the radar (measured next to ADS-B, 2026-12-11).
	maxCourseError = 1500
	maxCourseTurn  = 15
	maxCourseAge   = 5 * time.Minute
	// Off course for this long before it counts, because a radar's first estimates can be 15° and 100 kt off.
	courseDoubt = 10 * time.Second

	metersPerSecondPerKnot = 0.514444
)

func maxAge(track model.Cat021) time.Duration {
	// The ground radar reports parked aircraft less often, until upstream deletes them.
	if track.OnGround {
		return maxTrackAge
	}
	if track.FlightLevel == nil || *track.FlightLevel < lowFlightLevel {
		return maxLowTrackAge
	}
	if canBeLost(track) {
		return maxLostAge
	}
	return maxTrackAge
}

// takeoverDelay returns how long known must be silent before track may replace it.
func takeoverDelay(track, known model.Cat021) time.Duration {
	source, knownSource := textOf(track.AsterixType), textOf(known.AsterixType)

	switch {
	case knownSource == "":
		// From restore: a report of the same moment knows more, such as the squawk
		return -time.Millisecond
	case source == "Cat048" && (knownSource != "Cat048" || textOf(track.SacSicName) != textOf(known.SacSicName)):
		return radarDelay
	case source == "Cat062" && knownSource == "Cat021":
		return groundRadarDelay
	}
	return 0
}

func textOf(text *string) string {
	if text == nil {
		return ""
	}
	return *text
}

// trackStore holds the newest track of each aircraft. Several sensors can report one aircraft.
type trackStore struct {
	lock   sync.Mutex
	tracks map[string]model.Cat021
	// When each ground radar track last changed
	groundUpdates map[string]time.Time
	// Kept after a track is gone, because a parked aircraft can be silent for long
	headings asmgcs.Headings
	// Degrees (longitude, latitude) to add to each radar's positions, by aircraft and radar
	radarOffsets map[string]map[string]orb.Point
	// The last track of each aircraft that is not from radar, until radar sees it leave that course
	courses map[string]course
}

// course is a precise track that the aircraft is thought to follow still.
type course struct {
	track model.Cat021
	// When radar first saw the aircraft off this course; zero while it is on it
	leftAt time.Time
}

// predict returns where a track with a speed and heading is at a time, flying straight on.
func predict(track model.Cat021, at time.Time) orb.Point {
	moved := float64(*track.Speed) * metersPerSecondPerKnot * at.Sub(track.PositionTime).Seconds()

	return geo.PointAtBearingAndDistance(orb.Point{track.Longitude, track.Latitude}, float64(*track.Heading), moved)
}

// correctRadar moves a radar track to where the other sources see the aircraft. Each radar is up to a
// few km off, so without this an aircraft slides sideways whenever radar takes over or ADS-B returns.
// The offset is measured while the other source is still live, long before the takeover.
func (s *trackStore) correctRadar(track *model.Cat021, known model.Cat021) {
	if textOf(track.AsterixType) != "Cat048" {
		return
	}

	address, radar := *track.IcaoAddress, textOf(track.SacSicName)
	position := orb.Point{track.Longitude, track.Latitude}
	isOther := textOf(known.AsterixType) != "Cat048" || textOf(known.SacSicName) != radar
	gap := track.PositionTime.Sub(known.PositionTime)

	if isOther && gap.Abs() <= maxOffsetGap && known.Speed != nil && known.Heading != nil {
		expected := predict(known, track.PositionTime)

		if geo.Distance(expected, position) <= maxRadarOffset {
			if s.radarOffsets[address] == nil {
				s.radarOffsets[address] = make(map[string]orb.Point)
			}

			measured := orb.Point{expected[0] - position[0], expected[1] - position[1]}
			if before, ok := s.radarOffsets[address][radar]; ok {
				measured[0] = before[0] + (measured[0]-before[0])*offsetWeight
				measured[1] = before[1] + (measured[1]-before[1])*offsetWeight
			}
			s.radarOffsets[address][radar] = measured
		}
	}

	offset := s.radarOffsets[address][radar]
	track.Longitude += offset[0]
	track.Latitude += offset[1]
	track.Coordinates = &[2]float64{track.Longitude, track.Latitude}
	track.RadarOffset = &[2]float64{offset[0], offset[1]}
}

// followCourse puts a radar track on the aircraft's last ADS-B course, as long as radar does not see it leave that.
func (s *trackStore) followCourse(track *model.Cat021) {
	address := *track.IcaoAddress

	if textOf(track.AsterixType) != "Cat048" {
		if track.Speed != nil && track.Heading != nil && !track.OnGround && !track.IsDelete() {
			s.courses[address] = course{track: *track}
		}
		return
	}

	known, ok := s.courses[address]

	if !ok || track.Speed == nil || track.Heading == nil {
		return
	}

	expected := predict(known.track, track.PositionTime)
	turn := math.Abs(math.Remainder(float64(*track.Heading-*known.track.Heading), 360))
	isOff := turn > maxCourseTurn || geo.Distance(expected, orb.Point{track.Longitude, track.Latitude}) > maxCourseError

	switch {
	case !isOff:
		known.leftAt = time.Time{}
	case known.leftAt.IsZero():
		known.leftAt = track.PositionTime
	}

	if track.PositionTime.Sub(known.track.PositionTime) > maxCourseAge || (isOff && track.PositionTime.Sub(known.leftAt) >= courseDoubt) {
		delete(s.courses, address)
		return
	}

	s.courses[address] = known

	track.Longitude, track.Latitude = expected[0], expected[1]
	track.Coordinates = &[2]float64{track.Longitude, track.Latitude}
	track.Speed, track.Heading = known.track.Speed, known.track.Heading
}

func (s *trackStore) update(track model.Cat021) {
	s.lock.Lock()
	defer s.lock.Unlock()

	known, ok := s.tracks[*track.IcaoAddress]

	s.correctRadar(&track, known)

	if track.IsDelete() {
		// Another sensor may still see the aircraft.
		sameTrack := ok && known.SystemTrackID != nil && track.SystemTrackID != nil && *known.SystemTrackID == *track.SystemTrackID

		// Upstream deletes many tracks seconds after a report, and most of those aircraft come back
		if !sameTrack || canBeLost(known) {
			return
		}
	} else if ok && !track.PositionTime.After(known.PositionTime.Add(takeoverDelay(track, known))) {
		return
	}

	s.followCourse(&track)

	// The first ADS-B report after takeoff often has no speed yet. Without one, clients stop the aircraft in the air.
	if ok && track.Speed == nil && track.Heading == nil {
		track.Speed, track.Heading = known.Speed, known.Heading
	}

	// Aircraft in the air are stored too: after landing, one may stop before the ground radar sees it move.
	if track.Speed != nil && track.Heading != nil && !track.IsDelete() {
		heading, known := s.headings.Moved(*track.IcaoAddress, *track.Speed, *track.Heading)

		// Without a known heading there is none: clients keep the one they draw.
		if track.OnGround && !known {
			track.Heading = nil
		} else if track.OnGround {
			track.Heading = &heading
		}
	}

	s.tracks[*track.IcaoAddress] = track

	if textOf(track.AsterixType) == "Cat062" {
		s.groundUpdates[*track.IcaoAddress] = time.Now()
	} else {
		delete(s.groundUpdates, *track.IcaoAddress)
	}
}

// groundSince returns the ground radar tracks that changed after start. Deleted tracks wait for snapshot.
func (s *trackStore) groundSince(start time.Time) []model.Cat021 {
	s.lock.Lock()
	defer s.lock.Unlock()

	now := time.Now().UTC()
	var tracks []model.Cat021

	for address, updated := range s.groundUpdates {
		if track := s.tracks[address]; !updated.Before(start) && !track.IsDelete() {
			track.UpdateTimestamp = &now
			tracks = append(tracks, track)
		}
	}

	return tracks
}

// snapshot returns the live tracks and forgets old ones. A deleted track is returned once.
func (s *trackStore) snapshot() []model.Cat021 {
	s.lock.Lock()
	defer s.lock.Unlock()

	now := time.Now().UTC()
	tracks := make([]model.Cat021, 0, len(s.tracks))

	for address, track := range s.tracks {
		age := now.Sub(track.PositionTime)
		isOld := age > maxAge(track)

		// A landed aircraft is remembered longer than it is shown, so radar does not bring it back at once.
		if age > max(maxTrackAge, maxAge(track)) || track.IsDelete() {
			delete(s.tracks, address)
			delete(s.groundUpdates, address)
		}
		// A lost aircraft comes back elsewhere, where the radar is off by another distance
		if age > maxTrackAge || track.IsDelete() {
			delete(s.radarOffsets, address)
			delete(s.courses, address)
		}

		if !isOld {
			track.UpdateTimestamp = &now
			tracks = append(tracks, track)
		}
	}

	return tracks
}
