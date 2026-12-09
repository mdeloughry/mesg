package protocol

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

// Skew is how far a message's client_time may be from the node's clock.
const Skew = 300 * time.Second

// nonceTTL keeps a spent nonce for longer than any message carrying it
// could still pass the clock check.
const nonceTTL = 2*Skew + time.Minute

var (
	// ErrClock means client_time is more than Skew from the node's clock.
	ErrClock = errors.New("client_time out of range")
	// ErrReplay means the nonce has been used before.
	ErrReplay = errors.New("nonce already used")
	// ErrKeyNotApproved means the key isn't an approved key of the author.
	ErrKeyNotApproved = errors.New("key not approved for this account")
)

// Keys answers whether a key is an approved, unrevoked key of an account.
type Keys interface {
	Approved(ctx context.Context, uid int64, key ssh.PublicKey) (bool, error)
}

// Nonces records spent nonces. Spend reports whether key was unused, and
// marks it used for ttl. It must be atomic, like a cache's add.
type Nonces interface {
	Spend(ctx context.Context, key string, ttl time.Duration) (bool, error)
}

// Guard runs every check a message needs before a node accepts it. Web,
// terminal, CI and the IRC gateway all go through it.
type Guard struct {
	Keys   Keys
	Nonces Nonces
	Now    func() time.Time // nil means time.Now
}

// Accept checks m and its signature, then spends its nonce, and returns
// the key that signed it. The checks run in order: well formed, clock,
// signature, approved key, nonce. The nonce is spent last, so a message
// that fails any other check can't use up a real one.
func (g *Guard) Accept(ctx context.Context, m Signed, sig string) (ssh.PublicKey, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}

	now := time.Now
	if g.Now != nil {
		now = g.Now
	}
	drift := now().Sub(time.UnixMilli(m.ClientTime))
	if drift > Skew || drift < -Skew {
		return nil, fmt.Errorf("%w: off by %s", ErrClock, drift.Round(time.Second))
	}

	key, err := verify(m, sig)
	if err != nil {
		return nil, err
	}

	approved, err := g.Keys.Approved(ctx, m.UID, key)
	if err != nil {
		return nil, err
	}
	if !approved {
		return nil, fmt.Errorf("%w: %s", ErrKeyNotApproved, ssh.FingerprintSHA256(key))
	}

	nonce := strconv.FormatInt(m.UID, 10) + ":" + base64.RawURLEncoding.EncodeToString(m.Nonce)
	fresh, err := g.Nonces.Spend(ctx, nonce, nonceTTL)
	if err != nil {
		return nil, err
	}
	if !fresh {
		return nil, ErrReplay
	}

	return key, nil
}

// MemoryNonces is an in-process Nonces for a single node and for tests.
type MemoryNonces struct {
	mu    sync.Mutex
	spent map[string]time.Time
	swept time.Time
	Now   func() time.Time // nil means time.Now
}

func (n *MemoryNonces) Spend(_ context.Context, key string, ttl time.Duration) (bool, error) {
	now := time.Now()
	if n.Now != nil {
		now = n.Now()
	}

	n.mu.Lock()
	defer n.mu.Unlock()

	if n.spent == nil {
		n.spent = map[string]time.Time{}
	}
	if now.Sub(n.swept) > time.Minute {
		for k, expires := range n.spent {
			if !now.Before(expires) {
				delete(n.spent, k)
			}
		}
		n.swept = now
	}
	if expires, used := n.spent[key]; used && now.Before(expires) {
		return false, nil
	}
	n.spent[key] = now.Add(ttl)

	return true, nil
}
