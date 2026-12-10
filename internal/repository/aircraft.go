// Package repository holds the queries, one type per table. It is the only code that uses GORM.
package repository

import (
	"air-trail-backend/internal/model"

	"gorm.io/gorm"
)

// Aircraft reads aircrafts_data: registration and type by ICAO address.
type Aircraft struct{ db *gorm.DB }

func NewAircraft(db *gorm.DB) *Aircraft { return &Aircraft{db} }

// ByAddress returns the known aircraft among the addresses, by address.
func (r *Aircraft) ByAddress(addresses []string) (map[string]model.Aircraft, error) {
	var aircrafts []model.Aircraft

	err := r.db.Where("icao24 IN ?", addresses).Find(&aircrafts).Error
	byAddress := make(map[string]model.Aircraft, len(aircrafts))

	for _, aircraft := range aircrafts {
		byAddress[aircraft.Icao24] = aircraft
	}

	return byAddress, err
}
