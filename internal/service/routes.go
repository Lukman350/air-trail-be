package service

import (
	"air-trail-backend/internal/model"
	"strings"
)

// RouteStore finds where callsigns usually fly, as "WIII-WARR".
type RouteStore interface {
	Get(callsign string) (*model.Route, error)
	GetMany(callsigns []string) (map[string]string, error)
}

// Routes gives the airports callsigns usually fly between. It is not a flight plan.
type Routes struct {
	routes RouteStore
}

func NewRoutes(routes RouteStore) *Routes {
	return &Routes{routes}
}

// Usual returns ["WIII", "WARR", "WAMM"], and nil when the callsign is unknown.
func (r *Routes) Usual(callsign string) ([]string, error) {
	route, err := r.routes.Get(strings.TrimSpace(callsign))

	if err != nil || route == nil {
		return nil, err
	}

	return strings.Split(route.Airports, "-"), nil
}

// UsualMany returns {"GIA408": ["WIII", "WARR"]}. Unknown callsigns are left out.
func (r *Routes) UsualMany(callsigns []string) (map[string][]string, error) {
	found, err := r.routes.GetMany(callsigns)

	if err != nil {
		return nil, err
	}

	routes := make(map[string][]string, len(found))
	for callsign, airports := range found {
		routes[callsign] = strings.Split(airports, "-")
	}

	return routes, nil
}
