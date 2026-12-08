package api

import (
	"air-trail-backend/internal/env"
	"fmt"
	"io"
	"net/http"
	"time"
)

var (
	BASE_URL      = env.GetEnv("BASE_URL", "")
	BASE_URL_BDG  = env.GetEnv("BASE_URL_BDG", "")
	BASE_URL_NODE = env.GetEnv("BASE_URL_NODE", "")
	JETPHOTOS_URL = env.GetEnv("JETPHOTOS_URL", "")
)

var httpClient = &http.Client{Timeout: 30 * time.Second}

// get returns the body of a 200 response, and a NotFoundError for a 404.
func get(url string) ([]byte, error) {
	response, err := httpClient.Get(url)

	if err != nil {
		return nil, err
	}

	defer response.Body.Close()

	switch response.StatusCode {
	case http.StatusOK:
		return io.ReadAll(response.Body)
	case http.StatusNotFound:
		return nil, &NotFoundError{Message: "Upstream data not found"}
	default:
		return nil, fmt.Errorf("upstream returned %s", response.Status)
	}
}
