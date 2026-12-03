package transport

import (
	"context"
	"net/http"

	"github.com/coder/websocket"
)

// wsConn is the minimal surface Client needs from a WebSocket connection.
// *websocket.Conn satisfies this structurally, letting tests inject a fake.
type wsConn interface {
	Read(ctx context.Context) (websocket.MessageType, []byte, error)
	Write(ctx context.Context, typ websocket.MessageType, data []byte) error
	Close(code websocket.StatusCode, reason string) error
}

// dialFunc opens one WebSocket connection with the given Authorization header.
type dialFunc func(ctx context.Context, url string, header http.Header) (wsConn, error)

func defaultDial(ctx context.Context, url string, header http.Header) (wsConn, error) {
	conn, _, err := websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: header})
	if err != nil {
		return nil, err
	}
	return conn, nil
}
