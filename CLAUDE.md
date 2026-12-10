# Air Trail backend

Live aircraft tracking over Indonesia. This Go service follows upstream streams of ADS-B tracks (ASTERIX Cat021), radar (Cat048) and Soekarno-Hatta's ground radar (Cat062), adds aircraft registration and type from PostgreSQL, stores flight history, and sends the tracks to clients over WebSocket. It also proxies flight plan (AFTN), waypoint and photo APIs.

The frontend is a separate repo, `../../JavaScript/air-trail-frontend` (React + CesiumJS), with its own CLAUDE.md.

## Stack

Go 1.25, Gin, gorilla/websocket, GORM + PostgreSQL (pgx), paulmach/orb for GeoJSON, godotenv. Docker for deployment.

## Commands

```bash
go run ./cmd/air-trail                     # needs .env and a reachable PostgreSQL
go build -o build/air-trail.exe ./cmd/air-trail
go vet ./...
go test ./...
go run ./cmd/import-aircraft               # fills gaps in aircrafts_data from tar1090-db; safe to repeat
go run ./cmd/import-routes                 # replaces routes_data with VRS standing data; run every few months
go run ./cmd/import-csv                    # loads data/aircraftDatabase.csv; replaces rows, so run import-aircraft after it
./deploy.sh                                # docker build + run, reads .env
```

- Run everything from the repo root: `.env`, `web/` and `data/` are read relative to the working directory.
- Tests are in `internal/asmgcs`, `internal/hub`, `internal/radar`, `internal/stomp` and `internal/flightpath`. `test/websocket_test.js` is a manual WebSocket client, and `cmd/udp-test` a manual multicast listener.
- `gofmt -l` lists every file because the Windows checkout uses CRLF. Git stores LF.

## Layout

Standard Go layout: programs in `cmd/`, everything else in `internal/`.

| Path | Role |
|---|---|
| `cmd/air-trail/` | The server: Gin setup, CORS, static aircraft SVGs |
| `cmd/import-aircraft/` | Adds missing aircraft, registrations and types; never replaces known values |
| `cmd/import-routes/` | Imports where callsigns usually fly, with new codes for renamed Indonesian airports |
| `cmd/import-csv/` | Imports the OpenSky CSV |
| `internal/routers/` | One file per endpoint, `route.go` (registry), `websocket.go` (connection wrapper), `track_store.go` |
| `internal/api/` | Clients for upstream HTTP APIs and their response structs |
| `internal/database/` | Global `database.Pgsql` connection |
| `internal/database/models/` | GORM models: `aircrafts_data`, `airports_data`, `routes_data`, `track_points` |
| `internal/env/` | Loads `.env` |
| `internal/asmgcs/` | Tells vehicles from aircraft on the ground radar, and keeps the heading of what stands still |
| `internal/flightpath/` | Which positions to store, and where a flight starts |
| `internal/hub/` | Generic broadcast to subscribers |
| `internal/radar/` | Estimates speed, heading and a smoother position from radar plots |
| `internal/stomp/` | STOMP client for the upstream stream |
| `internal/multicast/` | UDP multicast reader, only used by `cmd/udp-test` |
| `web/static/icons/aircraft/` | SVG per ICAO type code; names must match the frontend's `src/utils/icons.ts` |
| `data/` | Large local data files, gitignored. Do not read the CSVs whole |

## Endpoints

