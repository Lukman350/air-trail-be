// Package service holds the logic between the handlers and the repositories and upstream.
// Each service declares the small interfaces it needs, so tests can pass fakes.
package service

import "air-trail-backend/internal/model"

// AircraftLookup finds registration and type by ICAO address.
type AircraftLookup interface {
	ByAddress(addresses []string) (map[string]model.Aircraft, error)
}
