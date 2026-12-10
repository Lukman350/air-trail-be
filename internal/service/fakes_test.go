package service

import (
	"air-trail-backend/internal/model"
	"time"
)

type fakeAircraft map[string]model.Aircraft

func (f fakeAircraft) ByAddress(addresses []string) (map[string]model.Aircraft, error) {
	found := map[string]model.Aircraft{}
	for _, address := range addresses {
		if aircraft, ok := f[address]; ok {
			found[address] = aircraft
		}
	}
	return found, nil
}

func text(s string) *string { return &s }

// at returns a time on 2026-12-10 UTC.
func at(hour, minute int) time.Time { return time.Date(2026, 12, 10, hour, minute, 0, 0, time.UTC) }
