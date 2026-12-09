package feature_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
	"golang.org/x/crypto/ssh"

	laravel "go.laravel.com"
	"go.laravel.com/auth"
	"go.laravel.com/config"
	"go.laravel.com/crypt"
	"go.laravel.com/web"

	"app/bootstrap"
	"app/hub"
	"app/models"
	"app/protocol"
	"app/services"
)

// chatter is a test user with a GitHub identity and an approved key.
type chatter struct {
	user models.User
	key  ssh.Signer
}

func newChatter(t *testing.T, id int64, login string) chatter {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return chatter{user: models.User{ID: id, Name: login, GitHubID: &id, Login: &login}, key: key}
}

// approve approves exactly the keys it's given.
type approve map[int64]ssh.PublicKey

func (a approve) Approved(_ context.Context, uid int64, key ssh.PublicKey) (bool, error) {
	return a[uid] != nil && bytes.Equal(a[uid].Marshal(), key.Marshal()), nil
}

// serve runs the whole application on a real listener, because upgrading
// to a WebSocket hijacks the connection and the in-process test client
// can't. The X-Test-User header picks which of users is logged in, after
// the web middleware, the same way laraveltest's ActingAs does. #test's
// messages live in memory and the given chatters' keys are approved.
func serve(t *testing.T, users ...chatter) string {
	t.Helper()

	options := bootstrap.Options()
	options.Env = config.ReadTestingEnv(config.Root()).With(map[string]string{
		"APP_ENV":           "testing",
		"APP_KEY":           crypt.GenerateKey(crypt.AES256CBC),
		"CACHE_STORE":       "memory",
		"MESG_NODE_KEY":     "",
		"OTEL_SDK_DISABLED": "true",
		"SESSION_DRIVER":    "memory",
	})
	byName := map[string]*models.User{}
	keys := approve{}
	for _, c := range users {
		byName[c.user.Name] = &c.user
		if c.user.GitHubID != nil {
			keys[*c.user.GitHubID] = c.key.PublicKey()
		}
	}
	middleware := options.Middleware
	options.Middleware = func(m *laravel.Middleware, cfg *config.Config) {
		middleware(m, cfg)
		m.Web.Append(web.WrapMiddleware(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if user := byName[r.Header.Get("X-Test-User")]; user != nil {
					r = r.WithContext(auth.WithUser(r.Context(), user))
				}
				next.ServeHTTP(w, r)
			})
		}))
	}

	app, err := laravel.New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = app.Close() })

	node, err := hub.NodeKey("")
	if err != nil {
		t.Fatal(err)
	}
	hubs := hub.NewHubs(hub.Config{
		Node:  node,
		Guard: &protocol.Guard{Keys: keys, Nonces: &protocol.MemoryNonces{}},
		Store: &hub.MemoryStore{},
	}, services.Channels, nil)
	t.Cleanup(hubs.Close)
	services.From(app.Context(t.Context())).Hubs = hubs

	server := httptest.NewServer(app)
	t.Cleanup(server.Close)

	return "ws" + strings.TrimPrefix(server.URL, "http") + "/ws?channel=%23test"
}

func dial(t *testing.T, url, user string, header http.Header) (*websocket.Conn, *http.Response, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	if header == nil {
		header = http.Header{}
	}
	header.Set("X-Test-User", user)

	return websocket.Dial(ctx, url, &websocket.DialOptions{HTTPHeader: header})
}

// frame is any frame the server sends.
type frame struct {
	Type    string            `json:"t"`
	Channel string            `json:"channel"`
	Head    int64             `json:"head"`
	History []json.RawMessage `json:"history"`
	Here    []hub.Author      `json:"here"`
	You     hub.Author        `json:"you"`
	NodeKey string            `json:"node_key"`
	Message *protocol.Message `json:"m"`
	Nonce   protocol.Nonce    `json:"nonce"`
	Error   string            `json:"error"`
}

