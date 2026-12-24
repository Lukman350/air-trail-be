package service

import (
	"air-trail-backend/internal/asmgcs"
	"air-trail-backend/internal/flightpath"
	"air-trail-backend/internal/hub"
	"air-trail-backend/internal/model"
	"air-trail-backend/internal/proximity"
	"air-trail-backend/internal/radar"
	"encoding/json"
	"errors"
	"log"
	"maps"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"github.com/paulmach/orb"
)

const publishInterval = 5 * time.Second

// New ground radar positions are sent in between. Clients cannot predict ground traffic, so they draw it late.
const groundInterval = time.Second

// Batches older than this mean that publishing hangs.
const maxPublishAge = time.Minute

// Radar points are smoothed after this long, when plots from both sides of them are in, and once more when all
// plots that radar.Smooth looks at are.
const (
	smoothDelay     = time.Minute
	lastSmoothDelay = 3 * time.Minute
)

// How long flight history is kept for playback.
const pathRetention = 90 * 24 * time.Hour

// TrackFeed is one upstream source of tracks: all of them over REST, and a stream of changes.
type TrackFeed struct {
	Name   string
	Get    func() ([]model.Cat021, error)
	Stream func(onTrack func(model.Cat021)) error // returns when the connection ends
}

// PathStore keeps the positions that make flight paths.
type PathStore interface {
	Save(points []model.TrackPoint) error
	Move(points []model.TrackPoint) error
	DeleteBefore(limit time.Time) (int64, error)
	LastHeadings(since time.Time, minSpeed float32) (map[string]float32, error)
	Between(from, to time.Time, icaoAddress string) ([]model.TrackPoint, error)
}

// RadarSmoother gives a better position for an earlier radar track, once later plots are known.
type RadarSmoother interface {
	SmoothRadar(radarName, icaoAddress string, at time.Time) (radar.Motion, bool)
}

// RouteLookup finds where callsigns usually fly.
type RouteLookup interface {
	UsualMany(callsigns []string) (map[string][]string, error)
}

// Tracking follows the live tracks, stores their paths and sends them to clients.
type Tracking struct {
	feeds    []TrackFeed
	aircraft AircraftLookup
	points   PathStore
	radar    RadarSmoother
	routes   RouteLookup

	live trackStore
	// Every client gets all live tracks as one batch; a slow client skips to the newest.
	hub *hub.Hub[*websocket.PreparedMessage]
	// latest lets a new client draw the map without waiting for the next batch.
	latest atomic.Pointer[[]model.Cat021]
}

func NewTracking(feeds []TrackFeed, aircraft AircraftLookup, points PathStore, radar RadarSmoother, routes RouteLookup) *Tracking {
	return &Tracking{
		feeds:    feeds,
		aircraft: aircraft,
		points:   points,
		radar:    radar,
		routes:   routes,
		live:     trackStore{tracks: make(map[string]model.Cat021), groundUpdates: make(map[string]time.Time), headings: asmgcs.Headings{}, radarOffsets: make(map[string]map[string]orb.Point), courses: make(map[string]course)},
		hub:      hub.New[*websocket.PreparedMessage](),
	}
}

// Start loads the headings of standing aircraft, then follows the feeds, publishes and deletes old points in the background.
func (t *Tracking) Start() {
	// Aircraft that stood still since before a restart. A day covers a night parked.
	start := time.Now()
	if headings, err := t.points.LastHeadings(start.Add(-24*time.Hour), asmgcs.MinHeadingSpeed); err != nil {
		log.Printf("[Cat021] Loading headings failed: %v", err)
	} else {
		t.live.headings = headings
		log.Printf("[Cat021] Loaded %d headings in %v", len(headings), time.Since(start).Round(time.Millisecond))
	}

	recent := t.recentManeuvers(start)
	t.live.restore(recent)

	for _, feed := range t.feeds {
		go t.follow(feed)
	}
	go t.publish(recent)
	go t.deleteOldPathPoints()
}

// Subscribe returns a channel of batches for one client.
func (t *Tracking) Subscribe() chan *websocket.PreparedMessage {
	return t.hub.Subscribe(1)
}

func (t *Tracking) Unsubscribe(updates chan *websocket.PreparedMessage) {
	t.hub.Unsubscribe(updates)
}

