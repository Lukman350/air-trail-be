package model

type Waypoint struct {
	Name      string  `json:"name"`
	Type      string  `json:"type"`
	RouteType string  `json:"route_type"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}
