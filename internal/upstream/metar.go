package upstream

import (
	"air-trail-backend/internal/model"
	"encoding/json"
	"net/url"
)

const metarURL = "https://aviationweather.gov/api/data/metar?format=json&ids="

// Metar returns the latest METAR of an airport, and a NotFoundError when it has none.
func (c *Client) Metar(icao string) (*model.Metar, error) {
	body, err := c.get(metarURL + url.QueryEscape(icao))
	if err != nil {
		return nil, err
	}

	var metars []model.Metar
	if err := json.Unmarshal(body, &metars); err != nil {
		return nil, err
	}
	if len(metars) == 0 {
		return nil, &model.NotFoundError{Message: "No METAR for " + icao}
	}

	return &metars[0], nil
}