func read(t *testing.T, conn *websocket.Conn) frame {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var f frame
	if err := wsjson.Read(ctx, conn, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func connect(t *testing.T, url string, c chatter) (*websocket.Conn, frame) {
	t.Helper()
	conn, _, err := dial(t, url, c.user.Name, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.CloseNow() })
	welcome := read(t, conn)
	if welcome.Type != "welcome" || welcome.Channel != "#test" || welcome.You.UID != *c.user.GitHubID {
		t.Fatalf("first frame = %+v, want a welcome to #test", welcome)
	}
	return conn, welcome
}

func say(t *testing.T, conn *websocket.Conn, c chatter, key ssh.Signer, body string) protocol.Nonce {
	t.Helper()
	nonce := make([]byte, protocol.NonceSize)
	rand.Read(nonce)
	m := protocol.Message{
		V: 1, Channel: "#test", UID: *c.user.GitHubID, ClientTime: time.Now().UnixMilli(),
		Nonce: nonce, Kind: protocol.KindMsg, Body: body,
	}
	sig, err := protocol.Sign(m.Signed(), key)
	if err != nil {
		t.Fatal(err)
	}
	m.Sig = sig
	if err := wsjson.Write(t.Context(), conn, map[string]any{"t": "post", "m": m}); err != nil {
		t.Fatal(err)
	}
	return nonce
}

func TestTwoPeopleChatInTest(t *testing.T) {
	alice, bob := newChatter(t, 583231, "alice"), newChatter(t, 9919, "bob")
	url := serve(t, alice, bob)

	a, welcome := connect(t, url, alice)
	if len(welcome.Here) != 1 || len(welcome.History) != 0 {
		t.Fatalf("alice's welcome = %+v", welcome)
	}
	b, welcome := connect(t, url, bob)
	if len(welcome.Here) != 2 {
		t.Fatalf("bob's welcome = %+v, want both here", welcome)
	}
	if here := read(t, a); here.Type != "here" || len(here.Here) != 2 {
		t.Fatalf("alice wasn't told bob arrived: %+v", here)
	}

	say(t, a, alice, alice.key, "hello, bob")
	for _, conn := range []*websocket.Conn{a, b} {
		got := read(t, conn)
		if got.Type != "msg" || got.Message.Body != "hello, bob" || got.Message.Account != "alice" || got.Message.Seq != 1 {
			t.Fatalf("frame = %+v, want alice's message at seq 1", got)
		}
	}
	say(t, b, bob, bob.key, "hi alice")
	for _, conn := range []*websocket.Conn{a, b} {
		if got := read(t, conn); got.Message == nil || got.Message.Seq != 2 {
			t.Fatalf("frame = %+v, want bob's message at seq 2", got)
		}
	}

	// A late joiner gets the scrollback, and it all verifies against the
	// node key the welcome names.
	c, welcome := connect(t, url, bob)
	defer c.CloseNow()
	node, _, _, _, err := ssh.ParseAuthorizedKey([]byte(welcome.NodeKey))
	if err != nil {
		t.Fatal(err)
	}
	var history bytes.Buffer
	for _, m := range welcome.History {
		history.Write(append(m, '\n'))
	}
	if report := protocol.VerifyHistory(&history, node); !report.OK() || report.Messages != 2 {
		t.Fatalf("scrollback doesn't verify: %+v", report)
	}
}

func TestPostsWithUnapprovedKeysAreRefused(t *testing.T) {
	alice := newChatter(t, 583231, "alice")
	url := serve(t, alice)
	conn, _ := connect(t, url, alice)

	stranger := newChatter(t, 1, "stranger")
	nonce := say(t, conn, alice, stranger.key, "not my key")
	got := read(t, conn)
	if got.Type != "error" || !bytes.Equal(got.Nonce, nonce) || !strings.Contains(got.Error, "not approved") {
		t.Fatalf("frame = %+v, want an error for that nonce", got)
	}
}

func TestSocketResumesAfterSeq(t *testing.T) {
	alice := newChatter(t, 583231, "alice")
	url := serve(t, alice)
	conn, _ := connect(t, url, alice)
	for _, body := range []string{"one", "two", "three"} {
		say(t, conn, alice, alice.key, body)
		read(t, conn)
	}

	_, welcome := connect(t, url+"&after=1", alice)
	if len(welcome.History) != 2 || welcome.Head != 3 {
		t.Fatalf("resumed with %d messages and head %d, want 2 and 3", len(welcome.History), welcome.Head)
	}
}

func TestSocketRefusals(t *testing.T) {
	alice := newChatter(t, 583231, "alice")
	unlinked := chatter{user: models.User{ID: 7, Name: "unlinked"}, key: alice.key}
	url := serve(t, alice)

	cases := []struct {
		name, url, user string
		header          http.Header
		status          int
	}{
		{"guest", url, "", nil, http.StatusUnauthorized},
		{"other origin", url, "alice", http.Header{"Origin": {"https://evil.example"}}, http.StatusForbidden},
		{"unknown channel", strings.Replace(url, "%23test", "%23nope", 1), "alice", nil, http.StatusNotFound},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, res, err := dial(t, c.url, c.user, c.header)
			if err == nil {
				t.Fatal("socket opened")
			}
			if res == nil || res.StatusCode != c.status {
				t.Fatalf("status = %v, want %d", res, c.status)
			}
		})
	}

	t.Run("no GitHub account", func(t *testing.T) {
		url := serve(t, alice, unlinked)
		_, res, err := dial(t, url, "unlinked", nil)
		if err == nil || res == nil || res.StatusCode != http.StatusForbidden {
			t.Fatalf("status = %v, want 403", res)
		}
	})
}
