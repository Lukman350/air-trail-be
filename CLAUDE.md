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
./deploy.sh                                # docker build + run, mounts .env; restarts by itself after a crash or reboot
```

- Run everything from the repo root: `.env`, `web/` and `data/` are read relative to the working directory.
- Tests are in `internal/config`, `internal/handler`, `internal/service`, `internal/asmgcs`, `internal/hub`, `internal/radar`, `internal/stomp`, `internal/upstream`, `internal/movement`, `internal/proximity` and `internal/flightpath`. `test/websocket_test.js` is a manual WebSocket client, and `cmd/udp-test` a manual multicast listener.
- `gofmt -l` lists every file because the Windows checkout uses CRLF. Git stores LF.

## Layout

Standard Go layout: programs in `cmd/`, everything else in `internal/`.

| Path | Role |
|---|---|
| `cmd/air-trail/` | The server: wires config, database, repositories, upstream client, services and handlers; CORS, static aircraft SVGs |
| `cmd/import-aircraft/` | Adds missing aircraft, registrations and types; never replaces known values |
| `cmd/import-routes/` | Imports where callsigns usually fly, with new codes for renamed Indonesian airports |
| `cmd/import-csv/` | Imports the OpenSky CSV |
| `internal/config/` | `Config` from `.env` and the environment |
| `internal/database/` | `Open`, `Migrate`, and `MustOpen` (both, as every program starts) |
| `internal/model/` | Shared structs: GORM tables (`aircrafts_data`, `airports_data`, `routes_data`, `track_points`) and JSON contracts (`Cat021`, `Aftn`, `Metar`, `Waypoint`, `Sigmet`, JetPhotos), `NotFoundError` |
| `internal/repository/` | One type per table; the only code that uses GORM |
| `internal/upstream/` | `Client` for the upstream APIs: track REST and streams, AFTN, waypoints, JetPhotos, METAR, SIGMET |
| `internal/service/` | Logic: `Tracking` (the Cat021 pipeline, `track_store.go`), `Playback`, `Flights`, `Paths`, `Routes`, `Metar`, `Sigmets` and `AirportStats` (with their caches). Each declares the interfaces it needs |
| `internal/handler/` | Binds input, calls a service, repository or the client, and answers; `router.go` registers every route, `websocket.go` the live socket |
| `internal/asmgcs/` | Tells vehicles from aircraft on the ground radar, and keeps the heading of what stands still |
| `internal/flightpath/` | Which positions to store, and where a flight starts |
| `internal/movement/` | Landings, takeoffs, go-arounds, holdings and taxi times from positions; `runways.csv` |
| `internal/proximity/` | Finds aircraft that are, or soon will be, close together |
| `internal/hub/` | Generic broadcast to subscribers |
| `internal/radar/` | Estimates speed, heading and a smoother position from radar plots |
| `internal/stomp/` | STOMP client for the upstream stream |
| `internal/multicast/` | UDP multicast reader, only used by `cmd/udp-test` |
| `web/static/icons/aircraft/` | SVG per ICAO type code; names must match the frontend's `src/features/traffic/model/icons.ts` |
| `data/` | Large local data files, gitignored. Do not read the CSVs whole |

## Endpoints

| Route | Source |
|---|---|
| `GET /ws/cat021-track` | WebSocket; live tracks, see Cat021 flow |
| `GET /tracks?icao=` | Path of the latest flight from `track_points`: `[[longitude, latitude, flightLevel, unixMs], ...]` |
| `GET /playback?from=&to=&icao=` | Stored points in a range of unix ms, at most 15 minutes, of every aircraft or only `icao`: `[{icaoAddress, callsign, registration, aircraftType, points: [[unixMs, longitude, latitude, flightLevel, speed, heading], ...]}]` |
| `GET /flights?callsign=` | Stored flights with this ICAO callsign in the last 7 days, newest first: `[{icaoAddress, callsign, registration, aircraftType, from, to}]` in unix ms. Split with `flightpath.FlightStarts`. There is no index on callsign, so it reads all points of those days |
| `GET /flights?icao=` | The same for one aircraft, but every stored flight (90 days), each with its own callsign. Uses the primary key |
| `GET /airports` | `airports_data` table |
| `GET /airport_stats?icao=&from=` | Traffic of the last 24 hours, or of the 24 hours from `from` (unix ms), from `track_points` (`AirportTraffic`): landings and takeoffs per hour and per runway, go-arounds, median taxi minutes. 404 when the airport's runways are unknown. The last 24 hours are kept 5 minutes per airport |
| `GET /waypoints` | `BASE_URL_NODE/geojson/waypoint` |
| `GET /:callsign/aftn` | `BASE_URL_NODE/aftn/{callsign}`; 404 when there is no data |
| `GET /:callsign/route` | `routes_data`: `["WIII", "WARR", "WAMM"]`, the usual route and not a flight plan; 404 when unknown |
| `GET /routes?callsigns=A,B` | The usual routes of up to 1,000 callsigns at once: `{"GIA408": ["WIII", "WARR"]}`; unknown callsigns are left out. For the airport board |
| `GET /metar?icao=` | The latest METAR of an airport from aviationweather.gov, decoded (`model.Metar`); 404 when it has none. Kept 5 minutes per airport, because upstream allows 100 requests a minute |
| `GET /sigmets` | Weather warnings in and near Indonesia (`model.Sigmet`) that have not ended, from aviationweather.gov: volcanic ash, thunderstorms, turbulence and others, with their areas. One list for everyone, kept 5 minutes; 502 when upstream fails |
| `GET /health` | For an uptime monitor: 200, or 503 when the database is unreachable, upstream sends no ADS-B, or publishing hangs (`Tracking.Check`) |
| `GET /jet_photos?reg=` | `JETPHOTOS_URL`; an upstream 404 gives an empty result |
| `GET /aircraft/{type}.svg` | `web/static/icons/aircraft` |

There is no authentication. Errors are returned as `{"message": "..."}`; use `fail` for unexpected ones, which logs the error and does not show it to the public.

The app is public, so `internal/handler/limit.go` limits requests: 300 a minute per visitor (429), and 4 at once for `/playback`, `/flights` and `/airport_stats` together, which read many rows (503 after 10 s of waiting). `/health` and the aircraft icons have no limit. The visitor's address is Cloudflare's `CF-Connecting-IP` (`TrustedPlatform` in `main.go`), which anyone can forge who reaches the server without Cloudflare.

WebSocket messages:
- Server to client: a JSON array with all live aircraft, each a `Cat021` object or `{"icaoAddress": "...", "delete": true}`.
- Client to server: a `BBox` (`minLat`, `minLon`, `maxLat`, `maxLon`). It is stored, but filtering by it is commented out.

The JSON field names are the contract with the frontend. When `Cat021`, `Aftn`, `Airport`, `Waypoint` or the JetPhotos structs change, update the matching TypeScript interfaces in the frontend's `src/features/*/model/`.

## Adding an endpoint

Add a handler method in `internal/handler/` and register it in `Register` (`router.go`). Logic goes in a service in `internal/service/`, which declares the interfaces it needs and gets a test with fakes; an endpoint that only passes data through calls a repository or the upstream client directly. Upstream calls go in `internal/upstream/`, table queries in `internal/repository/`, and new dependencies are wired in `cmd/air-trail/main.go`. Binding struct names appear in validation errors that clients see, so do not rename them casually.

## Startup

Importing a package does nothing; `main` does it in this order:
1. `config.Load` reads `.env` from the working directory and exits if it is missing.
2. `database.MustOpen` connects to PostgreSQL (exits on failure) and migrates.
3. Repositories, the upstream client and the services are built.
4. `Tracking.Start` loads the last headings and the last 20 minutes of `track_points`, puts aircraft above 10,000 ft back where they were last stored (`restore`), then starts the feed, publish and cleanup goroutines, which also write to `track_points`. Do not run the app with fake tracks on a real database.
5. Gin registers the handlers and listens.

Only `repository` and `database` need a database to test. `service`, `config`, `asmgcs`, `hub`, `radar`, `stomp`, `upstream`, `movement`, `proximity` and `flightpath` test without one.

## Cat021 flow

`Tracking.follow` (one per feed: upstream STOMP streams Cat021, Cat062 and Cat048) → `Tracking.live` → `publish` (every 5 s) → `Tracking.hub` → one `sendTracks` goroutine per client.

- The stream is `<service>/websocket/tracker/websocket`, topic `/topic/cat021tracks`, where `<service>` is `BASE_URL_BDG` without `/api`. Each (re)connect first loads all tracks over REST, so REST polling is the fallback while the stream is down.
- `Tracking.live` (`internal/service/track_store.go`) keeps the newest track per `icaoAddress`, because several sensors report the same aircraft. Tracks older than 2 minutes are dropped, and below 3,000 ft already after 20 s, because a landed aircraft goes silent (`maxAge`). Above 10,000 ft they stay for up to 30 minutes, see Lost aircraft. The frontend uses the same limits. This uses the server clock, so keep it correct.
- Each publish adds registration and type from `aircrafts_data` (`addAircraft`; upstream sends neither), stores path points, and sends everything to every client as one batch, encoded and compressed once (`encodeTracks`). A slow client skips to the newest batch, and a client that stops reading is dropped after 10 s. A new client first gets `Tracking.Latest`, encoded again so the position ages are right.
- Some transponders send no speed or heading. `parseADSB` then estimates them from the last positions with `radar.Tracker`, as for Cat048, but keeps the position.
- A position's time is the sensor's own (`timeOfMessage`, `measuredAt`) for Cat021 and Cat062. Upstream's `updateTimestamp` is up to 2 s later, by a varying amount, which put ADS-B 36 m (median) before or behind the aircraft instead of 6 m (2026-12-24). Cat048 has no sensor time.
- `mode3A` is the squawk, from Cat021 and Cat048 alike. Many reports leave it out, and Cat062 never has one; the frontend keeps the last one.
- `updateTimestamp` is always server time. `positionAgeMs` is how old the measured position was when the batch was encoded; the frontend animation depends on it.

## Lost aircraft

Sensors lose aircraft in the air for minutes at a time; upstream often sends nothing for 5 minutes. An aircraft above 10,000 ft and faster than 100 kt (`canBeLost`) is therefore sent until it should have arrived, at most 30 minutes after its last position (`maxLostAge`), and clients draw it where it should be. The rules are in `internal/service/lost.go`, chosen on gaps in four days of `track_points` (2026-12-24):

- Flying straight on is 0.5 km off after 2 to 3 minutes, 2 km after 3 to 5 and 11 km after 5 to 10 (median). Below 10,000 ft it is 6 km after 2 to 3 minutes, because half of the aircraft turn, so those are dropped as before.
- `destination` is where the leg of the callsign's usual route ends that fits the position and heading (`destination.go`), known for 80%. After 10 minutes clients turn to it. After 20 to 30 minutes that is 31 km off (p90 76), straight on 33 (p90 152), and flying there from the start 39 (p90 88). Without a destination, or when circling, an aircraft is sent for 10 minutes.
- Of the aircraft that came back within 5 hours, 80% did so within 10 minutes and 95% within 30. The arrival time (`timeTo`, as in the frontend's `flightTimes.ts`) had passed for only 17 of 6,383 that came back within 30 minutes. Without the 30 minutes there would be 184 estimated aircraft on the map, because many leave our coverage for hours; now it is about 43.
- `airports.csv` has the airports of the frontend's `airports.json`, because `airports_data` only has Indonesia's.
- `circling` is set for an aircraft that turned 80° in 90 seconds or was holding in the last 5 minutes. Clients then keep it in place: for these the last position is nearer to where they come back (22 instead of 46 km while holding).
- `withoutLanded` leaves out a lost aircraft that at its last rate of descent is below 10,000 ft by now, because it has perhaps landed and switched off its transponder, and one that was seen for less than 2 minutes, which may be an error of a radar. Clients remove it 30 s later.
- Upstream's delete messages are ignored for these aircraft: ADS-B tracks are deleted 3 s after a report (median), and two thirds of the aircraft come back.
- Lost aircraft are not stored in `track_points`, and `Tracking.Check` does not count them. After a restart they come back from `track_points` (`restore`), because upstream may only list an older position: QFA37 went back 8 minutes (2026-12-24). For the same reason `withoutLanded` leaves out a lost aircraft whose path has a newer point.

## Ground radar (Cat062)

Cat021 goes silent when an aircraft touches down. Cat062 (`/cat-062-track`, `/topic/cat062tracks`) has aircraft and vehicles on the ground, but only at Soekarno-Hatta.

- `parseCat062` turns a track into a `Cat021`, with `asterixType` "Cat062", `onGround` (slower than 50 kt) and `vehicle`. Upstream's speed is in m/s here. Only source `ASMGCS` is used; `SDPS` has airborne aircraft that Cat021 also has.
- In `Tracking.live`, Cat062 replaces Cat021 only after 8 s of Cat021 silence (`groundRadarDelay`); Cat021 takes over again at takeoff. `onGround` tracks are kept for 2 minutes.
- New Cat062 positions are also sent every second (`publishGround`), as small batches between the full ones. The frontend draws ground traffic late, and this keeps that delay short.
- Upstream's heading is 0 for anything that stands still and random below 3 kt, so `asmgcs.Headings` keeps the last one from when it moved, filled from `track_points` at startup. Without one, the heading is null and clients keep theirs.
- Vehicles and standing aircraft are not stored in `track_points`.
- Buildings reflect the radar, which moves parked aircraft up to 90 m, at up to 18 kt (pier B, 2026-12-11). `parking` (`internal/service/clean_path.go`) keeps an aircraft that stood still for 2 minutes in place in its path until it is 100 m away, then adds the way out. The live position still jumps.

## Radar (Cat048)

Cat048 (`/cat-048-track`, `/topic/cat048tracks`) adds 45 to 70 aircraft that Cat021 does not see, mostly around Singapore, Bali, Sulawesi and Papua. Positions are 0.3 to 3 km off, with a different error per radar.

- `radar.Tracker` derives position, speed and heading from the plots of one radar, because many radars send no speed or heading, their own speed is up to 60 kt off and their own heading 13° behind in turns. It is an interacting multiple model filter (`filter.go`): one Kalman filter each for straight flight and for turns of 1.5 and 3° a second to both sides, weighed by how well each foretells the plots. It measures how far off the plots are on the way, because that differs per radar and distance. Its settings were chosen next to ADS-B (2026-12-24). On another recording it was a little better than the line or parabola it replaced on straight flight, the same in turns for fast radars and 436 instead of 613 m off for slow ones. Its biggest gain is that it swings less: with it, aircraft near Singapore are drawn half as far beside their course.
- `parseCat048` drops anything slower than 50 kt, which also removes parked aircraft and test transponders (`PARROT`).
- In `Tracking.live`, radar replaces another source, or another radar, only after 30 s of silence (`takeoverDelay`).
- `trackStore.correctRadar` moves radar positions to where the other sources see the aircraft, or it slides sideways at every takeover. It measures each radar's offset per aircraft while the other source is at most 10 s old, and keeps it until the aircraft is gone. That brought the error against ADS-B from 7.5 to 1.3 km (p90, 2026-12-11). An aircraft that only radar has seen keeps the radar's error.
- `trackStore.followCourse` keeps a radar track on the aircraft's last ADS-B course for up to 5 minutes, with that speed and heading, until radar sees it 1.5 km or 15° off for 10 s. So during a gap in ADS-B radar only confirms a straight flight, and a turn shows 10 s later.
- The live position can only use plots until now. A minute after a radar point is stored, `smoothRadarPoints` moves it to where the plots before and after it show the aircraft (`radar.Smooth`, plus the same offset). That is why a path is smoother when it is opened again. In a replay of 20 minutes, corners over 30° in stored paths went from 225 to 70, and with `fillGaps` to 41 (2026-12-24). It removes the noise, not the radar's own offset of hundreds of metres.
- Radars far away send a plot every 16 to 24 s, up to 2.5 km off, now left and now right (Palembang, 280 km from TNU678, 2026-12-24). In the 70 s that the parabola looks around there are too few of those, and it weaves along. So `radar.Smooth` first tries a straight line through up to 3 minutes to both sides, which counts only when the plots scatter around it as much as from one to the next; otherwise the aircraft turned. Points are smoothed a second time after 3 minutes, when all those plots are in. Next to ADS-B the error on straight flight went from 991 to 623 m for Banjarmasin and from 661 to 525 m for Palembang (p90), and turns stayed the same except for Palembang's (median 382 to 562 m, only 30 plots). The live position still weaves, because it cannot know later plots.
- Delete messages are ignored: they repeat an old position with a new time, and slow radars send one after every plot.
- A plot that would need more than 1,000 kt from the radar's previous one (plus 3 km) starts the aircraft over in `radar.Tracker`: radars sometimes place an aircraft hundreds of km away, without callsign or squawk (BLI and MAS853, 2026-12-09).
- Radar `MNO` (Manado) is skipped, because upstream places its aircraft 292 km too far south. Remove `misplacedRadar` once upstream fixes that.
- Upstream often sends nothing from a radar about an aircraft for 5 minutes, until it deletes the old track; seconds later the same track is back. In 45 minutes of the stream (2026-12-24) this was 1,035 of the 1,666 silences over a minute, on all radars. `/cat-048-track` has nothing newer meanwhile, so only upstream can fix it.
- Tracks without an ICAO address are skipped, because they cannot be matched with the other sources.

## Flight history

`track_points` stores positions for flight paths and playback. `flightpath.NeedsPoint` decides what to store: a turn, climb, speed or callsign change, and at least one point a minute. Interpolate between points. That is about 750,000 rows (125 MB) a day, of which Cat048 is 40%. `flightpath.LatestFlight` decides where a flight starts: another callsign (blank ones are skipped), an hour of silence, or 20 minutes of silence between two positions below 10,000 ft, which means the aircraft was parked. `deleteOldPathPoints` removes points older than 90 days (`pathRetention`), every hour. The primary key is `(icao_address, time)`, with an index on `time` for playback and deletion. `cleanPath` runs on stored points too, for `/tracks` and `/playback`: it applies `parking`, and drops the last point before ADS-B returns when radar had the aircraft beside or ahead of its course. Last, `fillGaps` adds estimated points on a curve where an aircraft turned 15° or more during 15 s to 4 minutes without points, as after a restart, when the curve is as long as the aircraft flew. These points are not stored or marked. A stored position is sent to clients with `pathTimeMs`, so an open path grows live.

Upstream calls go through `Client.get` in `internal/upstream/client.go` (30 s timeout, status check, `NotFoundError` on 404). The AFTN API wraps the flight plan in `data`, which is null for an unknown callsign. Its old source, `BASE_URL/get-aftn`, answered only 502 on 2026-12-09.

## Movements

`movement.Find` reads the points of one aircraft. An approach is flight along a runway's centre line, below about the 3 degree path. It is a landing when the aircraft slows down on the ground, or when it disappears below 2,000 ft, because ADS-B is often lost there. It is a go-around when the aircraft was below 2,000 ft and then climbs 700 ft; a touch-and-go looks the same, so training fields such as Adisucipto (WAHH) have many. A takeoff is a climb along a runway after being on the ground or unseen. Away from Soekarno-Hatta takeoffs are often first seen kilometres out, after a turn, and are then missed (Bali on 2026-12-10: 77 landings, 27 takeoffs in 10 hours).

- `IsHolding`: a whole lap within 12 minutes, back within 8 km of where it began, above 3,000 ft. Above 10,000 ft two thirds of a lap (240°) is enough while the aircraft still turns and does not climb, which marks a holding about a minute earlier, and also those that end within a lap. Of 582 such marks in five days of `track_points`, 571 were on aircraft that turned a whole circle (2026-12-24). Training and survey flights fly laps too.
- `service/maneuvers.go` runs both on the live path points, and sets `maneuver` ("holding" or "goAround") in the full batches, for 3 and 10 minutes after they were last seen. At startup it reads the last 20 minutes of `track_points`, so a restart does not hide who is holding.
- Taxi times need the ground radar, so they exist only for Soekarno-Hatta. They run from the landing to within 100 m of the stand, and back.
- `runways.csv` is from OurAirports (public domain): 135 runways of the 122 airports in `airports_data` whose runway ends it knows. Another 127, mostly airstrips, have none.

## Close aircraft

`proximity.Watch` compares all live aircraft before each full batch and sets `near` on both of a pair: the other's address, distance and height between them now, and how close they get within two minutes when both fly straight on. It marks pairs that come within 3 NM while less than 700 ft apart, both above 10,000 ft, in three looks in a row. Lower down, parallel approaches, visual flights and flying schools are close all the time.

- Radar mixes up aircraft that pass above each other: one gets the other's altitude, even its callsign, for up to a minute (GIA147 and CTV917, 2026-12-08). Every close pair that was checked in 38 hours of `track_points` above 10,000 ft was such a mix-up or normal traffic, except two small aircraft flying together in Papua. So an aircraft whose altitude jumps 900 ft, whose speed is impossible (over 700 kt, from a wrong position), or that is new, is left out for 90 s.
- Aircraft that climb or descend towards each other do not count until they are at nearly the same altitude, because the altitude they are cleared to is unknown; predicting it gave 145 marks in those 38 hours. The rule as it is gave 5.
- After a restart it needs 90 s before it marks anything.

## Configuration

Copy `.env.example` to `.env`. Keys: `APP_ENV` (Gin mode: debug, release or test), `APP_PORT`, `BASE_URL_BDG`, `BASE_URL_NODE`, `JETPHOTOS_URL`, `POSTGRESQL_*`. `.env` is not in the Docker image (`.dockerignore`); `deploy.sh` mounts it. Images from before 2026-12-24 do contain it, so do not push those to a public registry.

In production the frontend and the API share one domain (`/api` is proxied here), so CORS does not matter there. Allowed origins live in two places: CORS in `cmd/air-trail/main.go` (localhost only) and the WebSocket `CheckOrigin` in `internal/handler/websocket.go` (localhost and the production domain).

## Conventions

- Commits: `feat(scope): message`, `fix(scope): message`.
- Nullable JSON and database fields are pointers.
- Stage files by name, never `git add .`.
