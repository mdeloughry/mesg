// Package socket connects browsers to channel hubs over WebSockets. It
// speaks JSON frames (see docs/protocol.md, "Live connection"); ordering,
// signing and saving happen in the hub.
package socket

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"golang.org/x/crypto/ssh"

	"app/hub"
	"app/models"
	"app/protocol"
	"app/services"
)

const (
	// pingEvery keeps idle sockets alive through proxies that drop quiet
	// connections (Cloudflare closes them after 100 seconds).
	pingEvery = 30 * time.Second
	// readLimit is the largest frame a client may send: a full body
	// escaped as JSON plus its signature fits with room to spare.
	readLimit = 32 << 10
)

// welcome is the first frame a client gets.
type welcome struct {
	Type string `json:"t"`
	hub.Welcome
	You     hub.Author `json:"you"`
	NodeKey string     `json:"node_key"`
}

// post is the only frame a client sends: a signed message, in the same
// JSON shape as a stored one, with the node's fields left empty.
type post struct {
	Type    string           `json:"t"`
	Message protocol.Message `json:"m"`
}

// rejected tells the poster why their message wasn't accepted. The nonce
// says which one.
type rejected struct {
	Type  string         `json:"t"`
	Nonce protocol.Nonce `json:"nonce"`
	Error string         `json:"error"`
}

// Serve is a standard handler, so mount it with route.Handle and give the
// route Timeout(0): the default 30-second route timeout cancels the
// request's context, which would close the socket.
//
//	GET /ws?channel=%23test&after=SEQ
func Serve(w http.ResponseWriter, r *http.Request) {
	user := models.CurrentUser(r.Context())
	if user == nil {
		http.Error(w, "Unauthenticated.", http.StatusUnauthorized)
		return
	}
	if user.GitHubID == nil || user.Login == nil {
		http.Error(w, "Sign in with GitHub to chat.", http.StatusForbidden)
		return
	}
	me := hub.Author{UID: *user.GitHubID, Account: *user.Login}

	channel, err := services.From(r.Context()).Hubs.Get(r.URL.Query().Get("channel"))
	if errors.Is(err, hub.ErrNoChannel) {
		http.Error(w, "No such channel.", http.StatusNotFound)
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "opening channel", "error", err)
		http.Error(w, "Channel unavailable.", http.StatusServiceUnavailable)
		return
	}
	nodeKey, _ := services.From(r.Context()).Hubs.NodeKey()
	after, _ := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)

	// Accept refuses an Origin that doesn't match the Host, which stops
	// other sites opening a socket with the visitor's cookies.
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(readLimit)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	member := hub.NewMember(me)
	joined, err := channel.Join(ctx, member, after)
	if err != nil {
		slog.ErrorContext(ctx, "joining channel", "error", err)
		conn.Close(websocket.StatusInternalError, "couldn't join")
		return
	}
	defer channel.Leave(member)

	if err := send(ctx, conn, welcome{
		Type: "welcome", Welcome: joined, You: me,
		NodeKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(nodeKey))),
	}); err != nil {
		return
	}

	go keepAlive(ctx, conn)
	go forward(ctx, cancel, conn, member)

	for {
		kind, frame, err := conn.Read(ctx)
		if err != nil {
			return
		}
		var p post
		if kind != websocket.MessageText || json.Unmarshal(frame, &p) != nil || p.Type != "post" {
			conn.Close(websocket.StatusUnsupportedData, "expected a post frame")
			return
		}

		if _, err := channel.Post(ctx, me, p.Message.Signed(), p.Message.Sig); err != nil {
			if err := send(ctx, conn, rejected{Type: "error", Nonce: p.Message.Nonce, Error: reason(ctx, err)}); err != nil {
				return
			}
		}
	}
}

// forward sends the hub's events to the client. When the hub removes the
// member (it fell behind, or the node is shutting down) the socket closes
// with "going away" and the client reconnects from its last seq.
func forward(ctx context.Context, cancel context.CancelFunc, conn *websocket.Conn, member *hub.Member) {
	defer cancel()

	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-member.Events:
			if !ok {
				conn.Close(websocket.StatusGoingAway, "reconnect")
				return
			}
			if err := send(ctx, conn, e); err != nil {
				return
			}
		}
	}
}

func send(ctx context.Context, conn *websocket.Conn, v any) error {
	frame, err := json.Marshal(v)
	if err != nil {
		return err
	}
	write, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	return conn.Write(write, websocket.MessageText, frame)
}

// reason is what the poster is told. Protocol errors are safe to show;
// anything else is logged and hidden.
func reason(ctx context.Context, err error) string {
	for _, known := range []error{
		protocol.ErrInvalid, protocol.ErrSignature, protocol.ErrKeyType, protocol.ErrClock,
		protocol.ErrReplay, protocol.ErrKeyNotApproved, hub.ErrNotYou, hub.ErrWrongChannel,
	} {
		if errors.Is(err, known) {
			return err.Error()
		}
	}
	slog.ErrorContext(ctx, "posting message", "error", err)

	return "couldn't save that message, try again"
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
