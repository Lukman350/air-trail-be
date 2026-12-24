// Package upstream is the client of the APIs Air Trail reads: tracks, flight plans, waypoints, photos and weather.
package upstream

import (
	"air-trail-backend/internal/config"
	"air-trail-backend/internal/model"
	"air-trail-backend/internal/radar"
	"fmt"
	"io"
	"net/http"
	"time"
)

type Client struct {
	cfg  config.UpstreamConfig
	http *http.Client
	// Each gets the plots of one feed only
	adsbTracker  *radar.Tracker
	radarTracker *radar.Tracker
	calibration  *radar.Calibration
}

func New(cfg config.UpstreamConfig) *Client {
	return &Client{
		cfg:          cfg,
		http:         &http.Client{Timeout: 30 * time.Second},
		adsbTracker:  radar.NewTracker(),
		radarTracker: radar.NewTracker(),
		calibration:  radar.NewCalibration(),
	}
}

// get returns the body of a 200 response, and a NotFoundError for a 404 or 204.
func (c *Client) get(url string) ([]byte, error) {
	response, err := c.http.Get(url)

	if err != nil {
		return nil, err
	}

	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK:
		return io.ReadAll(response.Body)
	case http.StatusNotFound, http.StatusNoContent:
		return nil, &model.NotFoundError{Message: "Upstream data not found"}
	default:
		return nil, fmt.Errorf("upstream returned %s", response.Status)
	}
}

func valueOf[T any](pointer *T) T {
	if pointer == nil {
		var zero T
		return zero
	}
	return *pointer
}
