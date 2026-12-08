// Package asmgcs tells what the ground radar of an airport sees.
package asmgcs

import "regexp"

var flightNumber = regexp.MustCompile(`^[A-Z]{3}\d`)

// Target is one ground radar target. Unknown values are empty.
type Target struct {
	Callsign       string
	AircraftType   string
	HasFlightLevel bool
	HasFleet       bool // the vehicle fleet field is present
}

// IsVehicle reports whether the target is an airport vehicle. Most vehicles have the fleet field.
// The others have no altitude, no type, and a name like FLTH01 instead of a flight number.
func (t Target) IsVehicle() bool {
	return t.HasFleet ||
		(!t.HasFlightLevel && t.AircraftType == "" && t.Callsign != "" && !flightNumber.MatchString(t.Callsign))
}
