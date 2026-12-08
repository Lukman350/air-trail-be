package routers

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var updgrader = websocket.Upgrader{
	EnableCompression: true,
	CheckOrigin: func(r *http.Request) bool {
		origin := r.Header.Get("Origin")
		return strings.Contains(origin, "localhost") || origin == "https://air-trail.lukmann.dev"
	},
}

type IWebsocket interface {
	Connect(gin.ResponseWriter, *http.Request, http.Header) error
	Reconnect(gin.ResponseWriter, *http.Request, http.Header) error
	Disconnect()
	SendMessage(*websocket.PreparedMessage) error
	ReadLoop()
}

type WebSocket struct {
	Name          string
	Connection    *websocket.Conn
	OnReadMessage func(int, []byte, error, *WebSocket)
	BBox          *BBox
}

func (ws *WebSocket) Connect(response gin.ResponseWriter, request *http.Request, responseHeader http.Header) error {
	conn, err := updgrader.Upgrade(response, request, responseHeader)

	if err != nil {
		return err
	}

	conn.SetReadLimit(4096)
	ws.Connection = conn

	return nil
}

func (ws *WebSocket) Reconnect(response gin.ResponseWriter, request *http.Request, responseHeader http.Header) error {
	if ws.Connection != nil {
		_ = ws.Connection.Close()
	}
	return ws.Connect(response, request, responseHeader)
}

func (ws *WebSocket) Disconnect() {
	if ws.Connection != nil {
		_ = ws.Connection.Close()
		ws.Connection = nil
	}
	log.Printf("[WS:%s] disconnected", ws.Name)
}

func (ws *WebSocket) SendMessage(msg *websocket.PreparedMessage) error {
	if ws.Connection == nil {
		return &Cat021Error{Message: fmt.Sprintf("[WS:%s] connection is not open", ws.Name)}
	}
	// A client that stops reading must not block its sender forever.
	_ = ws.Connection.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if err := ws.Connection.WritePreparedMessage(msg); err != nil {
		return &Cat021Error{Message: fmt.Sprintf("[WS:%s] write error: %s", ws.Name, err.Error())}
	}
	return nil
}

func (ws *WebSocket) ReadLoop() {
	if ws.Connection == nil {
		return
	}
	for {
		mt, message, err := ws.Connection.ReadMessage()
		if err != nil {
			ws.OnReadMessage(mt, message, &Cat021Error{Message: fmt.Sprintf("[WS:%s] read error: %s", ws.Name, err.Error())}, ws)
			break
		}
		ws.OnReadMessage(mt, message, nil, ws)
	}
}
