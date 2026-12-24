package upstream

import (
	"air-trail-backend/internal/model"
	"air-trail-backend/internal/radar"

	"github.com/paulmach/orb/geojson"
)

// Cat021 returns all ADS-B tracks upstream knows. Several can belong to one aircraft.
func (c *Client) Cat021() ([]model.Cat021, error) {
	return c.getTracks("/cat-021-track", c.parseADSB)
}

// StreamCat021 passes live ADS-B tracks to onTrack. It returns when the connection ends.
func (c *Client) StreamCat021(onTrack func(model.Cat021)) error {
	return c.streamTracks("/topic/cat021tracks", c.parseADSB, onTrack)
}

// parseADSB fills in speed and heading from the last positions when a transponder sends none.
// Without them, clients draw the aircraft standing still and pointing north.
func (c *Client) parseADSB(feature *geojson.Feature) (model.Cat021, bool) {
	track, ok := parseCat021(feature)

	if !ok || track.IsDelete() {
		return track, ok
	}

	plot := radar.Plot{Time: track.PositionTime, Latitude: track.Latitude, Longitude: track.Longitude}

	if track.Speed != nil && track.Heading != nil {
		c.calibration.See(*track.IcaoAddress, plot, float64(*track.Speed), float64(*track.Heading))
		return track, true
	}

	motion, known := c.adsbTracker.Add(*track.IcaoAddress, plot)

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
