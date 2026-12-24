package upstream

import (
	"air-trail-backend/internal/model"
	"encoding/json"
	"fmt"
	"log"
	"strconv"
)

const sigmetURL = "https://aviationweather.gov/api/data/isigmet?format=json"

type position struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

type isigmet struct {
	FirId         string   `json:"firId"`
	FirName       string   `json:"firName"`
	SeriesId      string   `json:"seriesId"`
	Hazard        string   `json:"hazard"`
	Qualifier     *string  `json:"qualifier"`
	Base          *float64 `json:"base"`
	Top           *float64 `json:"top"`
	Dir           *string  `json:"dir"`
	Spd           any      `json:"spd"` // text, such as "10"
	Chng          *string  `json:"chng"`
	ValidTimeFrom int64    `json:"validTimeFrom"` // unix seconds
	ValidTimeTo   int64    `json:"validTimeTo"`
	RawSigmet     string   `json:"rawSigmet"`
	// One outline, or a list of them
	Coords json.RawMessage `json:"coords"`
}

// Sigmets returns the current SIGMETs of the world outside the United States.
func (c *Client) Sigmets() ([]model.Sigmet, error) {
	body, err := c.get(sigmetURL)
	if err != nil {
		return nil, err
	}

	return parseSigmets(body)
}

func parseSigmets(body []byte) ([]model.Sigmet, error) {
	var entries []json.RawMessage
	if err := json.Unmarshal(body, &entries); err != nil {
		return nil, err
	}

	sigmets := []model.Sigmet{}
	for _, entry := range entries {
		var from isigmet
		if err := json.Unmarshal(entry, &from); err != nil {
			// One odd warning must not hide the others
			log.Printf("SIGMET skipped: %v", err)
			continue
		}

		areas := parseAreas(from.Coords)
		if len(areas) == 0 {
			continue
		}

		sigmet := model.Sigmet{
			FirId: from.FirId, FirName: from.FirName, SeriesId: from.SeriesId, Hazard: from.Hazard, Qualifier: valueOf(from.Qualifier),
			Base: from.Base, Top: from.Top, Change: valueOf(from.Chng),
			ValidFrom: from.ValidTimeFrom * 1000, ValidTo: from.ValidTimeTo * 1000, Raw: from.RawSigmet, Areas: areas,
		}
		if speed, err := strconv.ParseFloat(fmt.Sprint(from.Spd), 64); err == nil && speed > 0 && valueOf(from.Dir) != "-" {
			sigmet.Direction, sigmet.Speed = valueOf(from.Dir), speed
		}
		sigmets = append(sigmets, sigmet)
	}

	return sigmets, nil
}

// parseAreas returns the outlines that enclose an area; a point or a line does not.
func parseAreas(coords json.RawMessage) [][][2]float64 {
	var outlines [][]position
	if json.Unmarshal(coords, &outlines) != nil {
		var outline []position
		if json.Unmarshal(coords, &outline) != nil {
			return nil
		}
		outlines = [][]position{outline}
	}

	var areas [][][2]float64
	for _, outline := range outlines {
		if len(outline) < 3 {
			continue
		}
		area := make([][2]float64, len(outline))
		for i, point := range outline {
			area[i] = [2]float64{point.Lon, point.Lat}
		}
		areas = append(areas, area)
	}

	return areas
}
