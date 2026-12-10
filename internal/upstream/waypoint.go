package upstream

import (
	"air-trail-backend/internal/model"
	"encoding/json"
	"log"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geojson"
)

// Waypoints returns the named points of the airways.
func (c *Client) Waypoints() ([]model.Waypoint, error) {
	body, err := c.get(c.cfg.BaseURLNode + "/geojson/waypoint")

	if err != nil {
		log.Println(err.Error())
		return nil, err
	}

	fc, err := geojson.UnmarshalFeatureCollection(body)

	if err != nil {
		return nil, err
	}

	var result []model.Waypoint

	for _, feature := range fc.Features {
		var coordinates [2]float64

		switch geometry := feature.Geometry.(type) {
		case orb.Point:
			coordinates = geometry
		}

		var waypoint model.Waypoint
		raw, _ := json.Marshal(feature.Properties)
		json.Unmarshal(raw, &waypoint)
		waypoint.Latitude = coordinates[1]
		waypoint.Longitude = coordinates[0]

		result = append(result, waypoint)
	}

	return result, nil
}
