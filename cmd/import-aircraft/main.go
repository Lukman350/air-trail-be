// Adds missing aircraft, registrations and types to aircrafts_data from tar1090-db.
// Run from the repo root, again whenever new aircraft show up without a type: go run ./cmd/import-aircraft
package main

import (
	"air-trail-backend/internal/database"
	"air-trail-backend/internal/config"
	"bufio"
	"compress/gzip"
	"log"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const source = "https://github.com/wiedehopf/tar1090-db/raw/refs/heads/csv/aircraft.csv.gz"

// Not in the source.
const extra = "8A0689;PK-APG;C172;00;CESSNA 172 Skyhawk;;;" // from api.adsbdb.com

// Known values are never replaced, because the source is sometimes wrong.
// A row is only filled in when both sides describe the same aircraft: an address can be reused.
const fill = `
INSERT INTO aircrafts_data AS old (icao24, registration, type_code, model, timestamp)
SELECT icao24, nullif(registration, ''), nullif(type_code, ''), nullif(model, ''), now()
FROM unnest($1::text[], $2::text[], $3::text[], $4::text[]) AS new (icao24, registration, type_code, model)
ON CONFLICT (icao24) DO UPDATE SET
	registration = coalesce(nullif(old.registration, ''), excluded.registration),
	type_code = coalesce(nullif(old.type_code, ''), excluded.type_code),
	model = coalesce(nullif(old.model, ''), excluded.model)
WHERE (coalesce(old.registration, '') = '' AND excluded.registration IS NOT NULL
	OR coalesce(old.type_code, '') = '' AND excluded.type_code IS NOT NULL)
	AND (coalesce(old.registration, '') = '' OR replace(old.registration, '-', '') = replace(excluded.registration, '-', ''))
	AND (coalesce(old.type_code, '') = '' OR old.type_code = excluded.type_code)`

var validAddress = regexp.MustCompile(`^[0-9a-f]{6}$`)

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

	var addresses, registrations, types, models []string
	seen := make(map[string]bool)

	add := func(line string) {
		// address;registration;type;flags;description;...
		fields := strings.Split(line, ";")
		address := strings.ToLower(fields[0])

		if len(fields) < 5 || !validAddress.MatchString(address) || seen[address] || fields[1]+fields[2] == "" {
			return
		}

		seen[address] = true
		addresses = append(addresses, address)
		registrations = append(registrations, fields[1])
		types = append(types, fields[2])
		models = append(models, fields[4])
	}

	lines := bufio.NewScanner(file)
	for lines.Scan() {
		add(lines.Text())
	}
	// A broken download must not be imported halfway.
	if err := lines.Err(); err != nil {
		log.Fatal(err)
	}
	add(extra)

	db, err := gdb.DB()
	if err != nil {
		log.Fatal(err)
	}

	result, err := db.Exec(fill, addresses, registrations, types, models)
	if err != nil {
		log.Fatal(err)
	}

	changed, _ := result.RowsAffected()
	log.Printf("%d aircraft read, %d added or completed", len(addresses), changed)
}
