package models

import (
	"air-trail-backend/internal/database"
	"air-trail-backend/internal/model"
	"log"
)

func Airport_GetAll() ([]model.Airport, error) {
	var result []model.Airport
	rows := database.Pgsql.Find(&result)

	if rows.Error != nil {
		return nil, rows.Error
	}

	return result, nil
}

func init() {
	log.Println("[DATABASE] Running auto migration for table airports_data ...")
	if err := database.Pgsql.AutoMigrate(&model.Airport{}); err != nil {
		log.Printf("[DATABASE] Auto migration failed for table airports_data: %v\n", err)
	}
}
