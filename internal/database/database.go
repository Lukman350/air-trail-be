// Package database opens the PostgreSQL connection and creates the tables.
package database

import (
	"air-trail-backend/internal/config"
	"air-trail-backend/internal/model"
	"log"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// Open connects to PostgreSQL.
func Open(cfg config.DatabaseConfig) (*gorm.DB, error) {
	db, err := gorm.Open(postgres.Open(cfg.DSN()), &gorm.Config{})

	if err != nil {
		return nil, err
	}

	log.Printf("Connected to database %s at %s:%s", cfg.Name, cfg.Host, cfg.Port)

	return db, nil
}

// MustOpen connects and migrates, as every program here starts. It exits when the database is unreachable;
// a failed migration is only logged.
func MustOpen(cfg config.DatabaseConfig) *gorm.DB {
	db, err := Open(cfg)

	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}

	_ = Migrate(db)

	return db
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
