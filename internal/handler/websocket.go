package handler

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	EnableCompression: true,
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		return strings.Contains(origin, "localhost") || origin == "https://air-trail.lukmann.dev"
	},
}

type wsError struct {
	Message string
}

func (err *wsError) Error() string {
	return err.Message
}

// socket is one client connection.
type socket struct {
	name       string
	connection *websocket.Conn
	bbox       *BBox
}

func (ws *socket) connect(response gin.ResponseWriter, request *http.Request) error {
	conn, err := upgrader.Upgrade(response, request, nil)

	if err != nil {
		return err
	}

	conn.SetReadLimit(4096)
	ws.connection = conn

	return nil
}

func (ws *socket) disconnect() {
	if ws.connection != nil {
		_ = ws.connection.Close()
		ws.connection = nil
	}
	log.Printf("[WS:%s] disconnected", ws.name)
}

func (ws *socket) send(msg *websocket.PreparedMessage) error {
	if ws.connection == nil {
		return &wsError{Message: fmt.Sprintf("[WS:%s] connection is not open", ws.name)}
	}
	// A client that stops reading must not block its sender forever.
	_ = ws.connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := ws.connection.WritePreparedMessage(msg); err != nil {
		return &wsError{Message: fmt.Sprintf("[WS:%s] write error: %s", ws.name, err.Error())}
	}
	return nil
}

// readLoop stores the client's bounding box until the connection ends.
func (ws *socket) readLoop() {
	for {
		_, msg, err := ws.connection.ReadMessage()
		if err != nil {
			log.Println((&wsError{Message: fmt.Sprintf("[WS:%s] read error: %s", ws.name, err.Error())}).Error())
			return
		}

		var bbox BBox
		if err := json.Unmarshal(msg, &bbox); err == nil {
			ws.bbox = &bbox
		}
	}
}

// tracksSocket sends every client all live tracks: the latest batch at once, then each new one.
func (h handlers) tracksSocket(ctx *gin.Context) {
	ws := socket{name: "Cat021 Service"}

	if err := ws.connect(ctx.Writer, ctx.Request); err != nil {
		log.Println("WebSocket connect error:", err)
		return
	}

	defer ws.disconnect()

	updates := h.Tracking.Subscribe()
	senderDone := make(chan struct{})

	go func() {
		defer close(senderDone)
		h.sendTracks(&ws, updates)
	}()

	ws.readLoop()

	h.Tracking.Unsubscribe(updates)
	<-senderDone
}

func (h handlers) sendTracks(ws *socket, updates chan *websocket.PreparedMessage) {
	// Closing the connection also ends readLoop, and with it the handler.
	defer ws.connection.Close()

	if latest, ok, err := h.Tracking.Latest(); ok {
		if err == nil {
			err = ws.send(latest)
		}
		if err != nil {
			log.Println(err.Error())
			return
		}
	}

	for message := range updates {
		if err := ws.send(message); err != nil {
			log.Println(err.Error())
			return
		}
	}
}
