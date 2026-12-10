package repository

import (
	"air-trail-backend/internal/model"
	"regexp"

	"gorm.io/gorm"
)

// Routes reads routes_data, where callsigns usually fly.
type Routes struct{ db *gorm.DB }

func NewRoutes(db *gorm.DB) *Routes { return &Routes{db} }

// THY066 is THY66 in the source.
var leadingZeros = regexp.MustCompile(`^([A-Z]{3})0+(\d)`)

// Get returns nil when the callsign is unknown.
func (r *Routes) Get(callsign string) (*model.Route, error) {
	var routes []model.Route

	err := r.db.
		Where("callsign IN ?", []string{callsign, leadingZeros.ReplaceAllString(callsign, "$1$2")}).
		// The exact callsign first
		Order("length(callsign) DESC").Limit(1).Find(&routes).Error

	if err != nil || len(routes) == 0 {
		return nil, err
	}

	return &routes[0], nil
}

// GetMany returns the airports of the callsigns that have a route, by callsign, like Get.
func (r *Routes) GetMany(callsigns []string) (map[string]string, error) {
	keys := make([]string, 0, 2*len(callsigns))
	for _, callsign := range callsigns {
		keys = append(keys, callsign, leadingZeros.ReplaceAllString(callsign, "$1$2"))
	}

	var routes []model.Route
	if err := r.db.Where("callsign IN ?", keys).Find(&routes).Error; err != nil {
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
