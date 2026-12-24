package model

// Sigmet is a warning for aircraft in flight: volcanic ash, thunderstorms, turbulence, icing or a tropical cyclone.
type Sigmet struct {
	FirId     string `json:"firId"`
	FirName   string `json:"firName"`
	SeriesId  string `json:"seriesId"`
	Hazard    string `json:"hazard"`    // VA, TS, TURB, ICE, MTW, TC and others
	Qualifier string `json:"qualifier"` // such as SEV, EMBD or ERUPTION MT SEMERU
	// Feet; null when the warning does not say
	Base *float64 `json:"base"`
	Top  *float64 `json:"top"`
	// Where it moves to, such as NE, and how fast in knots; empty and 0 when it stays
	Direction string  `json:"direction"`
	Speed     float64 `json:"speed"`
	// NC, WKN or INTSF; empty when unknown
	Change string `json:"change"`
	// Unix ms
	ValidFrom int64  `json:"validFrom"`
	ValidTo   int64  `json:"validTo"`
	Raw       string `json:"raw"`
	// Outlines of [longitude, latitude]
	Areas [][][2]float64 `json:"areas"`
}
