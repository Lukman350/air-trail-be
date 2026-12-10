package api

import (
	"air-trail-backend/internal/model"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
)

func GetJetPhotos(registration string) (model.JetPhotosResponse, error) {
	result := model.JetPhotosResponse{}
	body, err := get(fmt.Sprintf("%s?reg=%s&only_jp=true", JETPHOTOS_URL, url.QueryEscape(registration)))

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
