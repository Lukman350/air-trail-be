# Backend Layers Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Split the backend into handler, service and repository layers wired in `main`, with no side effects in `init()`, and the same behaviour.

**Architecture:** `cmd/air-trail/main.go` loads config, opens the database, builds repositories and the upstream client, then services, then handlers. Handlers only bind input and map errors. Services hold the logic and declare the small interfaces they need. Repositories are the only GORM users. The Cat021 pipeline becomes the `Tracking` service.

**Tech Stack:** Go 1.25, Gin, gorilla/websocket, GORM + pgx, godotenv. No new dependency.

**Spec:** `docs/superpowers/specs/2026-12-10-backend-clean-architecture-design.md`

## Global Constraints

- No change to endpoints, JSON fields, WebSocket messages, tables or timings. The frontend does not change.
- No new dependency (no DI framework, no code generation).
- `asmgcs`, `flightpath`, `hub`, `radar`, `stomp` and `multicast` stay as they are.
- An endpoint that only passes data through (airports, waypoints, photos, AFTN) gets no service.
- An interface exists where a consumer needs a fake in a test, and it is declared by that consumer. No generic repository.
- After every task: `go vet ./...`, `go build ./...` and `go test ./...` pass.
- Commits `refactor(scope): message`; stage files by name. No attribution lines.
- Do not run the app with fake tracks on the real database. Test server on port 8099, never 9000. Do not run `cmd/import-*` (they write to the real database); build them only.
- Error bodies stay `{"message": "..."}` with today's status codes and texts.

## Review Focus

1. Startup order: the last headings must be loaded from `track_points` before the streams start, or aircraft parked since before a restart lose their heading. `Tracking.Start` loads them synchronously, then starts the goroutines.
2. A missing `.env` still stops the server with "Error loading .env file". The `cmd/import-*` tools still load `.env` and migrate before they work.
3. A new WebSocket client still gets the latest batch at once (encoded again so ages are right), a client that stops reading is dropped after 10 s, and `CheckOrigin` is unchanged.
4. Error mapping per endpoint is unchanged: `/metar` 404 "No METAR for X" and 502 "Weather is not available right now"; `/jet_photos` 500 "There was an error when get jet photos"; `/:callsign/aftn` 404 for unknown; `/:callsign/route` 404 "No usual route found for X"; `/routes` 400 "At most 1000 callsigns"; `/playback` 400 "to must be after from, by at most 15 minutes".
5. Each feed keeps its own `radar.Tracker` used from one goroutine only (ADS-B in the Cat021 feed, radar in the Cat048 feed), as today.

Items 1, 3 and 4 are checked by the comparison in Task 6; item 2 by Step 6.4.

---

### Task 0: Baseline of today's server

**Files:** none in the repo. Script and output in `build/compare/` (gitignored).

- [ ] **Step 0.1:** Build today's server: `go build -o build/air-trail-before.exe ./cmd/air-trail`. Stop any test server on 8099, then run `APP_PORT=8099 build/air-trail-before.exe` from the repo root in the background.
- [ ] **Step 0.2:** Write `build/compare/capture.mjs <outDir>`: fetches from `http://localhost:8099` and writes one file per request with `{status, body}`:
  - `/airports`, `/routes?callsigns=GIA408,LNI112,XXX999`, `/GIA408/route`, `/XXX999/route`;
  - `/playback?from=F&to=F+600000` with F fixed at 2026-12-10 03:00 UTC, and the same with `&icao=` the first address it returns;
  - `/flights?callsign=GIA408`, `/tracks?icao=` that address, `/metar?icao=WIII`, `/metar?icao=XXXX`, `/waypoints`, `/GIA408/aftn`, `/XXX999/aftn`, `/jet_photos?reg=PK-GPG`;
  - error cases: `/playback?from=1&to=1`, `/routes` without `callsigns`, `/metar?icao=12`;
  - WebSocket `/ws/cat021-track` with `Origin: http://localhost:3000`: records for 12 s the time and size of each message and the set of keys of the first track.
- [ ] **Step 0.3:** Run it into `build/compare/before/`. Expected: every file present, `/airports` status 200.

### Task 1: Config

**Files:**
- Create: `internal/config/config.go`, `internal/config/config_test.go`

