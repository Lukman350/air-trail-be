package routers

import (
	"air-trail-backend/internal/api"
	"air-trail-backend/internal/asmgcs"
	"air-trail-backend/internal/database/models"
	"air-trail-backend/internal/flightpath"
	"air-trail-backend/internal/hub"
	"air-trail-backend/internal/model"
	"encoding/json"
	"log"
	"maps"
	"sync/atomic"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var Cat021Router Router = Router{
	Name:     "Cat021 Track",
	Endpoint: "/ws/cat021-track",
	Handler:  cat021Handler,
	Method:   GET,
}

const publishInterval = 5 * time.Second

// New ground radar positions are sent in between. Clients cannot predict ground traffic, so they draw it late.
const groundInterval = time.Second

// How long flight history is kept for playback.
const pathRetention = 90 * 24 * time.Hour

var liveTracks = trackStore{tracks: make(map[string]model.Cat021), groundUpdates: make(map[string]time.Time), headings: asmgcs.Headings{}}

// Every client gets all live tracks as one batch; a slow client skips to the newest.
var cat021Hub = hub.New[*websocket.PreparedMessage]()

// latestCat021 lets a new client draw the map without waiting for the next batch.
var latestCat021 atomic.Pointer[[]model.Cat021]

func init() {
	ROUTERS = append(ROUTERS, Cat021Router)

	// Aircraft that stood still since before a restart. A day covers a night parked.
	start := time.Now()
	if headings, err := models.TrackPoint_LastHeadings(start.Add(-24*time.Hour), asmgcs.MinHeadingSpeed); err != nil {
		log.Printf("[Cat021] Loading headings failed: %v", err)
	} else {
		liveTracks.headings = headings
		log.Printf("[Cat021] Loaded %d headings in %v", len(headings), time.Since(start).Round(time.Millisecond))
	}

	go followTracks("Cat021", api.Cat021_Get, api.Cat021_Stream)
	go followTracks("Cat062", api.Cat062_Get, api.Cat062_Stream)
	go followTracks("Cat048", api.Cat048_Get, api.Cat048_Stream)
	go publishCat021()
	go deleteOldPathPoints()
}

// followTracks keeps liveTracks current from a stream. While the stream is down, this loop polls REST.
func followTracks(name string, get func() ([]model.Cat021, error), stream func(func(model.Cat021)) error) {
	for {
		if tracks, err := get(); err != nil {
			log.Printf("%s request failed: %v", name, err)
		} else {
			for _, track := range tracks {
				liveTracks.update(track)
			}
		}

		err := stream(liveTracks.update)
		log.Printf("%s stream ended: %v", name, err)

		time.Sleep(10 * time.Second)
	}
}

func publishCat021() {
	stored := make(map[string]flightpath.Point)

	for {
		tracks := liveTracks.snapshot()
		api.Cat021_AddAircraft(tracks)
		storePathPoints(tracks, stored)

		latestCat021.Store(&tracks)

		if message, err := encodeTracks(tracks); err != nil {
			log.Printf("Encoding tracks failed: %v", err)
		} else {
			cat021Hub.Publish(message)
		}

		publishGround(time.Now().Add(publishInterval))
	}
}

// publishGround sends new ground radar positions until the next full batch is due.
func publishGround(end time.Time) {
	sent := time.Now()

	for time.Until(end) > groundInterval {
		time.Sleep(groundInterval)

		now := time.Now()
		tracks := liveTracks.groundSince(sent)
		sent = now

		if len(tracks) == 0 {
			continue
		}

		api.Cat021_AddAircraft(tracks)

		if message, err := encodeTracks(tracks); err != nil {
			log.Printf("Encoding ground tracks failed: %v", err)
		} else {
			cat021Hub.Publish(message)
		}
	}

	time.Sleep(time.Until(end))
}

// storePathPoints saves the positions that matter for a path and marks them for the clients.
// stored holds the last saved point per aircraft.
func storePathPoints(tracks []model.Cat021, stored map[string]flightpath.Point) {
	var points []model.TrackPoint
	var indexes []int
	live := make(map[string]bool, len(tracks))

	for i, track := range tracks {
		live[*track.IcaoAddress] = true

		if track.IsDelete() {
			continue
		}

		point := track.TrackPoint()

		// No flight path for vehicles, and standing still adds nothing to one
		if track.Vehicle || (track.OnGround && point.Speed < 2) {
			continue
		}

		if last, ok := stored[point.IcaoAddress]; !ok || flightpath.NeedsPoint(last, point.PathPoint()) {
			points = append(points, point)
			indexes = append(indexes, i)
		}
	}

	maps.DeleteFunc(stored, func(address string, _ flightpath.Point) bool { return !live[address] })

	if err := models.TrackPoint_Save(points); err != nil {
		log.Printf("Saving track points failed: %v", err)
		return
	}

	for n, point := range points {
		stored[point.IcaoAddress] = point.PathPoint()
		tracks[indexes[n]].PathTimeMs = point.Time.UnixMilli()
	}
}

func deleteOldPathPoints() {
	for {
		if deleted, err := models.TrackPoint_DeleteBefore(time.Now().Add(-pathRetention)); err != nil {
			log.Printf("Deleting old track points failed: %v", err)
		} else if deleted > 0 {
			log.Printf("Deleted %d old track points", deleted)
		}

		time.Sleep(time.Hour)
	}
}

func cat021Handler(ctx *gin.Context) {

	var cat021Ws = WebSocket{
		Name:          "Cat021 Service",
		OnReadMessage: readWsMessage,
	}

	if err := cat021Ws.Connect(ctx.Writer, ctx.Request, nil); err != nil {
		log.Println("WebSocket connect error:", err)
		return
	}

	defer cat021Ws.Disconnect()

	updates := cat021Hub.Subscribe(1)
	senderDone := make(chan struct{})

	go func() {
		defer close(senderDone)
		sendWsMessage(&cat021Ws, updates)
	}()

	cat021Ws.ReadLoop()

	cat021Hub.Unsubscribe(updates)
	<-senderDone
}

func readWsMessage(mt int, msg []byte, err error, ws *WebSocket) {
	if err != nil {
		switch err.(type) {
		case *Cat021Error:
			log.Println(err.Error())
		}
		return
	}

	// log.Printf("Received message (mt=%d): %s\n", mt, msg)

	var bbox BBox
	if err := json.Unmarshal(msg, &bbox); err == nil {
		ws.BBox = &bbox
		return
	}
}

func sendWsMessage(ws *WebSocket, updates <-chan *websocket.PreparedMessage) {
	// Closing the connection also ends ReadLoop, and with it the handler.
	defer ws.Connection.Close()

	if latest := latestCat021.Load(); latest != nil {
		// Encoded again, because the positions have aged since the last publish.
		message, err := encodeTracks(*latest)
		if err == nil {
			err = ws.SendMessage(message)
		}
		if err != nil {
			log.Println(err.Error())
			return
		}
	}

	for message := range updates {
		if err := ws.SendMessage(message); err != nil {
			log.Println(err.Error())
			return
		}
	}
}

// encodeTracks makes one message for all clients, so it is encoded and compressed only once.
func encodeTracks(tracks []model.Cat021) (*websocket.PreparedMessage, error) {
	batch := make([]any, len(tracks))

	for i, data := range tracks {
		if data.IsDelete() {
			batch[i] = gin.H{"icaoAddress": data.IcaoAddress, "delete": true}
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
