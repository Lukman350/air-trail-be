package service

import (
	"air-trail-backend/internal/asmgcs"
	"air-trail-backend/internal/model"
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
	// Radar is the least precise
	radarDelay = 30 * time.Second
	// Metres that radar and ADS-B may be apart; more is a plot of something else
	maxRadarError = 10_000
	// Knots, with a jet stream behind it
	maxAircraftSpeed = 1000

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
	case source == "Cat048" && knownSource != "Cat048":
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
}

// isElsewhere tells whether a radar shows an aircraft where it cannot have flown to since ADS-B saw it. Bali placed
// VJC92 290 km away for a few plots (2026-12-24).
func isElsewhere(track, known model.Cat021) bool {
	if textOf(track.AsterixType) != "Cat048" || textOf(known.AsterixType) != "Cat021" {
		return false
	}

	flown := maxAircraftSpeed * metersPerSecondPerKnot * track.PositionTime.Sub(known.PositionTime).Abs().Seconds()

	return geo.Distance(orb.Point{track.Longitude, track.Latitude}, orb.Point{known.Longitude, known.Latitude}) > maxRadarError+flown
}

func (s *trackStore) update(track model.Cat021) {
	s.lock.Lock()
	defer s.lock.Unlock()

	known, ok := s.tracks[*track.IcaoAddress]

	if ok && isElsewhere(track, known) {
		return
	}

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

		if !isOld {
			track.UpdateTimestamp = &now
			tracks = append(tracks, track)
		}
	}

	return tracks
}