**Interfaces:**
- Produces: `type Config struct { Mode, Port string; Database DatabaseConfig; Upstream UpstreamConfig }`, `type DatabaseConfig struct { Host, User, Password, Name, Port string }`, `func (DatabaseConfig) DSN() string`, `type UpstreamConfig struct { BaseURLBDG, BaseURLNode, JetPhotosURL string }`, `func FromEnv() Config`, `func Load() Config`.

- [ ] **Step 1.1: Write the failing tests**

```go
func TestFromEnvDefaults(t *testing.T) // every key unset (t.Setenv then os.Unsetenv):
// Mode "debug", Port "8080", Database {localhost postgres "" air_trail_db 5432}, Upstream all ""
func TestFromEnvValues(t *testing.T) // APP_ENV=release, APP_PORT=9000, POSTGRESQL_HOST=db, BASE_URL_BDG=http://bdg/api ... read back
func TestDSN(t *testing.T)
// DatabaseConfig{"h","u","p","n","1"}.DSN() == "host=h user=u password=p dbname=n port=1 sslmode=disable TimeZone=Asia/Jakarta"
```

- [ ] **Step 1.2:** `go test ./internal/config/` → FAIL, undefined `FromEnv`.
- [ ] **Step 1.3:** Implement. Keys and defaults are today's: `APP_ENV` debug, `APP_PORT` 8080, `POSTGRESQL_HOST` localhost, `POSTGRESQL_USERNAME` postgres, `POSTGRESQL_PASSWORD` "", `POSTGRESQL_DBNAME` air_trail_db, `POSTGRESQL_PORT` 5432, `BASE_URL_BDG`, `BASE_URL_NODE`, `JETPHOTOS_URL` "". `Load` calls `godotenv.Load()` and `log.Fatal("Error loading .env file")` on error, then returns `FromEnv()`. An unset key gets the default; a set but empty key is empty, as `os.LookupEnv` does today.
- [ ] **Step 1.4:** `go test ./internal/config/` → PASS. `go vet ./... && go build ./...` → clean.
- [ ] **Step 1.5:** Commit `refactor(config): read the environment in one place`.

### Task 2: Shared model package

**Files:**
- Create: `internal/model/aircraft.go`, `airport.go`, `route.go`, `track_point.go` (GORM structs, `TableName`, `TrackPoint.PathPoint`), `cat021.go` (`Cat021`, `IsDelete`, `TrackPoint`, `valueOf`), `aftn.go`, `metar.go`, `waypoint.go`, `jetphotos.go`, `errors.go` (`NotFoundError`).
- Modify: `internal/database/models/*.go` (keep only query functions and `init`, on `model.*` types), `internal/api/*.go` (use `model.*`), `internal/routers/*.go`, `cmd/import-csv/main.go`.

