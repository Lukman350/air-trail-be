package upstream

import (
	"air-trail-backend/internal/model"
	"air-trail-backend/internal/radar"
	"time"

	"github.com/paulmach/orb/geojson"
)

// Upstream places everything this radar sees 2.63 degrees (292 km) too far south (measured 2026-12-08).
const misplacedRadar = "MNO"

const metersPerFlightLevel = 30.48

// The SacSicName of every radar track
var allRadars = "radars"

// Cat048 returns the aircraft the radars see.
func (c *Client) Cat048() ([]model.Cat021, error) {
	return c.getTracks("/cat-048-track", c.parseCat048)
}

// StreamCat048 passes live radar tracks to onTrack. It returns when the connection ends.
func (c *Client) StreamCat048(onTrack func(model.Cat021)) error {
	return c.streamTracks("/topic/cat048tracks", c.parseCat048, onTrack)
}

// SmoothRadar returns a better position for an earlier radar track, now that later plots are known.
func (c *Client) SmoothRadar(icaoAddress string, at time.Time) (radar.Motion, bool) {
	return c.radarTracker.Smooth(icaoAddress, at)
}

// parseCat048 gives a radar plot the form of a Cat021 track, placed by the plots of all radars that see the aircraft.
// It only accepts flying aircraft, so parked ones and test transponders are left out.
func (c *Client) parseCat048(feature *geojson.Feature) (model.Cat021, bool) {
	track, ok := parseCat021(feature)
	source, _ := feature.Properties["datasource"].(string)

	// A delete repeats an old position as if it were new, so radar tracks just time out.
	// No detection means the position is a guess. Test transponders report FL -10 or FL 500,
	// and a radar sometimes misreads an altitude.
	if !ok || track.IsDelete() || source == misplacedRadar ||
		feature.Properties["targetReportType"] == "No detection" ||
		track.FlightLevel == nil || *track.FlightLevel < 0 || *track.FlightLevel >= 500 {
		return track, false
	}

	plot := c.calibration.Correct(source, *track.IcaoAddress, radar.Plot{
		Time:      track.PositionTime,
		Latitude:  track.Latitude,
		Longitude: track.Longitude,
	}, float64(*track.FlightLevel)*metersPerFlightLevel)
	motion, ok := c.radarTracker.Add(*track.IcaoAddress, plot)

	if !ok || motion.Speed < minFlyingSpeed {
		return track, false
	}

	// Not the radar's own speed and heading: some speeds are 60 kt off, and the heading lags 13° behind in turns
	speed, heading := float32(motion.Speed), float32(motion.Heading)

	track.SacSicName = &allRadars
	track.PositionTime = plot.Time
	track.Speed = &speed
	track.Heading = &heading
	track.Latitude = motion.Latitude
	track.Longitude = motion.Longitude
	track.Coordinates = &[2]float64{motion.Longitude, motion.Latitude}

	return track, true
}
