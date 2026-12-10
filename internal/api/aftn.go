package api

import (
	"air-trail-backend/internal/model"
	"encoding/json"
	"fmt"
	"net/url"
)

// Aftn_Get returns the flight plan of a callsign, and a NotFoundError when upstream has none.
func Aftn_Get(callsign string) (*model.Aftn, error) {
	body, err := get(fmt.Sprintf("%s/aftn/%s", BASE_URL_NODE, url.PathEscape(callsign)))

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
