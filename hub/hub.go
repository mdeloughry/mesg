// Package hub runs mesg's channels. One goroutine owns each channel: it
// orders messages (seq and time), signs them as the home node, saves them,
// then fans them out to everyone connected. It has no framework imports;
// the app gives it a Store and the transport (WebSockets) lives elsewhere.
package hub

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"sort"
	"time"

	"golang.org/x/crypto/ssh"

	"app/protocol"
)

const (
	// Scrollback is how many recent messages a new member is sent.
	Scrollback = 100
	// queue is how many events a member may fall behind before it's
	// dropped. A slow socket must never hold up the channel.
	queue = 256
)

var (
	// ErrClosed means the hub has shut down.
	ErrClosed = errors.New("channel closed")
	// ErrNotYou means the message names a uid other than the poster's.
	ErrNotYou = errors.New("message is signed as someone else")
	// ErrWrongChannel means the message names another channel.
	ErrWrongChannel = errors.New("message is for another channel")
)

// Author is who is posting or present: the numeric GitHub id and the login
// the node knows them by.
type Author struct {
	UID     int64  `json:"uid"`
	Account string `json:"account"`
}

// Store keeps a channel's messages. Append must fail if the seq is taken,
// so two nodes (or a bug) can never write the same position.
type Store interface {
	// Head returns the channel's last seq and time, or zeros if it's empty.
	Head(ctx context.Context, channel string) (seq, time int64, err error)
	Append(ctx context.Context, m protocol.Message) error
	// After returns up to limit messages after seq, oldest first.
	After(ctx context.Context, channel string, seq int64, limit int) ([]protocol.Message, error)
	// Latest returns the last limit messages, oldest first.
	Latest(ctx context.Context, channel string, limit int) ([]protocol.Message, error)
}

// Event is something a member is told. Exactly one of the fields after
// Type is set.
type Event struct {
	Type    string            `json:"t"` // "msg" or "here"
	Message *protocol.Message `json:"m,omitempty"`
	Here    []Author          `json:"here,omitempty"`
}

// Member is one connection to a channel. The hub sends it events on
// Events, and closes Events when the member is removed: because it left,
// fell too far behind, or the hub shut down.
type Member struct {
	Author
	Events chan Event
}

// NewMember returns a member ready to join.
func NewMember(a Author) *Member {
	return &Member{Author: a, Events: make(chan Event, queue)}
}

// Welcome is what a member gets on joining: the messages it missed and
// who's here. Live events follow on Member.Events with nothing skipped.
type Welcome struct {
	Channel string             `json:"channel"`
	Head    int64              `json:"head"`
	History []protocol.Message `json:"history"`
	Here    []Author           `json:"here"`
}

// Config is what a hub needs.
type Config struct {
	Channel string
	Node    ssh.Signer
	Guard   *protocol.Guard
	Store   Store
	Now     func() time.Time // nil means time.Now
}

// Hub is one channel. Start it with Run.
type Hub struct {
	Config
	ops  chan func()
	done chan struct{}

	// Owned by the Run goroutine.
	loaded  bool
	seq     int64
	time    int64
	members map[*Member]bool
}

// New returns a hub for one channel. Call Run before using it.
func New(cfg Config) *Hub {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	return &Hub{
		Config:  cfg,
		ops:     make(chan func()),
		done:    make(chan struct{}),
		members: map[*Member]bool{},
	}
}

// Run owns the channel until ctx ends, then removes every member.
func (h *Hub) Run(ctx context.Context) {
	defer func() {
		close(h.done)
		for m := range h.members {
			h.remove(m)
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return
		case op := <-h.ops:
			op()
		}
	}
}

// do runs op on the hub's goroutine and waits for it.
func (h *Hub) do(ctx context.Context, op func()) error {
	finished := make(chan struct{})
	select {
	case h.ops <- func() { op(); close(finished) }:
	case <-h.done:
		return ErrClosed
	case <-ctx.Done():
		return ctx.Err()
	}
	<-finished

	return nil
}

