package repository

import (
	"air-trail-backend/internal/model"

	"gorm.io/gorm"
)

// Airports reads airports_data.
type Airports struct{ db *gorm.DB }

func NewAirports(db *gorm.DB) *Airports { return &Airports{db} }

func (r *Airports) All() ([]model.Airport, error) {
	var result []model.Airport

	if err := r.db.Find(&result).Error; err != nil {
		return nil, err
	}

	return result, nil
}
