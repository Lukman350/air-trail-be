package service

import (
	"air-trail-backend/internal/model"
	"time"
)

// MaxPlaybackWindow is the longest range one request may ask for: about 9,000 points, at 750,000 a day.
const MaxPlaybackWindow = 15 * time.Minute

type pointsBetween interface {
	Between(from, to time.Time, icaoAddress string) ([]model.TrackPoint, error)
}

type PlaybackTrack struct {
	IcaoAddress  string  `json:"icaoAddress"`
	Callsign     string  `json:"callsign"`
	Registration *string `json:"registration"`
	AircraftType *string `json:"aircraftType"`
	// [unixMs, longitude, latitude, flightLevel, speed, heading], oldest first
	Points [][6]float64 `json:"points"`
}

// Playback replays stored positions.
type Playback struct {
	points   pointsBetween
	aircraft AircraftLookup
}

func NewPlayback(points pointsBetween, aircraft AircraftLookup) *Playback {
	return &Playback{points, aircraft}
}

// Tracks returns the stored positions of all aircraft, or of one, between two times, one track per aircraft.
func (p *Playback) Tracks(from, to time.Time, icaoAddress string) ([]*PlaybackTrack, error) {
	points, err := p.points.Between(from, to, icaoAddress)

	if err != nil {
		return nil, err
	}

	tracks := []*PlaybackTrack{}

	for _, point := range points {
		if len(tracks) == 0 || tracks[len(tracks)-1].IcaoAddress != point.IcaoAddress {
			tracks = append(tracks, &PlaybackTrack{IcaoAddress: point.IcaoAddress})
		}

		track := tracks[len(tracks)-1]
		track.Points = append(track.Points, [6]float64{float64(point.Time.UnixMilli()), point.Longitude, point.Latitude, float64(point.FlightLevel), float64(point.Speed), float64(point.Heading)})

		// The latest callsign; a blank one does not replace it
		if point.Callsign != "" {
			track.Callsign = point.Callsign
		}
	}

	addresses := make([]string, len(tracks))
	for i, track := range tracks {
		addresses[i] = track.IcaoAddress
	}

	aircrafts, err := p.aircraft.ByAddress(addresses)

	if err != nil {
		return nil, err
	}

	for _, track := range tracks {
		aircraft := aircrafts[track.IcaoAddress]
		track.Registration, track.AircraftType = aircraft.Registration, aircraft.TypeCode
	}

	return tracks, nil
}
