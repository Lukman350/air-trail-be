// Replaces routes_data with the routes of Virtual Radar Server's standing data (CC0).
// Run from the repo root, again every few months: go run ./cmd/import-routes
package main

import (
	"air-trail-backend/internal/database"
	"air-trail-backend/internal/config"
	"compress/gzip"
	"encoding/csv"
	"log"
	"net/http"
	"strings"
	"time"
)

const source = "https://vrs-standing-data.adsb.lol/routes.csv.gz"

// The source still has the old codes of these Indonesian airports.
var newCodes = strings.NewReplacer(
	"WADW", "WATU", "WAML", "WAFF", "WAOP", "WAGG", "WAWJ", "WAFJ", "WIOM", "WIDM",
	"WIPA", "WIJJ", "WIPK", "WIKK", "WITG", "WIML", "WITM", "WIMA",
)

func main() {
	gdb := database.MustOpen(config.Load().Database) // creates the table

	client := http.Client{Timeout: 5 * time.Minute}

	response, err := client.Get(source)
	if err != nil {
		log.Fatal(err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		log.Fatalf("%s: %s", source, response.Status)
	}

	file, err := gzip.NewReader(response.Body)
	if err != nil {
		log.Fatal(err)
	}

	// Callsign,Code,Number,AirlineCode,AirportCodes
	rows, err := csv.NewReader(file).ReadAll()
	if err != nil {
		log.Fatal(err)
	}

	// A changed or broken source must not empty the table.
	if len(rows) < 100_000 || len(rows[0]) != 5 || rows[0][4] != "AirportCodes" {
		log.Fatalf("unexpected content: %d rows", len(rows))
	}

	var callsigns, airports []string

	for _, row := range rows[1:] {
		if strings.Contains(row[4], "-") {
			callsigns = append(callsigns, row[0])
			airports = append(airports, newCodes.Replace(row[4]))
		}
	}

	db, err := gdb.DB()
	if err != nil {
		log.Fatal(err)
	}

	tx, err := db.Begin()
	if err != nil {
		log.Fatal(err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec("DELETE FROM routes_data"); err != nil {
		log.Fatal(err)
	}

	result, err := tx.Exec(`INSERT INTO routes_data (callsign, airports)
		SELECT * FROM unnest($1::text[], $2::text[]) ON CONFLICT DO NOTHING`, callsigns, airports)
	if err != nil {
		log.Fatal(err)
	}

	if err := tx.Commit(); err != nil {
		log.Fatal(err)
	}

	added, _ := result.RowsAffected()
	log.Printf("%d routes imported", added)
}
