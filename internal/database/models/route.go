package models

import (
	"air-trail-backend/internal/database"
	"log"
	"regexp"
)

// Route is where a callsign usually flies, not a flight plan. Filled by cmd/import-routes.
type Route struct {
	Callsign string `gorm:"primaryKey;size:12"`
	// ICAO codes in order, like WIII-WARR-WAMM
	Airports string `gorm:"not null"`
}

func (Route) TableName() string {
	return "routes_data"
}

// THY066 is THY66 in the source.
var leadingZeros = regexp.MustCompile(`^([A-Z]{3})0+(\d)`)

// Route_Get returns nil when the callsign is unknown.
func Route_Get(callsign string) (*Route, error) {
	var routes []Route

	err := database.Pgsql.
		Where("callsign IN ?", []string{callsign, leadingZeros.ReplaceAllString(callsign, "$1$2")}).
		// The exact callsign first
		Order("length(callsign) DESC").Limit(1).Find(&routes).Error

	if err != nil || len(routes) == 0 {
		return nil, err
	}

	return &routes[0], nil
}

func init() {
	log.Println("[DATABASE] Running auto migration for table routes_data ...")
	if err := database.Pgsql.AutoMigrate(&Route{}); err != nil {
		log.Printf("[DATABASE] Auto migration failed for table routes_data: %v\n", err)
	}
}
