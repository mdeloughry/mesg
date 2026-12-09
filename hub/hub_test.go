package hub_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"app/hub"
	"app/protocol"
)

var (
	now   = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	alice = hub.Author{UID: 583231, Account: "alice"}
	bob   = hub.Author{UID: 9919, Account: "bob"}
)

func signer(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// keys approves one key per uid.
type keys map[int64]ssh.PublicKey

func (k keys) Approved(_ context.Context, uid int64, key ssh.PublicKey) (bool, error) {
	return k[uid] != nil && bytes.Equal(k[uid].Marshal(), key.Marshal()), nil
}

type fixture struct {
	hub   *hub.Hub
	store hub.Store
	node  ssh.Signer
	keys  map[int64]ssh.Signer
}

func start(t *testing.T, store hub.Store) *fixture {
	t.Helper()
	if store == nil {
		store = &hub.MemoryStore{}
	}
	f := &fixture{store: store, node: signer(t), keys: map[int64]ssh.Signer{alice.UID: signer(t), bob.UID: signer(t)}}
	approved := keys{}
	for uid, s := range f.keys {
		approved[uid] = s.PublicKey()
	}
	clock := func() time.Time { return now }
	f.hub = hub.New(hub.Config{
		Channel: "#test",
		Node:    f.node,
		Guard:   &protocol.Guard{Keys: approved, Nonces: &protocol.MemoryNonces{Now: clock}, Now: clock},
		Store:   store,
		Now:     clock,
	})
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { f.hub.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	return f
}

func (f *fixture) post(t *testing.T, a hub.Author, body string) (protocol.Message, error) {
	t.Helper()
	nonce := make([]byte, protocol.NonceSize)
	rand.Read(nonce)
	s := protocol.Signed{V: 1, Channel: "#test", UID: a.UID, ClientTime: now.UnixMilli(), Nonce: nonce, Kind: protocol.KindMsg, Body: body}
	sig, err := protocol.Sign(s, f.keys[a.UID])
	if err != nil {
		t.Fatal(err)
	}
	return f.hub.Post(t.Context(), a, s, sig)
}

func (f *fixture) join(t *testing.T, a hub.Author, after int64) (*hub.Member, hub.Welcome) {
	t.Helper()
	m := hub.NewMember(a)
	w, err := f.hub.Join(t.Context(), m, after)
	if err != nil {
		t.Fatal(err)
	}
	return m, w
}

func next(t *testing.T, m *hub.Member) hub.Event {
	t.Helper()
	select {
	case e, ok := <-m.Events:
		if !ok {
			t.Fatal("member was removed")
		}
		return e
	case <-time.After(2 * time.Second):
		t.Fatal("no event")
	}
	return hub.Event{}
}

func verify(t *testing.T, f *fixture) protocol.Report {
	t.Helper()
	ms, err := f.store.After(t.Context(), "#test", 0, 10000)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	for _, m := range ms {
		line, _ := json.Marshal(m)
		b.Write(append(line, '\n'))
	}
	report := protocol.VerifyHistory(&b, f.node.PublicKey())
	if !report.OK() {
		t.Fatalf("history doesn't verify: %v", report.Problems)
	}
	return report
}

func TestMessagesReachEveryoneInOrder(t *testing.T) {
	f := start(t, nil)
	a, _ := f.join(t, alice, 0)
	b, _ := f.join(t, bob, 0)
	if e := next(t, a); e.Type != "here" || len(e.Here) != 2 {
		t.Fatalf("alice wasn't told bob arrived: %+v", e)
	}

	for i, body := range []string{"one", "two", "three"} {
		m, err := f.post(t, []hub.Author{alice, bob}[i%2], body)
		if err != nil {
			t.Fatal(err)
		}
		if m.Seq != int64(i+1) {
			t.Errorf("seq = %d, want %d", m.Seq, i+1)
		}
		for _, member := range []*hub.Member{a, b} {
			if e := next(t, member); e.Type != "msg" || e.Message.Body != body {
				t.Fatalf("event = %+v, want %q", e, body)
			}
		}
	}

	report := verify(t, f)
	if report.Messages != 3 {
		t.Errorf("stored %d messages, want 3", report.Messages)
	}
}

func TestTimeIsStrictlyIncreasing(t *testing.T) {
	// The clock never moves, so every message ties with the last.
	f := start(t, nil)
	var last int64
	for range 5 {
		m, err := f.post(t, alice, "tick")
		if err != nil {
			t.Fatal(err)
		}
		if m.Time <= last {
			t.Fatalf("time %d isn't after %d", m.Time, last)
		}
		last = m.Time
	}
	if last != now.UnixMilli()+4 {
		t.Errorf("last time = %d, want now + 4 ms", last)
	}
}

func TestRejectedMessagesAreNotStored(t *testing.T) {
	f := start(t, nil)

	nonce := make([]byte, protocol.NonceSize)
	signed := func(uid int64, channel string, key ssh.Signer) (protocol.Signed, string) {
		rand.Read(nonce)
		s := protocol.Signed{V: 1, Channel: channel, UID: uid, ClientTime: now.UnixMilli(), Nonce: append([]byte(nil), nonce...), Kind: protocol.KindMsg, Body: "hi"}
		sig, err := protocol.Sign(s, key)
		if err != nil {
			t.Fatal(err)
		}
		return s, sig
	}

	s, sig := signed(bob.UID, "#test", f.keys[bob.UID])
	if _, err := f.hub.Post(t.Context(), alice, s, sig); !errors.Is(err, hub.ErrNotYou) {
		t.Errorf("posting bob's message as alice: %v", err)
	}
	s, sig = signed(alice.UID, "#other", f.keys[alice.UID])
	if _, err := f.hub.Post(t.Context(), alice, s, sig); !errors.Is(err, hub.ErrWrongChannel) {
		t.Errorf("wrong channel: %v", err)
	}
	s, sig = signed(alice.UID, "#test", signer(t))
	if _, err := f.hub.Post(t.Context(), alice, s, sig); !errors.Is(err, protocol.ErrKeyNotApproved) {
		t.Errorf("unapproved key: %v", err)
	}
	s, sig = signed(alice.UID, "#test", f.keys[alice.UID])
	if _, err := f.hub.Post(t.Context(), alice, s, sig); err != nil {
		t.Fatal(err)
	}
	if _, err := f.hub.Post(t.Context(), alice, s, sig); !errors.Is(err, protocol.ErrReplay) {
		t.Errorf("replay: %v", err)
	}

	if seq, _, _ := f.store.Head(t.Context(), "#test"); seq != 1 {
		t.Errorf("stored %d messages, want 1", seq)
	}
}

func TestJoinSendsScrollbackAndResumes(t *testing.T) {
	f := start(t, nil)
	for range hub.Scrollback + 5 {
		if _, err := f.post(t, alice, "backlog"); err != nil {
			t.Fatal(err)
		}
	}

	_, w := f.join(t, bob, 0)
	if len(w.History) != hub.Scrollback || w.History[0].Seq != 6 || w.Head != hub.Scrollback+5 {
		t.Errorf("fresh join: %d messages from seq %d, head %d", len(w.History), w.History[0].Seq, w.Head)
	}

	_, w = f.join(t, bob, 100)
	if len(w.History) != 5 || w.History[0].Seq != 101 {
		t.Errorf("resume after 100: %d messages from seq %d", len(w.History), w.History[0].Seq)
	}
	if len(w.Here) != 1 {
		t.Errorf("bob twice should be here once: %+v", w.Here)
	}
}

func TestLeavingUpdatesWhosHere(t *testing.T) {
	f := start(t, nil)
	a, _ := f.join(t, alice, 0)
	b, _ := f.join(t, bob, 0)
	next(t, a) // bob arrived

	f.hub.Leave(b)
	f.hub.Leave(b)
	if e := next(t, a); e.Type != "here" || len(e.Here) != 1 || e.Here[0] != alice {
		t.Fatalf("event = %+v, want only alice here", e)
	}
	if _, ok := <-b.Events; ok {
		t.Error("bob's events weren't closed")
	}
}

func TestSlowMembersAreDropped(t *testing.T) {
	f := start(t, nil)
	slow, _ := f.join(t, bob, 0)
	fast, _ := f.join(t, alice, 0)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for range fast.Events {
		}
	}()
	for range 300 {
		if _, err := f.post(t, alice, "flood"); err != nil {
			t.Fatal(err)
		}
	}

	n := 0
	for range slow.Events {
		n++
	}
	if n == 0 || n > 300 {
		t.Errorf("slow member got %d events before being dropped", n)
	}
	f.hub.Leave(fast)
	<-done
}

type failingStore struct {
	hub.MemoryStore
	fail bool
}

func (s *failingStore) Append(ctx context.Context, m protocol.Message) error {
	if s.fail {
		return errors.New("database down")
	}
	return s.MemoryStore.Append(ctx, m)
}

func TestFailedSaveDoesNotSkipSeq(t *testing.T) {
	store := &failingStore{fail: true}
	f := start(t, store)
	a, _ := f.join(t, alice, 0)

	if _, err := f.post(t, alice, "lost"); err == nil {
		t.Fatal("post succeeded with the database down")
	}
	store.fail = false
	m, err := f.post(t, alice, "kept")
	if err != nil {
		t.Fatal(err)
	}
	if m.Seq != 1 {
		t.Errorf("seq = %d after a failed save, want 1", m.Seq)
	}
	if e := next(t, a); e.Message.Body != "kept" {
		t.Errorf("first event = %+v, want only the saved message", e)
	}
}

func TestConcurrentPostsGetContiguousSeqs(t *testing.T) {
	f := start(t, nil)
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if _, err := f.post(t, bob, "race"); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	if report := verify(t, f); report.Messages != 50 || report.LastSeq != 50 {
		t.Errorf("%d messages, last seq %d", report.Messages, report.LastSeq)
	}
}

func TestHubsHostOnlyTheirChannels(t *testing.T) {
	hubs := hub.NewHubs(hub.Config{Node: signer(t), Store: &hub.MemoryStore{}}, []string{"#test"}, nil)
	h, err := hubs.Get("#test")
	if err != nil {
		t.Fatal(err)
	}
	if again, _ := hubs.Get("#test"); again != h {
		t.Error("second Get started another hub")
	}
	if _, err := hubs.Get("#nope"); !errors.Is(err, hub.ErrNoChannel) {
		t.Errorf("unknown channel: %v", err)
	}

	m := hub.NewMember(alice)
	if _, err := h.Join(t.Context(), m, 0); err != nil {
		t.Fatal(err)
	}
	hubs.Close()
	if _, ok := <-m.Events; ok {
		t.Error("closing the hubs didn't remove members")
	}
	if _, err := hubs.Get("#test"); !errors.Is(err, hub.ErrClosed) {
		t.Errorf("after Close: %v", err)
	}
}

func TestNodeKeyIsCreatedOnceAndKept(t *testing.T) {
	path := t.TempDir() + "/keys/node_ed25519"
	first, err := hub.NodeKey(path)
	if err != nil {
		t.Fatal(err)
	}
	again, err := hub.NodeKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first.PublicKey().Marshal(), again.PublicKey().Marshal()) {
		t.Error("node key changed between loads")
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("key file mode %v, want 0600", info.Mode().Perm())
	}
	if out, err := exec.Command("ssh-keygen", "-y", "-f", path).Output(); err == nil {
		if !bytes.HasPrefix(out, bytes.TrimSpace(ssh.MarshalAuthorizedKey(first.PublicKey()))) {
			t.Errorf("ssh-keygen reads a different key: %s", out)
		}
	}
}
