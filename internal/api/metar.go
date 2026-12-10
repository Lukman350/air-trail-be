package api

import (
	"encoding/json"
	"net/url"
)

const metarURL = "https://aviationweather.gov/api/data/metar?format=json&ids="

type MetarCloud struct {
	Cover string `json:"cover"`
	// Feet above the airport
	Base *int `json:"base"`
}

// Metar is a decoded weather report of aviationweather.gov.
type Metar struct {
	IcaoId string `json:"icaoId"`
	// Unix seconds
	ObsTime int64 `json:"obsTime"`
	// Degrees Celsius
	Temp *float64 `json:"temp"`
	Dewp *float64 `json:"dewp"`
	// Degrees, or "VRB" when the wind is variable
	Wdir any `json:"wdir"`
	// Knots
	Wspd *float64 `json:"wspd"`
	Wgst *float64 `json:"wgst"`
	// Statute miles, or "10+" when farther
	Visib any `json:"visib"`
	// Hectopascal
	Altim    *float64     `json:"altim"`
	WxString *string      `json:"wxString"`
	Clouds   []MetarCloud `json:"clouds"`
	// VFR, MVFR, IFR or LIFR
	FltCat *string `json:"fltCat"`
	RawOb  string  `json:"rawOb"`
}

// Metar_Get returns the latest METAR of an airport, and a NotFoundError when it has none.
func Metar_Get(icao string) (*Metar, error) {
	body, err := get(metarURL + url.QueryEscape(icao))
	if err != nil {
		return nil, err
	}

	var metars []Metar
	if err := json.Unmarshal(body, &metars); err != nil {
		return nil, err
	}
	if len(metars) == 0 {
		return nil, &NotFoundError{Message: "No METAR for " + icao}
	}

	return &metars[0], nil
}