**Interfaces:**
- Produces: `model.Aircraft`, `model.Airport`, `model.Route`, `model.TrackPoint`, `model.Cat021`, `model.Aftn`, `model.AftnAirport` (today's `api.Airport`, renamed because `model.Airport` is the table; same JSON), `model.Metar`, `model.MetarCloud`, `model.Waypoint`, `model.JetPhotoImage`, `model.JetPhotosResponse`, `model.NotFoundError{Message string}`.

- [ ] **Step 2.1:** Move the types with their tags and comments unchanged, then delete the originals. `model` imports only `flightpath`, `time` and `strings`.
- [ ] **Step 2.2:** `go vet ./... && go build ./... && go test ./...` → clean. This task adds no test: it moves types, and Task 6 compares the JSON.
- [ ] **Step 2.3:** Commit `refactor(model): one package for tables and JSON contracts`.

### Task 3: Database and repositories

**Files:**
- Modify: `internal/database/database.go` (add `Open` and `Migrate`; the `init` stays until Task 5 and calls `Open`)
- Create: `internal/repository/aircraft.go`, `airport.go`, `route.go`, `track_point.go`

**Interfaces:**
- Consumes: `config.DatabaseConfig`, `model.*`.
- Produces:
  - `func database.Open(cfg config.DatabaseConfig) (*gorm.DB, error)`; logs "Connected to database %s at %s:%s" as today.
  - `func database.Migrate(db *gorm.DB) error`: AutoMigrate Aircraft, Airport, Route, TrackPoint, logging each table as today.
  - `repository.NewAircraft(db) *Aircraft` with `ByAddress(addresses []string) (map[string]model.Aircraft, error)`.
  - `repository.NewAirports(db) *Airports` with `All() ([]model.Airport, error)`.
  - `repository.NewRoutes(db) *Routes` with `Get(callsign string) (*model.Route, error)` (nil when unknown) and `GetMany(callsigns []string) (map[string]string, error)`.
  - `repository.NewTrackPoints(db) *TrackPoints` with `Save([]model.TrackPoint) error`, `DeleteBefore(time.Time) (int64, error)`, `ForAircraftSince(icao string, since time.Time) ([]model.TrackPoint, error)` (oldest first), `ByCallsign(callsign string, since time.Time) ([]model.TrackPoint, error)`, `Between(from, to time.Time, icao string) ([]model.TrackPoint, error)`, `LastHeadings(since time.Time, minSpeed float32) (map[string]float32, error)`.

- [ ] **Step 3.1:** Write them with the queries of `database/models` verbatim. `TrackPoint_CurrentFlight` splits into `ForAircraftSince` here and the `LatestFlight` cut in the `Paths` service (Task 4). The `leadingZeros` regexp moves with `Routes`.
- [ ] **Step 3.2:** `go vet ./... && go build ./... && go test ./...` → clean. No unit test: these are queries, and Task 6 compares their results.
- [ ] **Step 3.3:** Commit `refactor(repository): one repository per table`.

### Task 4: Services for the logic in handlers

**Files:**
- Create: `internal/service/playback.go`, `flights.go`, `paths.go`, `routes.go`, `metar.go`, and a `_test.go` for each except `paths.go`.

**Interfaces:**
- Consumes: Task 3 method sets, through interfaces each service declares.
- Produces:
  - `type AircraftLookup interface { ByAddress([]string) (map[string]model.Aircraft, error) }`
  - `NewPlayback(points interface{ Between(from, to time.Time, icao string) ([]model.TrackPoint, error) }, aircraft AircraftLookup) *Playback`; `(*Playback).Tracks(from, to time.Time, icao string) ([]*PlaybackTrack, error)`; `const MaxPlaybackWindow = 15 * time.Minute`. `PlaybackTrack` is today's `playbackTrack`, exported, same JSON. The handler checks the window.
  - `NewFlights(points interface{ ByCallsign(string, time.Time) ([]model.TrackPoint, error) }, aircraft AircraftLookup) *Flights`; `(*Flights).Search(callsign string) ([]*FlightSummary, error)`; normalises the callsign (upper case, spaces removed) and searches 7 days.
  - `NewPaths(points interface{ ForAircraftSince(string, time.Time) ([]model.TrackPoint, error) }) *Paths`; `(*Paths).Latest(icao string) ([][4]float64, error)`: the last 24 h cut at `flightpath.LatestFlight`.
  - `NewRoutes(routes RouteStore) *Routes` (`RouteStore` has `Get` and `GetMany` as in Task 3); `Usual(callsign string) ([]string, error)` (nil, nil when unknown; trims spaces); `UsualMany(callsigns []string) (map[string][]string, error)`. Parsing the comma list and the 1,000 limit stay in the handler.
  - `NewMetar(source interface{ Metar(icao string) (*model.Metar, error) }) *Metar`; `(*Metar).Get(icao string) (*model.Metar, error)`: upper-cases, keeps a result 5 minutes, does not keep errors. A `now func() time.Time` field, `time.Now` by default, lets the test move the clock.

- [ ] **Step 4.1: Write the failing tests** with fake repositories (structs with fixed data or a func field):

```go
// playback_test.go
TestTracksGroupsByAircraft    // points A,A,B (by aircraft, then time) → 2 tracks, A with 2 points [unixMs, lon, lat, fl, speed, heading]
TestTracksKeepsLatestCallsign // A callsigns "GIA1","" → "GIA1"; "GIA1","GIA2" → "GIA2"
TestTracksJoinsAircraft       // lookup has A → Registration "PK-GPG", AircraftType "A333"; B unknown → both nil
TestTracksEmpty               // no points → empty non-nil slice (JSON [])
// flights_test.go
TestSearchSplitsFlights       // one aircraft at 10:00, 10:05, then 12:00 (an hour's silence) → 2 flights, newest first, From/To in unix ms
TestSearchNormalisesCallsign  // "gia 408" → repository called with "GIA408", summaries carry "GIA408"
// routes_test.go
TestUsualSplitsAirports       // "WIII-WARR-WAMM" → ["WIII","WARR","WAMM"]; unknown → nil, nil
TestUsualManySplits           // {"GIA408":"WIII-WARR"} → {"GIA408":["WIII","WARR"]}
// metar_test.go
TestMetarCachedFiveMinutes    // Get("wiii") twice within 4m59s → source called once, with "WIII"; at 5m01s → twice
TestMetarNotFoundNotCached    // source returns *model.NotFoundError → error returned; a second Get calls the source again
```

- [ ] **Step 4.2:** `go test ./internal/service/` → FAIL, undefined `NewPlayback` etc.
- [ ] **Step 4.3:** Implement by moving the logic out of `routers/playback.go`, `flights.go`, `tracks.go`, `usual_route.go` and `metar.go`. The handlers in `routers` keep working until Task 5 replaces them.
- [ ] **Step 4.4:** `go test ./internal/service/` → PASS; `go vet ./... && go build ./... && go test ./...` → clean.
- [ ] **Step 4.5:** Commit `refactor(service): playback, flights, paths, routes and METAR logic out of handlers`.

### Task 5: Upstream client, Tracking, handlers and wiring

One switch, because the `init` chain (env → database → models → routers) only goes away as a whole.

**Files:**
- Create: `internal/upstream/` (from `internal/api/`: `client.go` with `Client` and `get`, `tracks.go`, `cat021.go`, `cat062.go`, `cat048.go`, `aftn.go`, `waypoint.go`, `jetphotos.go`, `metar.go`)
- Create: `internal/service/tracking.go`, `track_store.go` (moved from `routers`), `tracking_test.go`
- Create: `internal/handler/router.go`, `websocket.go`, `tracks.go`, `airport.go`, `waypoint.go`, `jetphotos.go`, `aftn.go`, `routes.go`, `metar.go`, `playback.go`, `flights.go`
- Modify: `cmd/air-trail/main.go`, `cmd/import-aircraft/main.go`, `cmd/import-routes/main.go`, `cmd/import-csv/main.go`, `internal/database/database.go` (drop `init` and `Pgsql`)
- Delete: `internal/env/`, `internal/api/`, `internal/routers/`, `internal/database/models/`

**Interfaces:**
- Consumes: Tasks 1 to 4.
- Produces:
  - `upstream.New(cfg config.UpstreamConfig) *Client` holding the base URLs, the 30 s `http.Client`, and two `radar.Tracker`s (ADS-B and radar). Methods: `Cat021() ([]model.Cat021, error)`, `StreamCat021(func(model.Cat021)) error`, the same for `Cat062` and `Cat048`, `Aftn(callsign string) (*model.Aftn, error)`, `Waypoints() ([]model.Waypoint, error)`, `JetPhotos(reg string) (model.JetPhotosResponse, error)`, `Metar(icao string) (*model.Metar, error)`. Not found is `*model.NotFoundError`.
  - `service.TrackFeed struct { Name string; Get func() ([]model.Cat021, error); Stream func(func(model.Cat021)) error }`.
  - `service.NewTracking(feeds []TrackFeed, aircraft AircraftLookup, points PathStore) *Tracking`, where `PathStore` has `Save`, `DeleteBefore` and `LastHeadings` as in Task 3.
  - `(*Tracking).Start()`: loads the last headings (24 h, `asmgcs.MinHeadingSpeed`) synchronously, then starts one goroutine per feed, the publisher and the hourly deletion. Returns at once.
  - `(*Tracking).Subscribe() <-chan *websocket.PreparedMessage`, `Unsubscribe(<-chan *websocket.PreparedMessage)`, `Latest() (*websocket.PreparedMessage, bool, error)` (false when nothing was published yet; encoded again).
  - `(*Tracking).addAircraft(tracks []model.Cat021)`: today's `Cat021_AddAircraft` through `AircraftLookup`; on error it logs "Aircraft lookup failed" and goes on.
  - `handler.Deps struct { Tracking *service.Tracking; Playback *service.Playback; Flights *service.Flights; Paths *service.Paths; Routes *service.Routes; Metar *service.Metar; Airports *repository.Airports; Upstream *upstream.Client }` and `handler.Register(r gin.IRouter, d Deps)`, registering the 12 routes of the CLAUDE.md table (not the static icons, which stay in `main`).

- [ ] **Step 5.1: Write the failing tests** in `internal/service/tracking_test.go`:

```go
TestAddAircraftFillsRegistrationAndType // lookup has "8a003c" → PK-GPG, A333; a track with that address gets both
TestAddAircraftVehicleKeepsItsOwn       // Vehicle: true, Registration "FLTH01" → unchanged, AircraftType stays nil
TestAddAircraftKeepsUpstreamWhenUnknown // address not in lookup, AircraftType "B738" from Cat062 → still "B738"
```

- [ ] **Step 5.2:** `go test ./internal/service/ -run AddAircraft` → FAIL, undefined `NewTracking`.
- [ ] **Step 5.3:** Move `routers/cat021.go` and `track_store.go` into `service/tracking.go` and `track_store.go`. The package variables `liveTracks`, `cat021Hub` and `latestCat021` become `Tracking` fields, `models.TrackPoint_*` calls go through `PathStore`, and `api.Cat021_AddAircraft` becomes `addAircraft`. Timings and comments stay unchanged.
- [ ] **Step 5.4:** `go test ./internal/service/` → PASS.
- [ ] **Step 5.5:** Move `internal/api` to `internal/upstream` as `Client` methods. `streamTracks` derives the service URL from `c.cfg.BaseURLBDG` as today. `parseADSB` and `parseCat048` become methods, for their trackers.
- [ ] **Step 5.6:** Write `internal/handler`. Each handler is today's, with the model call replaced by the service, repository or client call, and the same status codes and messages (Review Focus 4). `websocket.go` keeps the upgrader, `CheckOrigin`, the 4096 read limit, the 10 s write deadline and the `BBox` storing; `Cat021Error` becomes an unexported `wsError`. The `/ws/cat021-track` handler sends `Latest()` first, then the subscription, as `sendWsMessage` does today.
- [ ] **Step 5.7:** Rewrite `main` in this order: `config.Load()`, `gin.SetMode`, `database.Open` (fatal on error: "Failed to connect to database: %v"), `database.Migrate` (log on error and go on, as today), repositories, `upstream.New`, services, `tracking.Start()`, `gin.Default()` with today's CORS and `/aircraft` static group, `handler.Register`, `router.Run`. The three import tools call `config.Load()`, `database.Open` and `database.Migrate` at the start of `main`.
- [ ] **Step 5.8:** Delete the old packages. `grep -rn "func init()" internal cmd` → nothing. `go vet ./... && go build ./... && go test ./...` → clean.
- [ ] **Step 5.9:** Commit `refactor: wire handlers, services and repositories in main`.

### Task 6: Same behaviour, and docs

**Files:**
- Modify: `CLAUDE.md`

- [ ] **Step 6.1:** Build `build/air-trail.exe`, stop the baseline server, run the new one on 8099, and run `capture.mjs` into `build/compare/after/`.
- [ ] **Step 6.2:** Compare. Expected:
  - byte-identical bodies and statuses for `/airports`, `/routes`, `/GIA408/route`, `/XXX999/route`, both `/playback` requests and the three error cases;
  - the same status and the same JSON keys for `/flights`, `/tracks`, `/metar`, `/waypoints`, both `/…/aftn` and `/jet_photos`, whose data changes with time;
  - WebSocket: a message at once, then full batches about every 5 s with small ground batches in between, and the same track keys.
- [ ] **Step 6.3:** Frontend smoke check on the new backend (Vite on 3000 with `VITE_API_URL=http://localhost:8099`): live map with aircraft, a plane sheet with its path, the WIII balloon with METAR, a playback start.
- [ ] **Step 6.4:** Rename `.env` to `.env.bak` for one run: `build/air-trail.exe` must exit with "Error loading .env file". Rename it back. `go build ./cmd/...` builds the import tools.
- [ ] **Step 6.5:** Update `CLAUDE.md`:
  - the Layout table;
  - "Adding an endpoint": a handler file and `Register`, a service if it has logic, a repository for a table;
  - "Startup happens in `init()`" becomes the order in `main`;
  - the Cat021 flow names (`Tracking`, `Start`, `addAircraft`);
  - "a test in `api`, `database` or `routers` needs a database" becomes only `repository` and `database`;
  - the frontend paths: `src/utils/icons.ts` → `src/features/traffic/model/icons.ts`, and `src/services/` and `src/hooks/` → `src/features/*/model/`.
- [ ] **Step 6.6:** Commit `docs: describe the layered backend` with `CLAUDE.md`.
