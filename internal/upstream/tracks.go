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

// A sensor time further than this before upstream's is wrong. It is 0.08 to 2 s (2026-12-24).
const maxSensorDelay = 10 * time.Second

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
	if cat021.UpdateTimestamp != nil {
		if measured := measuredAt(*cat021.UpdateTimestamp, cat021.TimeOfMessage); measured.Before(cat021.PositionTime) {
			cat021.PositionTime = measured
		}
	}

	return cat021, true
}

// measuredAt returns when the sensor measured a position, from its seconds since midnight UTC. Upstream's own
// time is up to 2 s later, and not by the same amount each time: that put ADS-B positions 36 m (median) before
// or behind the aircraft, and this 6 m (2026-12-24). Cat048 has no sensor time.
func measuredAt(updated time.Time, secondsOfDay *float32) time.Time {
	if secondsOfDay == nil {
		return updated
	}

	const day = 24 * time.Hour
	delay := updated.Sub(updated.Truncate(day)) - time.Duration(float64(*secondsOfDay)*float64(time.Second))

	// Measured before midnight, handled after it
	if delay < -day/2 {
		delay += day
	}
	if delay < 0 || delay > maxSensorDelay {
		return updated
	}

	// Whole milliseconds, as clients get the time of a path point
	return updated.Add(-delay).Round(time.Millisecond)
}
