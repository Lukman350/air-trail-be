package models

import (
	"air-trail-backend/internal/database"
	"air-trail-backend/internal/model"
	"log"
	"regexp"
)

// THY066 is THY66 in the source.
var leadingZeros = regexp.MustCompile(`^([A-Z]{3})0+(\d)`)

// Route_Get returns nil when the callsign is unknown.
func Route_Get(callsign string) (*model.Route, error) {
	var routes []model.Route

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

	var routes []model.Route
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
	if err := database.Pgsql.AutoMigrate(&model.Route{}); err != nil {
		log.Printf("[DATABASE] Auto migration failed for table routes_data: %v\n", err)
	}
}
