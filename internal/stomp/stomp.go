package stomp

import (
	"bytes"
	"fmt"
	"time"

	"github.com/gorilla/websocket"
)

// The server sends no heartbeats, so silence is the only sign of a dead connection.
const idleTimeout = 60 * time.Second

// Subscribe passes each message body of a STOMP topic to onMessage. It returns when the connection ends.
func Subscribe(url, topic string, onMessage func([]byte)) error {
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)

	if err != nil {
		return err
	}

	defer conn.Close()

	send := func(frame string) error {
		_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return conn.WriteMessage(websocket.TextMessage, []byte(frame+"\n\n\x00"))
	}

	if err := send("CONNECT\naccept-version:1.2\nheart-beat:0,0"); err != nil {
		return err
	}

	for {
		_ = conn.SetReadDeadline(time.Now().Add(idleTimeout))
		_, frame, err := conn.ReadMessage()

		if err != nil {
			return err
		}

		head, body, _ := bytes.Cut(frame, []byte("\n\n"))
		command, _, _ := bytes.Cut(head, []byte("\n"))

		switch string(command) {
		case "CONNECTED":
			if err := send("SUBSCRIBE\nid:0\ndestination:" + topic); err != nil {
				return err
			}
		case "MESSAGE":
			onMessage(bytes.TrimRight(body, "\x00\n"))
		case "ERROR":
			return fmt.Errorf("stomp error: %s", head)
		}
	}
}