| Route | Source |
|---|---|
| `GET /ws/cat021-track` | WebSocket; live tracks, see Cat021 flow |
| `GET /tracks?icao=` | Path of the latest flight from `track_points`: `[[longitude, latitude, flightLevel, unixMs], ...]` |
| `GET /playback?from=&to=&icao=` | Stored points in a range of unix ms, at most 15 minutes, of every aircraft or only `icao`: `[{icaoAddress, callsign, registration, aircraftType, points: [[unixMs, longitude, latitude, flightLevel, speed, heading], ...]}]` |
| `GET /flights?callsign=` | Stored flights with this ICAO callsign in the last 7 days, newest first: `[{icaoAddress, callsign, registration, aircraftType, from, to}]` in unix ms. Split with `flightpath.FlightStarts`. There is no index on callsign, so it reads all points of those days |
| `GET /airports` | `airports_data` table |
| `GET /waypoints` | `BASE_URL_NODE/geojson/waypoint` |
| `GET /:callsign/aftn` | `BASE_URL_NODE/aftn/{callsign}`; 404 when there is no data |
| `GET /:callsign/route` | `routes_data`: `["WIII", "WARR", "WAMM"]`, the usual route and not a flight plan; 404 when unknown |
| `GET /routes?callsigns=A,B` | The usual routes of up to 1,000 callsigns at once: `{"GIA408": ["WIII", "WARR"]}`; unknown callsigns are left out. For the airport board |
| `GET /metar?icao=` | The latest METAR of an airport from aviationweather.gov, decoded (`api.Metar`); 404 when it has none. Kept 5 minutes per airport, because upstream allows 100 requests a minute |
| `GET /jet_photos?reg=` | `JETPHOTOS_URL`; an upstream 404 gives an empty result |
| `GET /aircraft/{type}.svg` | `web/static/icons/aircraft` |

There is no authentication. Errors are returned as `{"message": "..."}`.

WebSocket messages:
- Server to client: a JSON array with all live aircraft, each a `Cat021` object or `{"icaoAddress": "...", "delete": true}`.
- Client to server: a `BBox` (`minLat`, `minLon`, `maxLat`, `maxLon`). It is stored, but filtering by it is commented out.

The JSON field names are the contract with the frontend. When `Cat021`, `Aftn`, `Airport`, `Waypoint` or the JetPhotos structs change, update the matching TypeScript interfaces in `src/services/` and `src/hooks/`.

## Adding an endpoint

Create `internal/routers/<name>.go`, declare a `Router{Name, Endpoint, Method, Handler}`, and append it to `ROUTERS` in that file's `init()`. `InitRouters` registers it, so `main.go` does not change. Upstream calls go in `internal/api/`, table queries in `internal/database/models/`.

## Startup happens in `init()`

Importing a package has side effects, in this order:
1. `internal/env` loads `.env` from the working directory and exits if it is missing.
2. `database` connects to PostgreSQL and exits on failure.
3. `database/models` runs `AutoMigrate`.
4. `routers` starts the Cat021 goroutines, which also write to `track_points`. Do not run the app with fake tracks on a real database.

So a test in `api`, `database` or `routers` needs a database and a `.env` in that package's own directory. `asmgcs`, `hub`, `radar`, `stomp` and `flightpath` are free of this.

## Cat021 flow

`followTracks` (upstream STOMP streams, Cat021, Cat062 and Cat048) → `liveTracks` → `publishCat021` (every 5 s) → `cat021Hub` → one `sendWsMessage` goroutine per client.

- The stream is `<service>/websocket/tracker/websocket`, topic `/topic/cat021tracks`, where `<service>` is `BASE_URL_BDG` without `/api`. Each (re)connect first loads all tracks over REST, so REST polling is the fallback while the stream is down.
- `liveTracks` (`internal/routers/track_store.go`) keeps the newest track per `icaoAddress`, because several sensors report the same aircraft. Tracks older than 2 minutes are dropped, and below 3,000 ft already after 20 s, because a landed aircraft goes silent (`maxAge`). The frontend uses the same limits. This uses the server clock, so keep it correct.
- Each publish adds registration and type from `aircrafts_data` (upstream sends neither), stores path points, and sends everything to every client as one batch, encoded and compressed once (`encodeTracks`). A slow client skips to the newest batch, and a client that stops reading is dropped after 10 s. A new client first gets `latestCat021`, encoded again so the position ages are right.
- Some transponders send no speed or heading. `parseADSB` then estimates them from the last positions with `radar.Tracker`, as for Cat048, but keeps the position.
- `mode3A` is the squawk, from Cat021 and Cat048 alike. Many reports leave it out, and Cat062 never has one; the frontend keeps the last one.
- `updateTimestamp` is always server time. `positionAgeMs` is how old the measured position was when the batch was encoded; the frontend animation depends on it.

## Ground radar (Cat062)

Cat021 goes silent when an aircraft touches down. Cat062 (`/cat-062-track`, `/topic/cat062tracks`) has aircraft and vehicles on the ground, but only at Soekarno-Hatta.

