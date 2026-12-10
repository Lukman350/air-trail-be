package database

import (
	"air-trail-backend/internal/config"
	_ "air-trail-backend/internal/env" // loads .env before init reads it; goes in the wiring step
	"air-trail-backend/internal/model"
	"log"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

var Pgsql *gorm.DB

func init() {
	db, err := Open(config.FromEnv().Database)

	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
		return
	}

	Pgsql = db
}

// Open connects to PostgreSQL.
func Open(cfg config.DatabaseConfig) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.DSN()), &gorm.Config{})

	if err != nil {
		return nil, err
	}

	log.Printf("Connected to database %s at %s:%s", cfg.Name, cfg.Host, cfg.Port)

	return db, nil
}

// Migrate creates or updates the tables. It goes on after a failed table and returns the last error.
func Migrate(db *gorm.DB) error {
	tables := []struct {
		name  string
		model any
	}{
		{"aircrafts_data", &model.Aircraft{}},
		{"airports_data", &model.Airport{}},
		{"routes_data", &model.Route{}},
		{"track_points", &model.TrackPoint{}},
	}

	var last error

	for _, table := range tables {
		log.Printf("[DATABASE] Running auto migration for table %s ...", table.name)

		if err := db.AutoMigrate(table.model); err != nil {
			log.Printf("[DATABASE] Auto migration failed for table %s: %v\n", table.name, err)
			last = err
		}
	}

	return last
}
