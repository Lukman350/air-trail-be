// Imports data/aircraftDatabase.csv (OpenSky) into aircrafts_data. It replaces existing rows,
// so run cmd/import-aircraft afterwards. Run from the repo root: go run ./cmd/import-csv
package main

import (
	"air-trail-backend/internal/config"
	"air-trail-backend/internal/database"
	"air-trail-backend/internal/model"
	"encoding/csv"
	"fmt"
	"log"
	"os"
	"strings"
	"time"
)

func main() {
	db := database.MustOpen(config.Load().Database)

	f, err := os.Open("data/aircraftDatabase.csv")
	if err != nil {
		log.Fatalf("Unable to open CSV: %v", err)
	}
	defer f.Close()

	reader := csv.NewReader(f)
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil {
		log.Fatalf("Unable to read CSV: %v", err)
	}

	// Skip header and insert rows
	for i, row := range records {
		if i == 0 {
			continue
		}

		// 'icao24','timestamp','acars','adsb','built','categoryDescription','country','engines','firstFlightDate','firstSeen','icaoAircraftClass','lineNumber','manufacturerIcao','manufacturerName','model','modes','nextReg','notes','operator','operatorCallsign','operatorIata','operatorIcao','owner','prevReg','regUntil','registered','registration','selCal','serialNumber','status','typecode','vdl'

		// '8a003c','2017-09-15 00:10:03',0,0,,'',Indonesia,'',,,L2J,'',AIRBUS,Airbus,A330 341,0,'','','',INDONESIA,'',GIA,Garuda Indonesia,'',,,PK-GPG,'','165','',A333,0

		aircraft := model.Aircraft{
			Icao24:           safeGet(row, 0),
			Country:          optional(row, 6),
			Registration:     optional(row, 26),
			ManufacturerIcao: optional(row, 12),
			ManufacturerName: optional(row, 13),
			Model:            optional(row, 14),
			TypeCode:         optional(row, 30),
			Operator:         optional(row, 18),
			OperatorCallsign: optional(row, 19),
			OperatorIata:     optional(row, 20),
			OperatorIcao:     optional(row, 21),
			Owner:            optional(row, 22),
		}

		row1 := safeGet(row, 1)
		if row1 == "" {
			now := time.Now().Local()
			aircraft.Timestamp = &now
		} else {
			timestamp, err := time.Parse(time.DateTime, row1)

			if err == nil {
				aircraft.Timestamp = &timestamp
			}
		}

		fmt.Printf("Saving row (icao24=%s)\n", safeGet(row, 0))

		// Insert or update on conflict
		if err := db.Save(&aircraft).Error; err != nil {
			log.Printf("❌ Error saving row %d (icao24=%s): %v", i, safeGet(row, 0), err)
		}
	}

	fmt.Println("✅ Import complete with GORM!")
}

func safeGet(row []string, idx int) string {
	if idx < len(row) {
		return strings.Trim(row[idx], "'\" ")
	}
	return ""
}

// optional stores empty CSV fields as NULL.
func optional(row []string, idx int) *string {
	if value := safeGet(row, idx); value != "" {
		return &value
	}
	return nil
}