// Join adds m to the channel and returns its welcome. With after > 0 the
// history is every message after that seq (up to Scrollback), so a
// reconnecting client resumes where it stopped; otherwise it's the latest
// Scrollback messages.
func (h *Hub) Join(ctx context.Context, m *Member, after int64) (Welcome, error) {
	var welcome Welcome
	var err error
	opErr := h.do(ctx, func() {
		if err = h.load(ctx); err != nil {
			return
		}
		if after > 0 {
			welcome.History, err = h.Store.After(ctx, h.Channel, after, Scrollback)
		} else {
			welcome.History, err = h.Store.Latest(ctx, h.Channel, Scrollback)
		}
		if err != nil {
			return
		}

		before := h.here()
		h.members[m] = true
		welcome.Channel, welcome.Head, welcome.Here = h.Channel, h.seq, h.here()
		if len(welcome.Here) != len(before) {
			h.broadcast(Event{Type: "here", Here: welcome.Here}, m)
		}
	})
	if opErr != nil {
		return Welcome{}, opErr
	}
	if welcome.History == nil {
		welcome.History = []protocol.Message{}
	}

	return welcome, err
}

// Leave removes m. It's safe to call more than once.
func (h *Hub) Leave(m *Member) {
	_ = h.do(context.Background(), func() {
		if !h.members[m] {
			return
		}
		before := len(h.here())
		h.remove(m)
		if here := h.here(); len(here) != before {
			h.broadcast(Event{Type: "here", Here: here}, nil)
		}
	})
}

// Post checks a message from author, then orders, signs, saves and fans
// it out, and returns it as stored. The guard's checks (signature, key,
// clock, nonce) run on the caller's goroutine, so slow crypto never holds
// up the channel; only ordering and saving are serialised.
func (h *Hub) Post(ctx context.Context, author Author, s protocol.Signed, sig string) (protocol.Message, error) {
	if s.UID != author.UID {
		return protocol.Message{}, ErrNotYou
	}
	if s.Channel != h.Channel {
		return protocol.Message{}, ErrWrongChannel
	}
	if _, err := h.Guard.Accept(ctx, s, sig); err != nil {
		return protocol.Message{}, err
	}

	var m protocol.Message
	var err error
	opErr := h.do(ctx, func() { m, err = h.append(ctx, author, s, sig) })
	if opErr != nil {
		return protocol.Message{}, opErr
	}

	return m, err
}

func (h *Hub) append(ctx context.Context, author Author, s protocol.Signed, sig string) (protocol.Message, error) {
	// The message has passed the guard and spent its nonce, so finish
	// saving it even if the poster disconnects now.
	ctx = context.WithoutCancel(ctx)
	if err := h.load(ctx); err != nil {
		return protocol.Message{}, err
	}

	// time is strictly increasing within a channel: on a tie, or if the
	// clock steps back, it's 1 ms after the previous message.
	now := max(h.Now().UnixMilli(), h.time+1)
	m := protocol.Message{
		V: s.V, MsgID: rand.Text(), Channel: s.Channel, Account: author.Account,
		UID: s.UID, Time: now, ClientTime: s.ClientTime, Nonce: s.Nonce,
		Reply: s.Reply, Kind: s.Kind, Body: s.Body, Sig: sig, Seq: h.seq + 1,
	}
	nsig, err := protocol.NodeSign(m, h.Node)
	if err != nil {
		return protocol.Message{}, err
	}
	m.NSig = nsig

	if err := h.Store.Append(ctx, m); err != nil {
		// What's stored is now unknown, so read the head again next time.
		h.loaded = false
		return protocol.Message{}, fmt.Errorf("saving message: %w", err)
	}
	h.seq, h.time = m.Seq, m.Time
	h.broadcast(Event{Type: "msg", Message: &m}, nil)

	return m, nil
}

func (h *Hub) load(ctx context.Context) error {
	if h.loaded {
		return nil
	}
	seq, t, err := h.Store.Head(ctx, h.Channel)
	if err != nil {
		return fmt.Errorf("reading channel head: %w", err)
	}
	h.seq, h.time, h.loaded = seq, t, true

	return nil
}

// broadcast sends e to every member except skip. A member whose queue is
// full is dropped rather than waited for.
func (h *Hub) broadcast(e Event, skip *Member) {
	var dropped bool
	for m := range h.members {
		if m == skip {
			continue
		}
		select {
		case m.Events <- e:
		default:
			h.remove(m)
			dropped = true
		}
	}
	if dropped && e.Type != "here" {
		h.broadcast(Event{Type: "here", Here: h.here()}, nil)
	}
}

func (h *Hub) remove(m *Member) {
	delete(h.members, m)
	close(m.Events)
}

// here lists who's connected, once per uid, sorted by login.
func (h *Hub) here() []Author {
	seen := map[int64]bool{}
	var out []Author
	for m := range h.members {
		if !seen[m.UID] {
			seen[m.UID] = true
			out = append(out, m.Author)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Account < out[j].Account })
	if out == nil {
		out = []Author{}
	}

	return out
}