// Latest returns the last batch, encoded again because the positions have aged since. False before the first publish.
func (t *Tracking) Latest() (*websocket.PreparedMessage, bool, error) {
	latest := t.latest.Load()

	if latest == nil {
		return nil, false, nil
	}

	message, err := encodeTracks(*latest)

	return message, true, err
}

// Check returns an error when clients get no fresh aircraft: publishing hangs, or upstream sends no ADS-B, the main source.
func (t *Tracking) Check(now time.Time) error {
	latest := t.latest.Load()

	if latest == nil {
		return errors.New("No aircraft yet")
	}

	for _, track := range *latest {
		// Lost aircraft are still in the batch when upstream sends nothing
		if textOf(track.AsterixType) != "Cat021" || track.UpdateTimestamp.Sub(track.PositionTime) > maxTrackAge {
			continue
		}
		if now.Sub(*track.UpdateTimestamp) > maxPublishAge {
			return errors.New("Aircraft are no longer updated")
		}
		return nil
	}

	return errors.New("No ADS-B from upstream")
}

// follow keeps the live tracks current from a feed. While the stream is down, this loop polls REST.
func (t *Tracking) follow(feed TrackFeed) {
	for {
		if tracks, err := feed.Get(); err != nil {
			log.Printf("%s request failed: %v", feed.Name, err)
		} else {
			for _, track := range tracks {
				t.live.update(track)
			}
		}

		err := feed.Stream(t.live.update)
		log.Printf("%s stream ended: %v", feed.Name, err)

		time.Sleep(10 * time.Second)
	}
}

func (t *Tracking) publish(maneuvers maneuvers) {
	stored := make(map[string]flightpath.Point)
	parked := make(map[string]*parking)
	proximity := proximity.NewWatch()
	var unsmoothed, smoothedOnce []model.Cat021

	for {
		tracks := t.live.snapshot()
		t.addAircraft(tracks)
		maneuvers.add(t.storePathPoints(tracks, stored, parked))
		maneuvers.mark(tracks, time.Now())
		proximity.Mark(tracks, time.Now())
		unsmoothed = t.smoothRadarPoints(append(unsmoothed, tracks...), time.Now(), smoothDelay)
		smoothedOnce = t.smoothRadarPoints(append(smoothedOnce, tracks...), time.Now(), lastSmoothDelay)
		t.findDestinations(maneuvers, tracks, time.Now())
		tracks = maneuvers.withoutLanded(tracks, time.Now())

		t.latest.Store(&tracks)

		if message, err := encodeTracks(tracks); err != nil {
			log.Printf("Encoding tracks failed: %v", err)
		} else {
			t.hub.Publish(message)
		}

		t.publishGround(time.Now().Add(publishInterval))
	}
}

// recentManeuvers reads the latest path points, so that a restart does not hide who is holding.
func (t *Tracking) recentManeuvers(now time.Time) maneuvers {
	recent := maneuvers{}

	points, err := t.points.Between(now.Add(-maneuverWindow), now, "")
	if err != nil {
		log.Printf("Loading recent track points failed: %v", err)
	}
	recent.add(points)

	return recent
}

// publishGround sends new ground radar positions until the next full batch is due.
func (t *Tracking) publishGround(end time.Time) {
	sent := time.Now()

	for time.Until(end) > groundInterval {
		time.Sleep(groundInterval)

		now := time.Now()
		tracks := t.live.groundSince(sent)
		sent = now

		if len(tracks) == 0 {
			continue
		}

		t.addAircraft(tracks)

		if message, err := encodeTracks(tracks); err != nil {
			log.Printf("Encoding ground tracks failed: %v", err)
		} else {
			t.hub.Publish(message)
		}
	}

	time.Sleep(time.Until(end))
}

// addAircraft fills in registration and type from the aircraft table; upstream sends neither.
func (t *Tracking) addAircraft(tracks []model.Cat021) {
	addresses := make([]string, len(tracks))
	for i, track := range tracks {
		addresses[i] = *track.IcaoAddress
	}

	byAddress, err := t.aircraft.ByAddress(addresses)
	if err != nil {
		log.Printf("Aircraft lookup failed: %v", err)
	}

	for i := range tracks {
		// Some vehicles send the address of an aircraft
		if tracks[i].Vehicle {
			continue
		}

		aircraft := byAddress[addresses[i]]
		if aircraft.Registration != nil {
			tracks[i].Registration = aircraft.Registration
		}
		if aircraft.TypeCode != nil {
			tracks[i].AircraftType = aircraft.TypeCode
		}
	}
}

