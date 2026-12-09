// Package socket serves mesg's WebSockets. For now it is the spike for #1:
// it upgrades a signed-in visitor's request and echoes each message back.
package socket

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/coder/websocket"

	"app/models"
)

// pingEvery keeps idle sockets alive through proxies that drop quiet
// connections (Cloudflare closes them after 100 seconds).
const pingEvery = 30 * time.Second

type echo struct {
	From string `json:"from"`
	Body string `json:"body"`
}

// Serve is a standard handler, so mount it with route.Handle and give the
// route Timeout(0): the default 30-second route timeout cancels the
// request's context, which would close the socket.
func Serve(w http.ResponseWriter, r *http.Request) {
	user := models.CurrentUser(r.Context())
	if user == nil {
		http.Error(w, "Unauthenticated.", http.StatusUnauthorized)
		return
	}

	// Accept refuses an Origin that doesn't match the Host, which stops
	// other sites opening a socket with the visitor's cookies.
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	go keepAlive(ctx, conn)

	for {
		kind, body, err := conn.Read(ctx)
		if err != nil {
			return
		}
		if kind != websocket.MessageText {
			conn.Close(websocket.StatusUnsupportedData, "text only")
			return
		}

		out, _ := json.Marshal(echo{From: user.Name, Body: string(body)})
		if err := conn.Write(ctx, websocket.MessageText, out); err != nil {
			return
		}
	}
}

func keepAlive(ctx context.Context, conn *websocket.Conn) {
	ticker := time.NewTicker(pingEvery)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ping, cancel := context.WithTimeout(ctx, 10*time.Second)
			err := conn.Ping(ping)
			cancel()
			if err != nil {
				conn.CloseNow()
				return
			}
		}
	}
}
