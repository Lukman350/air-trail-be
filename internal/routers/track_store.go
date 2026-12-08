package routers

import (
	"air-trail-backend/internal/api"
	"sync"
	"time"
)

// Older positions are hidden. Keep in sync with getMaxPositionAge in the frontend's aircraftInterpolator.ts.
const (
	maxTrackAge = 2 * time.Minute
	// Below 3,000 ft reports come every few seconds, so silence means the aircraft landed.
	maxLowTrackAge = 20 * time.Second
	lowFlightLevel = 30
	// The ground radar takes over once Cat021 is silent this long, as it is after landing.
	// Near the airport Cat021 reports every 6 seconds.
	groundRadarDelay = 8 * time.Second
)

func maxAge(track api.Cat021) time.Duration {
	// The ground radar reports parked aircraft less often, until upstream deletes them.
	if track.OnGround {
		return maxTrackAge
	}
	if track.FlightLevel == nil || *track.FlightLevel < lowFlightLevel {
		return maxLowTrackAge
	}
	return maxTrackAge
}

func isGroundRadar(track api.Cat021) bool {
	return track.AsterixType != nil && *track.AsterixType == "Cat062"
}

// trackStore holds the newest track of each aircraft. Several sensors can report one aircraft.
type trackStore struct {
	lock   sync.Mutex
	tracks map[string]api.Cat021
}

func (s *trackStore) update(track api.Cat021) {
	s.lock.Lock()
	defer s.lock.Unlock()

	known, ok := s.tracks[*track.IcaoAddress]

	if track.IsDelete() {
		// Another sensor may still see the aircraft.
		sameTrack := ok && known.SystemTrackID != nil && track.SystemTrackID != nil && *known.SystemTrackID == *track.SystemTrackID

		if !sameTrack {
			return
		}
	} else if ok {
		newest := known.PositionTime

		if isGroundRadar(track) && !isGroundRadar(known) {
			newest = newest.Add(groundRadarDelay)
		}

		if !track.PositionTime.After(newest) {
			return
		}
	}

	s.tracks[*track.IcaoAddress] = track
}

// snapshot returns the live tracks and forgets old ones. A deleted track is returned once.
func (s *trackStore) snapshot() []api.Cat021 {
	s.lock.Lock()
	defer s.lock.Unlock()

	now := time.Now().UTC()
	tracks := make([]api.Cat021, 0, len(s.tracks))

	for address, track := range s.tracks {
		isOld := now.Sub(track.PositionTime) > maxAge(track)

		if isOld || track.IsDelete() {
			delete(s.tracks, address)
		}

		if !isOld {
			track.UpdateTimestamp = &now
			tracks = append(tracks, track)
		}
	}

	return tracks
}
