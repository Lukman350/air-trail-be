package asmgcs

import "testing"

// Targets seen at Soekarno-Hatta
func TestIsVehicle(t *testing.T) {
	for name, test := range map[string]struct {
		target Target
		want   bool
	}{
		"fleet field":               {Target{Callsign: "OPS01", HasFleet: true}, true},
		"fleet field and altitude":  {Target{Callsign: "F10", HasFleet: true, HasFlightLevel: true}, true},
		"no fleet field":            {Target{Callsign: "FLTH01"}, true},
		"airliner":                  {Target{Callsign: "CTV753", AircraftType: "A320", HasFlightLevel: true}, false},
		"airliner without altitude": {Target{Callsign: "GIA327"}, false},
		"no callsign yet":           {Target{}, false},
		"private aircraft":          {Target{Callsign: "PPBFB", HasFlightLevel: true}, false},
	} {
		if got := test.target.IsVehicle(); got != test.want {
			t.Errorf("%s: got %v", name, got)
		}
	}
}
