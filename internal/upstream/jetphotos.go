package upstream

import (
	"air-trail-backend/internal/model"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
)

// JetPhotos returns the photos of an aircraft; none is an empty result.
func (c *Client) JetPhotos(registration string) (model.JetPhotosResponse, error) {
	result := model.JetPhotosResponse{}
	body, err := c.get(fmt.Sprintf("%s?reg=%s&only_jp=true", c.cfg.JetPhotosURL, url.QueryEscape(registration)))

	// No photos is a normal answer, not a failure.
	var notFound *model.NotFoundError
	if errors.As(err, &notFound) {
		return result, nil
	}

	if err != nil {
		return result, err
	}

	err = json.Unmarshal(body, &result)

	return result, err
}
