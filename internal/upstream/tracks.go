package upstream

import (
	"air-trail-backend/internal/model"
	"air-trail-backend/internal/stomp"
	"encoding/json"
	"log"
	"strings"
	"time"

	"github.com/paulmach/orb"
	"github.com/paulmach/orb/geojson"
)

type parseTrack func(*geojson.Feature) (model.Cat021, bool)

func (c *Client) getTracks(path string, parse parseTrack) ([]model.Cat021, error) {
	body, err := c.get(c.cfg.BaseURLBDG + path)

	if err != nil {
		return nil, err
	}

	fc, err := geojson.UnmarshalFeatureCollection(body)

	if err != nil {
		return nil, err
	}

	var results []model.Cat021

	for _, feature := range fc.Features {
		if track, ok := parse(feature); ok {
			results = append(results, track)
		}
	}

	return results, nil
}

func (c *Client) streamTracks(topic string, parse parseTrack, onTrack func(model.Cat021)) error {
	// The stream is next to the REST API: <service>/api and <service>/websocket/tracker.
	// The last "/websocket" is SockJS' endpoint for plain WebSocket clients.
	service := strings.TrimSuffix(strings.TrimSuffix(c.cfg.BaseURLBDG, "/"), "/api")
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

func parseCat021(feature *geojson.Feature) (model.Cat021, bool) {
	var cat021 model.Cat021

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
