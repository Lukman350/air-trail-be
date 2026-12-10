package model

// Route is where a callsign usually flies, not a flight plan. Filled by cmd/import-routes.
type Route struct {
	Callsign string `gorm:"primaryKey;size:12"`
	// ICAO codes in order, like WIII-WARR-WAMM
	Airports string `gorm:"not null"`
}

func (Route) TableName() string {
	return "routes_data"
}
