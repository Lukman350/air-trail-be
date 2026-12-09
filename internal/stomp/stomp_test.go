package stomp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

func TestSubscribe(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer conn.Close()

		conn.ReadMessage()
		conn.WriteMessage(websocket.TextMessage, []byte("CONNECTED\nversion:1.2\n\n\x00"))

		if _, frame, _ := conn.ReadMessage(); !strings.Contains(string(frame), "destination:/topic/a\n") {
			t.Errorf("unexpected subscribe frame %q", frame)
		}

		conn.WriteMessage(websocket.TextMessage, []byte("\n"))
		conn.WriteMessage(websocket.TextMessage, []byte("MESSAGE\nsubscription:0\n\n{\"a\":1}\x00"))
		conn.WriteMessage(websocket.TextMessage, []byte("ERROR\nmessage:bye\n\n\x00"))
	}))
	defer server.Close()

	var got []string
	err := Subscribe("ws"+strings.TrimPrefix(server.URL, "http"), "/topic/a", func(body []byte) {
		got = append(got, string(body))
	})

	if len(got) != 1 || got[0] != `{"a":1}` {
		t.Errorf("got messages %q", got)
	}
	if err == nil || !strings.Contains(err.Error(), "bye") {
		t.Errorf("want the ERROR frame as error, got %v", err)
	}
}
