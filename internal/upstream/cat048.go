package upstream

import (
	"air-trail-backend/internal/model"
	"air-trail-backend/internal/radar"
	"math"
	"time"

	"github.com/paulmach/orb/geojson"
)

// Upstream places everything this radar sees 2.63 degrees (292 km) too far south (measured 2026-12-08).
const misplacedRadar = "MNO"

// Degrees. Plots of one radar can weave hundreds of metres around a straight flight, and the estimated heading
// with them. The radar's own heading is twice as close to ADS-B, but a few are wrong, so it must be this near
// the estimate (measured on 1,330 plots, 2026-12-11).
const maxHeadingError = 15

// Cat048 returns the aircraft the radars see.
func (c *Client) Cat048() ([]model.Cat021, error) {
	return c.getTracks("/cat-048-track", c.parseCat048)
}

// StreamCat048 passes live radar tracks to onTrack. It returns when the connection ends.
func (c *Client) StreamCat048(onTrack func(model.Cat021)) error {
	return c.streamTracks("/topic/cat048tracks", c.parseCat048, onTrack)
}

// SmoothRadar returns a better position for an earlier radar track, now that later plots are known.
func (c *Client) SmoothRadar(radarName, icaoAddress string, at time.Time) (radar.Motion, bool) {
	return c.radarTracker.Smooth(radarName, icaoAddress, at)
}

// parseCat048 gives a radar plot the form of a Cat021 track, with SacSicName as the radar's name.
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

	motion, ok := c.radarTracker.Add(source, *track.IcaoAddress, radar.Plot{
		Time:      track.PositionTime,
		Latitude:  track.Latitude,
		Longitude: track.Longitude,
		Heading:   track.Heading,
	})

	if !ok || motion.Speed < minFlyingSpeed {
		return track, false
	}

	// Not the radar's own speed: some are 60 kt off. Its own heading lags 13° behind in turns.
	speed, heading := float32(motion.Speed), float32(motion.Heading)
	if own := track.Heading; own != nil && !motion.Turning && math.Abs(math.Remainder(float64(*own)-motion.Heading, 360)) <= maxHeadingError {
		heading = *own
	}

	track.SacSicName = &source
	track.Speed = &speed
	track.Heading = &heading
	track.Latitude = motion.Latitude
	track.Longitude = motion.Longitude
	track.Coordinates = &[2]float64{motion.Longitude, motion.Latitude}

	return track, true
}
