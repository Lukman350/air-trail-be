package model

import (
	"strings"
	"time"
)

// Cat021 is a live track. Cat062 tracks from the ground radar get the same form.
type Cat021 struct {
	AsterixType     *string     `json:"asterixType"`
	Sac             *int        `json:"sac"`
	Sic             *int        `json:"sic"`
	SacSicName      *string     `json:"sacSicName"`
	SystemTrackID   *string     `json:"systemTrackID"`
	TimeOfMessage   *float32    `json:"timeOfMessage"`
	FlightLevel     *float32    `json:"flightLevel"`
	Mode3A          *string     `json:"mode3A"` // squawk, such as "7700"; not in every report
	Callsign        *string     `json:"callsign"`
	IcaoAddress     *string     `json:"icaoAddress"`
	Speed           *float32    `json:"speed"`
	Heading         *float32    `json:"heading"`
	FirIcao         *string     `json:"firIcao"`
	FirName         *string     `json:"firName"`
	FpDep           *string     `json:"fpDep"`
	FpDest          *string     `json:"fpDest"`
	FpRoute         *string     `json:"fpRoute"`
	AircraftType    *string     `json:"aircraftType"`
	Registration    *string     `json:"registration"`
	UpdateTimestamp *time.Time  `json:"updateTimestamp"`
	UpdateDelete    *string     `json:"updateDelete"`
	Coordinates     *[2]float64 `json:"coordinates"`
	Latitude        float64     `json:"latitude"`
	Longitude       float64     `json:"longitude"`
	OnGround        bool        `json:"onGround,omitempty"`    // only known from the ground radar
	Vehicle         bool        `json:"vehicle,omitempty"`     // an airport vehicle
	Maneuver        string      `json:"maneuver,omitempty"`    // "holding" or "goAround", set when sending
	Circling        bool        `json:"circling,omitempty"`    // turning or holding, so its way cannot be foretold; set when sending
	Destination     *[2]float64 `json:"destination,omitempty"` // longitude and latitude of where an aircraft that no sensor sees usually flies; set when sending
	Near            *Near       `json:"near,omitempty"`        // another aircraft close by, set when sending
	PositionTime    time.Time   `json:"-"`                     // when upstream measured the position
	PositionAgeMs   int64       `json:"positionAgeMs"`         // set when sending
	RadarOffset     *[2]float64 `json:"-"`                     // degrees (longitude, latitude) added to a position from radar plots; nil for others
	PathTimeMs      int64       `json:"pathTimeMs,omitempty"`  // set when this position is stored as a path point
}

// Near is another aircraft that is close, or will be within two minutes when both fly straight on.
type Near struct {
	IcaoAddress string  `json:"icaoAddress"`
	Distance    float64 `json:"distance"` // nautical miles, now
	Height      float64 `json:"height"`   // feet between them, now
	Closest     float64 `json:"closest"`  // nautical miles, at the closest moment ahead
	Seconds     int     `json:"seconds"`  // until that moment; 0 when they are closest now
}

func (cat021 Cat021) IsDelete() bool {
	return cat021.UpdateDelete != nil && *cat021.UpdateDelete == "DELETE"
}

func (cat021 Cat021) TrackPoint() TrackPoint {
	return TrackPoint{
		IcaoAddress: *cat021.IcaoAddress,
		Time:        cat021.PositionTime,
		Callsign:    strings.TrimSpace(valueOf(cat021.Callsign)),
		Latitude:    cat021.Latitude,
		Longitude:   cat021.Longitude,
		FlightLevel: valueOf(cat021.FlightLevel),
		Speed:       valueOf(cat021.Speed),
		Heading:     valueOf(cat021.Heading),
	}
}

func valueOf[T any](pointer *T) T {
	if pointer == nil {
		var zero T
		return zero
	}
	return *pointer
}
