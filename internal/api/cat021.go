package api

import (
	"air-trail-backend/internal/database"
	"air-trail-backend/internal/database/models"
	"air-trail-backend/internal/radar"
	"air-trail-backend/internal/stomp"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geojson"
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
	OnGround        bool        `json:"onGround,omitempty"`   // only known from the ground radar
	Vehicle         bool        `json:"vehicle,omitempty"`    // an airport vehicle
	PositionTime    time.Time   `json:"-"`                    // when upstream measured the position
	PositionAgeMs   int64       `json:"positionAgeMs"`        // set when sending
	PathTimeMs      int64       `json:"pathTimeMs,omitempty"` // set when this position is stored as a path point
}

// Cat021_Get returns all tracks upstream knows. Several can belong to one aircraft.
func Cat021_Get() ([]Cat021, error) {
	return getTracks("/cat-021-track", parseADSB)
}

// Cat021_Stream passes live tracks to onTrack. It returns when the connection ends.
func Cat021_Stream(onTrack func(Cat021)) error {
	return streamTracks("/topic/cat021tracks", parseADSB, onTrack)
}

var adsbTracker = radar.NewTracker()

// parseADSB fills in speed and heading from the last positions when a transponder sends none.
// Without them, clients draw the aircraft standing still and pointing north.
func parseADSB(feature *geojson.Feature) (Cat021, bool) {
	track, ok := parseCat021(feature)

	if !ok || track.IsDelete() || (track.Speed != nil && track.Heading != nil) {
		return track, ok
	}

	motion, known := adsbTracker.Add("ADS-B", *track.IcaoAddress, radar.Plot{
		Time:      track.PositionTime,
		Latitude:  track.Latitude,
		Longitude: track.Longitude,
	})

	if known && track.Speed == nil {
		speed := float32(motion.Speed)
		track.Speed = &speed
	}
	if known && track.Heading == nil {
		heading := float32(motion.Heading)
		track.Heading = &heading
	}

	return track, true
}

type parseTrack func(*geojson.Feature) (Cat021, bool)

func getTracks(path string, parse parseTrack) ([]Cat021, error) {
	body, err := get(BASE_URL_BDG + path)

	if err != nil {
		return nil, err
	}

	fc, err := geojson.UnmarshalFeatureCollection(body)

	if err != nil {
		return nil, err
	}

	var results []Cat021

	for _, feature := range fc.Features {
		if track, ok := parse(feature); ok {
			results = append(results, track)
		}
	}

	return results, nil
}

func streamTracks(topic string, parse parseTrack, onTrack func(Cat021)) error {
	// The stream is next to the REST API: <service>/api and <service>/websocket/tracker.
	// The last "/websocket" is SockJS' endpoint for plain WebSocket clients.
	service := strings.TrimSuffix(strings.TrimSuffix(BASE_URL_BDG, "/"), "/api")
	url := strings.Replace(service, "http", "ws", 1) + "/websocket/tracker/websocket"

	return stomp.Subscribe(url, topic, func(body []byte) {
		feature, err := geojson.UnmarshalFeature(body)

		if err != nil {
			log.Printf("Invalid message on %s: %v", topic, err)
			return
		}

		if track, ok := parse(feature); ok {
			onTrack(track)
		}
	})
}

func parseCat021(feature *geojson.Feature) (Cat021, bool) {
	var cat021 Cat021

	point, isPoint := feature.Geometry.(orb.Point)
	raw, _ := json.Marshal(feature.Properties)
	json.Unmarshal(raw, &cat021)

	// Clients identify aircraft by address, so a track needs both.
	if !isPoint || cat021.IcaoAddress == nil || *cat021.IcaoAddress == "" {
		return cat021, false
	}

	coordinates := [2]float64(point)
	cat021.Coordinates = &coordinates
	cat021.Latitude = coordinates[1]
	cat021.Longitude = coordinates[0]

	// A time in the future would block later reports, and upstream's clock can run ahead.
	cat021.PositionTime = time.Now().UTC()
	if cat021.UpdateTimestamp != nil && cat021.UpdateTimestamp.Before(cat021.PositionTime) {
		cat021.PositionTime = *cat021.UpdateTimestamp
	}

	return cat021, true
}

// Cat021_AddAircraft fills in registration and type from the aircraft table.
func Cat021_AddAircraft(tracks []Cat021) {
	addresses := make([]string, len(tracks))
	for i, track := range tracks {
		addresses[i] = *track.IcaoAddress
	}

	var aircrafts []models.Aircraft
	if err := database.Pgsql.Where("icao24 IN ?", addresses).Find(&aircrafts).Error; err != nil {
		log.Printf("Aircraft lookup failed: %v", err)
	}

	byAddress := make(map[string]models.Aircraft, len(aircrafts))
	for _, aircraft := range aircrafts {
		byAddress[aircraft.Icao24] = aircraft
	}

	for i := range tracks {
		// Some vehicles send the address of an aircraft
		if tracks[i].Vehicle {
			continue
		}

		aircraft := byAddress[addresses[i]]
		if aircraft.Registration != nil {
			tracks[i].Registration = aircraft.Registration
		}
		if aircraft.TypeCode != nil {
			tracks[i].AircraftType = aircraft.TypeCode
		}
	}
}

func (cat021 Cat021) IsDelete() bool {
	return cat021.UpdateDelete != nil && *cat021.UpdateDelete == "DELETE"
}

func (cat021 Cat021) TrackPoint() models.TrackPoint {
	return models.TrackPoint{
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
