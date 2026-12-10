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

// Route_GetMany returns the airports of the callsigns that have a route, by callsign, like Route_Get.
func Route_GetMany(callsigns []string) (map[string]string, error) {
	keys := make([]string, 0, 2*len(callsigns))
	for _, callsign := range callsigns {
		keys = append(keys, callsign, leadingZeros.ReplaceAllString(callsign, "$1$2"))
	}

	var routes []Route
	if err := database.Pgsql.Where("callsign IN ?", keys).Find(&routes).Error; err != nil {
		return nil, err
	}

	byCallsign := make(map[string]string, len(routes))
	for _, route := range routes {
		byCallsign[route.Callsign] = route.Airports
	}

	found := make(map[string]string)
	for _, callsign := range callsigns {
		// The exact callsign first
		if airports, ok := byCallsign[callsign]; ok {
			found[callsign] = airports
		} else if airports, ok := byCallsign[leadingZeros.ReplaceAllString(callsign, "$1$2")]; ok {
			found[callsign] = airports
		}
	}

	return found, nil
}

func init() {
	log.Println("[DATABASE] Running auto migration for table routes_data ...")
	if err := database.Pgsql.AutoMigrate(&Route{}); err != nil {
		log.Printf("[DATABASE] Auto migration failed for table routes_data: %v\n", err)
	}
}
