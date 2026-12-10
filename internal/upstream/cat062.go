package upstream

import (
	"air-trail-backend/internal/asmgcs"
	"air-trail-backend/internal/model"
	"strings"

	"github.com/paulmach/orb/geojson"
)

const (
	knotsPerMeterPerSecond = 1.943844
	// Slower than this in knots, nothing flies.
	minFlyingSpeed = 50
)

// Cat062 returns the aircraft and vehicles the ground radar sees, now only at Soekarno-Hatta.
func (c *Client) Cat062() ([]model.Cat021, error) {
	return c.getTracks("/cat-062-track", parseCat062)
}

// StreamCat062 passes live ground radar tracks to onTrack. It returns when the connection ends.
func (c *Client) StreamCat062(onTrack func(model.Cat021)) error {
	return c.streamTracks("/topic/cat062tracks", parseCat062, onTrack)
}

// parseCat062 gives a Cat062 track the form of a Cat021 track, so clients handle both alike.
func parseCat062(feature *geojson.Feature) (model.Cat021, bool) {
	track, ok := parseCat021(feature)

	// The other source, SDPS, has airborne aircraft that Cat021 also has.
	if !ok || feature.Properties["datasource"] != "ASMGCS" {
		return track, false
	}

	text := func(key string) *string {
		value, _ := feature.Properties[key].(string)
		if value = strings.TrimSpace(value); value == "" {
			return nil
		}
		return &value
	}

	track.SystemTrackID = text("trackId")
	track.Callsign = text("callsign")
	track.AircraftType = text("aircraftType")
	track.FpDep = text("departureAirport")
	track.FpDest = text("destinationAirport")

	// Upstream sends metres per second here.
	speed := valueOf(track.Speed) * knotsPerMeterPerSecond
	track.Speed = &speed

	track.Vehicle = asmgcs.Target{
		Callsign:       valueOf(track.Callsign),
		AircraftType:   valueOf(track.AircraftType),
		HasFlightLevel: track.FlightLevel != nil,
		HasFleet:       feature.Properties["vehicleFleetIdentification"] != nil,
	}.IsVehicle()
	track.OnGround = track.Vehicle || speed < minFlyingSpeed

	// The reported altitude depends on the air pressure, and one vehicle always reports 2,150 ft.
	if track.OnGround {
		track.FlightLevel = new(float32)
	}

	return track, true
}