- `parseCat062` turns a track into a `Cat021`, with `asterixType` "Cat062", `onGround` (slower than 50 kt) and `vehicle`. Upstream's speed is in m/s here. Only source `ASMGCS` is used; `SDPS` has airborne aircraft that Cat021 also has.
- In `liveTracks`, Cat062 replaces Cat021 only after 8 s of Cat021 silence (`groundRadarDelay`); Cat021 takes over again at takeoff. `onGround` tracks are kept for 2 minutes.
- New Cat062 positions are also sent every second (`publishGround`), as small batches between the full ones. The frontend draws ground traffic late, and this keeps that delay short.
- Upstream's heading is 0 for anything that stands still and random below 3 kt, so `asmgcs.Headings` keeps the last one from when it moved, filled from `track_points` at startup. Without one, the heading is null and clients keep theirs.
- Vehicles and standing aircraft are not stored in `track_points`.

## Radar (Cat048)

Cat048 (`/cat-048-track`, `/topic/cat048tracks`) adds 45 to 70 aircraft that Cat021 does not see, mostly around Singapore, Bali, Sulawesi and Papua. Positions are 0.3 to 3 km off, with a different error per radar.

- `parseCat048` ignores the radar's own speed and heading: many radars send none, and some are wrong. `radar.Tracker` derives them from the last plots: a straight line through them, whose heading is that of their mean time (often 10 s old), plus the turn in the last 10 s from a parabola through them. The turn counts only when the parabolas through all plots, all but the last, and all but the last two agree, because one plot that is off bends a parabola's end. In turns that brought the median error from 14° to 9°, and kept it on straight flights. Anything slower than 50 kt is dropped, which also removes parked aircraft and test transponders (`PARROT`).
- In `liveTracks`, radar replaces another source, or another radar, only after 30 s of silence (`takeoverDelay`).
- Delete messages are ignored: they repeat an old position with a new time, and slow radars send one after every plot.
- A plot that would need more than 1,000 kt from the radar's previous one (plus 3 km) starts the aircraft over in `radar.Tracker`: radars sometimes place an aircraft hundreds of km away, without callsign or squawk (BLI and MAS853, 2026-12-09).
- Radar `MNO` (Manado) is skipped, because upstream places its aircraft 292 km too far south. Remove `misplacedRadar` once upstream fixes that.
- Upstream sometimes sends nothing from a radar about an aircraft for 5 minutes, until it deletes the old track.
- Tracks without an ICAO address are skipped, because they cannot be matched with the other sources.

## Flight history

`track_points` stores positions for flight paths and playback. `flightpath.NeedsPoint` decides what to store: a turn, climb, speed or callsign change, and at least one point a minute. Interpolate between points. That is about 750,000 rows (125 MB) a day, of which Cat048 is 40%. `flightpath.LatestFlight` decides where a flight starts: another callsign (blank ones are skipped), an hour of silence, or 20 minutes of silence between two positions below 10,000 ft, which means the aircraft was parked. `deleteOldPathPoints` removes points older than 90 days (`pathRetention`), every hour. The primary key is `(icao_address, time)`, with an index on `time` for playback and deletion. A stored position is sent to clients with `pathTimeMs`, so an open path grows live.

Upstream calls go through `get` in `internal/api/api.go` (30 s timeout, status check, `NotFoundError` on 404). The AFTN API wraps the flight plan in `data`, which is null for an unknown callsign. Its old source, `BASE_URL/get-aftn`, answered only 502 on 2026-12-09.

## Configuration

Copy `.env.example` to `.env`. Keys: `APP_ENV` (Gin mode: debug, release or test), `APP_PORT`, `BASE_URL_BDG`, `BASE_URL_NODE`, `JETPHOTOS_URL`, `POSTGRESQL_*`. The Dockerfile copies `.env` into the image, so do not push that image to a public registry.

Allowed origins live in two places: CORS in `cmd/air-trail/main.go` (localhost only) and the WebSocket `CheckOrigin` in `internal/routers/websocket.go` (localhost and the production domain).

## Conventions

- Commits: `feat(scope): message`, `fix(scope): message`.
- Nullable JSON and database fields are pointers.
- Stage files by name, never `git add .`.
