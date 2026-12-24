package service

import (
	"air-trail-backend/internal/model"
	"log"
	"math"
	"slices"
	"strings"
	"time"
)

// An aircraft that no sensor sees any more is still flying when it was high and fast, so it stays on the map for a
// while and clients draw where it should be. Measured on gaps in four days of track_points (2026-12-24).
const (
	// Clients draw it flying straight on for 10 minutes, which is 2 km off after 3 to 5 minutes and 11 km after 5 to
	// 10 (median), and then on to its destination: 31 km after 20 to 30. Of the aircraft that came back within 5
	// hours, 95% did so within this time.
	maxLostAge = 30 * time.Minute
	// Without a destination, or when circling
	maxAimlessAge = 10 * time.Minute
	// Lower down, half of the aircraft turn within 3 minutes, or land and switch off their transponder
	minLostLevel = 100
	// Knots
	minLostSpeed = 100
	// Seen shorter than this, it may be an error of a radar
	minSeen = 2 * time.Minute

	// An aircraft that turned this many degrees in turnWindow, or was seen holding in holdingDoubt, flies on in a
	// circle. Where it was last seen is then nearer to where it comes back than the way straight on.
	circlingTurn = 80
	turnWindow   = 90 * time.Second
	holdingDoubt = 5 * time.Minute
	// The climb rate is measured over this long, and at least over minClimbTime
	climbWindow  = 2 * time.Minute
	minClimbTime = 20 * time.Second
)

// canBeLost tells whether an aircraft flies on when its reports stop.
func canBeLost(track model.Cat021) bool {
	return !track.OnGround && !track.Vehicle && track.Heading != nil &&
		track.FlightLevel != nil && *track.FlightLevel >= minLostLevel &&
		track.Speed != nil && *track.Speed >= minLostSpeed
}

// restore puts the aircraft that were high in the air before a restart back where they were last stored. Upstream may
// list an older position of them, or none.
func (s *trackStore) restore(recent maneuvers) {
	for address, path := range recent {
		point := path.points[len(path.points)-1]
		track := model.Cat021{
			IcaoAddress:  &address,
			Callsign:     &point.Callsign,
			FlightLevel:  &point.FlightLevel,
			Speed:        &point.Speed,
			Heading:      &point.Heading,
			Latitude:     point.Latitude,
			Longitude:    point.Longitude,
			Coordinates:  &[2]float64{point.Longitude, point.Latitude},
			PositionTime: point.Time,
		}

		if canBeLost(track) {
			s.tracks[address] = track
		}
	}
}

// since returns the first point of the last while before a time, nil without one.
func (p *recentPath) since(at time.Time, while time.Duration) *model.TrackPoint {
	for i, point := range p.points {
		if at.Sub(point.Time) <= while {
			return &p.points[i]
		}
	}
	return nil
}

func (p *recentPath) isCircling(track model.Cat021) bool {
	if track.PositionTime.Sub(p.holding) < holdingDoubt {
		return true
	}

	before := p.since(track.PositionTime, turnWindow)

	return before != nil && track.Heading != nil && math.Abs(math.Remainder(float64(*track.Heading-before.Heading), 360)) >= circlingTurn
}

// isDown tells whether a lost aircraft that was descending is low by now, and has perhaps landed.
func (p *recentPath) isDown(track model.Cat021, now time.Time) bool {
	before := p.since(track.PositionTime, climbWindow)
	if before == nil {
		return false
	}

	elapsed := track.PositionTime.Sub(before.Time)
	descent := float64(before.FlightLevel - *track.FlightLevel)
	if elapsed < minClimbTime || descent <= 0 {
		return false
	}

	return float64(*track.FlightLevel)-descent*float64(now.Sub(track.PositionTime))/float64(elapsed) < minLostLevel
}

// maxAge returns how long a lost aircraft is worth showing: until it arrives, at most maxLostAge.
func (p *recentPath) maxAge(track model.Cat021) time.Duration {
	if p.destination == nil || track.Circling {
		return maxAimlessAge
	}
	return min(maxLostAge, timeTo(*p.destination, track))
}

func isLost(track model.Cat021, now time.Time) bool {
	return !track.IsDelete() && !track.OnGround && now.Sub(track.PositionTime) > maxTrackAge
}

// findDestinations looks up where the lost aircraft usually fly to, once for each time they are lost.
func (t *Tracking) findDestinations(recent maneuvers, tracks []model.Cat021, now time.Time) {
	var lost []model.Cat021
	var callsigns []string

	for _, track := range tracks {
		path := recent[*track.IcaoAddress]
		if path != nil && isLost(track, now) && canBeLost(track) && !path.routedAt.Equal(track.PositionTime) {
			lost = append(lost, track)
			callsigns = append(callsigns, strings.TrimSpace(textOf(track.Callsign)))
		}
	}

	if len(lost) == 0 {
		return
	}

	routes, err := t.routes.UsualMany(callsigns)
	if err != nil {
		log.Printf("Route lookup of lost aircraft failed: %v", err)
		return
	}

	for i, track := range lost {
		path := recent[*track.IcaoAddress]
		path.routedAt = track.PositionTime
		path.destination = destinationOf(routes[callsigns[i]], track)
	}
}

// withoutLanded marks the circling aircraft, gives the lost ones their destination, and leaves out those that are
// probably not in the air any more.
func (m maneuvers) withoutLanded(tracks []model.Cat021, now time.Time) []model.Cat021 {
	for i, track := range tracks {
		if path := m[*track.IcaoAddress]; path != nil && !track.OnGround {
			tracks[i].Circling = path.isCircling(track)

			if isLost(track, now) && path.destination != nil && !tracks[i].Circling {
				tracks[i].Destination = &[2]float64{path.destination[0], path.destination[1]}
			}
		}
	}

	return slices.DeleteFunc(tracks, func(track model.Cat021) bool {
		if !isLost(track, now) {
			return false
		}

		path := m[*track.IcaoAddress]

		// Upstream's list can have a report from before the aircraft came down and was forgotten
		return path == nil || path.points[len(path.points)-1].Time.Sub(track.PositionTime) > time.Second ||
			track.PositionTime.Sub(path.points[0].Time) < minSeen ||
			now.Sub(track.PositionTime) > path.maxAge(track) || path.isDown(track, now)
	})
}
