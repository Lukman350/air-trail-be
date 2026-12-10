package service

import (
	"air-trail-backend/internal/model"
	"reflect"
	"testing"
)

type fakeRoutes map[string]string

func (f fakeRoutes) Get(callsign string) (*model.Route, error) {
	if airports, ok := f[callsign]; ok {
		return &model.Route{Callsign: callsign, Airports: airports}, nil
	}
	return nil, nil
}

func (f fakeRoutes) GetMany(callsigns []string) (map[string]string, error) {
	found := map[string]string{}
	for _, callsign := range callsigns {
		if airports, ok := f[callsign]; ok {
			found[callsign] = airports
		}
	}
	return found, nil
}

func TestUsualSplitsAirports(t *testing.T) {
	routes := NewRoutes(fakeRoutes{"GIA408": "WIII-WARR-WAMM"})

	got, err := routes.Usual(" GIA408 ")
	if want := []string{"WIII", "WARR", "WAMM"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Usual = %v, %v; want %v", got, err, want)
	}

	if got, err := routes.Usual("XXX999"); got != nil || err != nil {
		t.Errorf("unknown: got %v, %v; want nil, nil", got, err)
	}
}

func TestUsualManySplits(t *testing.T) {
	got, err := NewRoutes(fakeRoutes{"GIA408": "WIII-WARR"}).UsualMany([]string{"GIA408", "XXX999"})

	if want := map[string][]string{"GIA408": {"WIII", "WARR"}}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("UsualMany = %v, %v; want %v", got, err, want)
	}
}
