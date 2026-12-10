# Backend: handler, service and repository layers

## Why

Air Trail is a public portfolio piece, so the code is read as well as run. Today the backend works, but its structure hides how it works:

- Importing a package starts things. `env` loads `.env`, `database` connects, `models` migrates, and `routers` starts five goroutines, all in `init()`. `main.go` shows none of it.
- `internal/routers/` mixes HTTP handlers, business logic (grouping playback points, splitting flights, the METAR cache) and the whole Cat021 pipeline.
- Every query goes through the global `database.Pgsql`. The upstream client `api/cat021.go` queries the aircraft table itself.
- So any test in `api`, `database` or `routers` needs a database and a `.env`.

The goal is a backend whose layers a reader sees at once, and whose logic can be tested without a database.

## Goals

- `cmd/air-trail/main.go` wires everything in one place: config, database, repositories, upstream client, services, handlers, routes. Background work starts from `main`.
- No `init()` with side effects. Importing a package does nothing.
- **Handlers** bind and validate input, call a service, and turn its result or error into a response. No SQL and no upstream calls.
- **Services** hold the logic that is in handlers today, and the Cat021 pipeline. Each depends on small interfaces it defines itself.
- **Repositories** are the only code that uses GORM, one per table.
- **The upstream client** gets its base URLs from config and does not touch the database.
- The logic that moves out of handlers gets unit tests with fakes, without a database.

## Non-goals

- No change to endpoints, JSON fields, WebSocket messages, tables or timings. The frontend does not change.
- No new dependency (no DI framework, no code generation).
- No graceful shutdown, authentication or new config validation. Explicit wiring makes them easy later.
- `asmgcs`, `flightpath`, `hub`, `radar`, `stomp` and `multicast` stay as they are. They are already pure and tested.

## Anti-goals

- Layers for their own sake. An endpoint that only passes data through (airports, waypoints, photos) gets no service: its handler's interface is met by the repository or the upstream client directly.
- An interface for every struct. An interface exists where a consumer needs a fake in a test, and it is declared by that consumer.
- One generic repository for all tables.

## Approaches

- **A. Layers: handler, service, repository, wired in `main`.** Chosen. It is what "clean architecture" means to most readers, and each layer has one job.
- B. A package per feature (`internal/playback` with its own handler, service and queries). Closer to the frontend's structure, but the Cat021 pipeline touches almost every table, so the features would import each other.
- C. Keep `routers/` and only remove the globals and `init()`. Smallest, but handlers keep their logic and stay hard to test.

## Layout

```
cmd/air-trail/main.go   wiring: config → database → repositories → upstream → services → handlers → gin
cmd/import-*/           open the database through database.Open
internal/config/        Config from the environment; main loads .env first
internal/database/      Open(cfg) (*gorm.DB, error), Migrate(db)
internal/model/         structs shared by the layers: GORM models (Aircraft, Airport, Route, TrackPoint)
                        and JSON contracts (Cat021, Aftn, Metar, Waypoint, JetPhotos)
internal/repository/    AircraftRepository, AirportRepository, RouteRepository, TrackPointRepository
internal/upstream/      today's api/: a Client with base URLs; Cat021, Cat062 and Cat048 REST and streams,
                        AFTN, waypoints, JetPhotos, METAR
internal/service/       Tracking (follow the streams, live track store, publish, path storage, retention),
                        Playback, Flights, Paths (/tracks), Routes, Metar (with its cache), FlightPlans (AFTN)
internal/handler/       one file per endpoint group, websocket.go, and router.go, which registers every route
internal/asmgcs, flightpath, hub, radar, stomp, multicast   unchanged
```

`main` reads like this:

```go
cfg := config.Load()                       // exits when .env is missing, as today
db := must(database.Open(cfg.Database))
must0(database.Migrate(db))

aircraft := repository.NewAircraft(db)
trackPoints := repository.NewTrackPoints(db)
// ... airports, routes
up := upstream.New(cfg.Upstream)

tracking := service.NewTracking(up, aircraft, trackPoints)
go tracking.Run()                          // the five goroutines of today's routers init()

router := gin.Default()
// CORS and the static icons as today
handler.Register(router, handler.Deps{Tracking: tracking, Playback: service.NewPlayback(trackPoints, aircraft), ...})
```

Two moves of logic follow from the rules:

- Adding registration and type to tracks (`Cat021_AddAircraft`) moves from the upstream client to `Tracking`, through `AircraftRepository`.
- Converting a `Cat021` to a `TrackPoint` stays a method on the model, without database access.

The WebSocket handler keeps the client's bounding box as today (stored, not used). It gets `Subscribe`, `Unsubscribe` and `Latest` from `Tracking` instead of the package variables `cat021Hub` and `latestCat021`.

## Verification

This is a refactor, so the gate is "same behaviour", checked in three ways:

1. `go vet ./...`, `go build ./...` and the existing tests pass after every step.
2. New unit tests with fake repositories for the logic that leaves the handlers:
   - playback grouping: one track per aircraft, the latest non-blank callsign, registration and type joined in;
   - flights: split with `flightpath.FlightStarts`, newest first;
   - the METAR cache: kept 5 minutes, a 404 not cached;
   - the Tracking enrichment: a vehicle keeps its own registration.
3. Before and after on a running server (port 8099, the same database), compared with a script:
   - identical JSON for `/airports`, `/routes?callsigns=`, `/GIA408/route` and `/playback` over a fixed 10 minutes in the past;
   - the same fields and status codes for `/flights`, `/tracks`, `/metar`, `/waypoints`, `/:callsign/aftn` and `/jet_photos`;
   - the WebSocket sends the same Cat021 fields, a full batch every 5 s, and ground batches in between;
   - the frontend smoke check (live map, sheet, airport balloon, playback) against the new backend.

## Constraints

- Work on branch `refactor/layers` from `feat/flight-history`, one commit per step, each passing step 1 above.
- Run from the repo root: `.env`, `web/` and `data/` are read relative to it. The Dockerfile copies `.env`.
- `go run ./cmd/import-*` keeps working.
- Do not run the app with fake tracks on the real database. Tests use port 8099, never 9000.
- Commits `refactor(scope): message`; stage files by name.
- `CLAUDE.md` describes the new layout, and its references to the frontend's old paths (`src/utils/icons.ts`, `src/services/`, `src/hooks/`) are updated to `features/`.

## Left to the builder

- The names of constructors and methods, and how files are split inside `service/` and `handler/`.
- Whether a service is a struct with methods or a few functions, per service.
- The order of the steps, as long as each one passes the checks.
