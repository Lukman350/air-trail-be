package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
)

type JetPhotoImage struct {
	Image        string `json:"Image"`
	Link         string `json:"Link"`
	Thumbnail    string `json:"Thumbnail"`
	DateTaken    string `json:"DateTaken"`
	DateUploaded string `json:"DateUploaded"`
	Location     string `json:"Location"`
	Photographer string `json:"Photographer"`
	Aircraft     string `json:"Aircraft"`
	Serial       string `json:"Serial"`
	Airline      string `json:"Airline"`
}

type JetPhotosResponse struct {
	Reg    string          `json:"Reg"`
	Images []JetPhotoImage `json:"Images"`
}

func GetJetPhotos(registration string) (JetPhotosResponse, error) {
	result := JetPhotosResponse{}
	body, err := get(fmt.Sprintf("%s?reg=%s&only_jp=true", JETPHOTOS_URL, url.QueryEscape(registration)))

	// No photos is a normal answer, not a failure.
	var notFound *NotFoundError
	if errors.As(err, &notFound) {
		return result, nil
	}

	if err != nil {
		return result, err
	}

	err = json.Unmarshal(body, &result)

	return result, err
}