// storePathPoints saves the positions that matter for a path, marks them for the clients and returns them.
// stored holds the last saved point per aircraft, parked where it stands.
func (t *Tracking) storePathPoints(tracks []model.Cat021, stored map[string]flightpath.Point, parked map[string]*parking) []model.TrackPoint {
	var points []model.TrackPoint
	current := make(map[int]model.TrackPoint)
	live := make(map[string]bool, len(tracks))

	for i, track := range tracks {
		live[*track.IcaoAddress] = true

		if track.IsDelete() {
			continue
		}

		// No flight path for vehicles
		if track.Vehicle {
			continue
		}

		address := *track.IcaoAddress
		if parked[address] == nil {
			parked[address] = &parking{}
		}

		last, ok := stored[address]

		// More than one when a parked aircraft has left
		for _, point := range parked[address].add(track.TrackPoint()) {
			// Standing still adds nothing to a path
			if (track.OnGround && point.Speed < 2) || (ok && !flightpath.NeedsPoint(last, point.PathPoint())) {
				continue
			}

			points = append(points, point)
			last, ok = point.PathPoint(), true

			if point.Time.Equal(track.PositionTime) {
				current[i] = point
			}
		}
	}

	maps.DeleteFunc(stored, func(address string, _ flightpath.Point) bool { return !live[address] })
	maps.DeleteFunc(parked, func(address string, _ *parking) bool { return !live[address] })

	if err := t.points.Save(points); err != nil {
		log.Printf("Saving track points failed: %v", err)
		return nil
	}

	for _, point := range points {
		stored[point.IcaoAddress] = point.PathPoint()
	}
	for i, point := range current {
		tracks[i].PathTimeMs = point.Time.UnixMilli()
	}

	return points
}

// smoothRadarPoints moves the stored radar points to where the plots before and after them show the aircraft was.
// It returns the tracks that are too new for that.
func (t *Tracking) smoothRadarPoints(tracks []model.Cat021, now time.Time, delay time.Duration) []model.Cat021 {
	var points []model.TrackPoint
	var waiting []model.Cat021

	for _, track := range tracks {
		if track.PathTimeMs == 0 || track.RadarOffset == nil {
			continue
		}
		if now.Sub(track.PositionTime) < delay {
			waiting = append(waiting, track)
			continue
		}

		motion, ok := t.radar.SmoothRadar(textOf(track.SacSicName), *track.IcaoAddress, track.PositionTime)
		if !ok {
			continue
		}

		point := track.TrackPoint()
		point.Longitude = motion.Longitude + track.RadarOffset[0]
		point.Latitude = motion.Latitude + track.RadarOffset[1]
		point.Heading = float32(motion.Heading)
		points = append(points, point)
	}

	if err := t.points.Move(points); err != nil {
		log.Printf("Smoothing track points failed: %v", err)
	}

	return waiting
}

func (t *Tracking) deleteOldPathPoints() {
	for {
		if deleted, err := t.points.DeleteBefore(time.Now().Add(-pathRetention)); err != nil {
			log.Printf("Deleting old track points failed: %v", err)
		} else if deleted > 0 {
			log.Printf("Deleted %d old track points", deleted)
		}

		time.Sleep(time.Hour)
	}
}

// encodeTracks makes one message for all clients, so it is encoded and compressed only once.
func encodeTracks(tracks []model.Cat021) (*websocket.PreparedMessage, error) {
	batch := make([]any, len(tracks))

	for i, data := range tracks {
		if data.IsDelete() {
			batch[i] = map[string]any{"icaoAddress": data.IcaoAddress, "delete": true}
			continue
		}

		// Clients predict the current position from this; clocks may differ slightly.
		data.PositionAgeMs = max(0, time.Since(data.PositionTime).Milliseconds())
		batch[i] = data
	}

	body, err := json.Marshal(batch)
	if err != nil {
		return nil, err
	}

	return websocket.NewPreparedMessage(websocket.TextMessage, body)
}
