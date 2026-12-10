package models

import (
	"air-trail-backend/internal/database"
	"air-trail-backend/internal/model"
	"log"
)

// Aircraft_ByAddress returns the known aircraft among the addresses, by address.
func Aircraft_ByAddress(addresses []string) (map[string]model.Aircraft, error) {
	var aircrafts []model.Aircraft

	err := database.Pgsql.Where("icao24 IN ?", addresses).Find(&aircrafts).Error
	byAddress := make(map[string]model.Aircraft, len(aircrafts))

	for _, aircraft := range aircrafts {
		byAddress[aircraft.Icao24] = aircraft
	}

	return byAddress, err
}

func init() {
	log.Println("[DATABASE] Running auto migration for table aircrafts_data ...")
	if err := database.Pgsql.AutoMigrate(&model.Aircraft{}); err != nil {
		log.Printf("[DATABASE] Auto migration failed for table aircrafts_data: %v\n", err)
	}
}
