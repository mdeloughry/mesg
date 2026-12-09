package hub

import (
	"context"
	"errors"
	"sync"

	"golang.org/x/crypto/ssh"
)

// ErrNoChannel means the node doesn't host that channel.
var ErrNoChannel = errors.New("no such channel")

// Hubs starts a hub for each hosted channel the first time it's used.
type Hubs struct {
	base     Config
	channels map[string]bool

	mu     sync.Mutex
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
	hubs   map[string]*Hub
	err    error
}

// NewHubs returns hubs for the given channels, sharing base's node key,
// guard and store. If err isn't nil (say the node key couldn't be read),
// every Get returns it, so the app still starts and the failure shows up
// where it matters.
func NewHubs(base Config, channels []string, err error) *Hubs {
	ctx, cancel := context.WithCancel(context.Background())
	h := &Hubs{base: base, channels: map[string]bool{}, ctx: ctx, cancel: cancel, hubs: map[string]*Hub{}, err: err}
	for _, c := range channels {
		h.channels[c] = true
	}

	return h
}

// Get returns the hub for channel, starting it if needed.
func (h *Hubs) Get(channel string) (*Hub, error) {
	h.mu.Lock()
	defer h.mu.Unlock()

	switch {
	case h.err != nil:
		return nil, h.err
	case h.ctx.Err() != nil:
		return nil, ErrClosed
	case !h.channels[channel]:
		return nil, ErrNoChannel
	}
	if hub, ok := h.hubs[channel]; ok {
		return hub, nil
	}

	cfg := h.base
	cfg.Channel = channel
	hub := New(cfg)
	h.hubs[channel] = hub
	h.wg.Go(func() { hub.Run(h.ctx) })

	return hub, nil
}

// NodeKey returns the home node's public key.
func (h *Hubs) NodeKey() (ssh.PublicKey, error) {
	if h.err != nil {
		return nil, h.err
	}

	return h.base.Node.PublicKey(), nil
}

// Store returns the store every hub saves to.
func (h *Hubs) Store() (Store, error) {
	if h.err != nil {
		return nil, h.err
	}

	return h.base.Store, nil
}

// Close stops every hub, which removes every member, and waits.
func (h *Hubs) Close() {
	h.cancel()
	h.wg.Wait()
}
