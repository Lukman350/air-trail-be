package upstream

import (
	"air-trail-backend/internal/model"
	"encoding/json"
	"fmt"
	"net/url"
)

// Aftn returns the flight plan of a callsign, and a NotFoundError when upstream has none.
func (c *Client) Aftn(callsign string) (*model.Aftn, error) {
	body, err := c.get(fmt.Sprintf("%s/aftn/%s", c.cfg.BaseURLNode, url.PathEscape(callsign)))

	if err != nil {
		return nil, err
	}

	// Upstream answers 200 with null data when the callsign is unknown
	var result struct {
		Data *model.Aftn `json:"data"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, err
	}

	if result.Data == nil || result.Data.CallSign == nil {
		return nil, &model.NotFoundError{Message: fmt.Sprintf("No aftn data found for %s", callsign)}
	}

	return result.Data, nil
}
