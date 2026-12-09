package feature_test

import (
	"crypto/rand"
	"strings"
	"testing"
	"time"

	"go.laravel.com/db"
	"go.laravel.com/laraveltest"
	"golang.org/x/crypto/ssh"

	"app/database/factories"
	"app/hub"
	"app/models"
	"app/protocol"
	"app/services"
	"app/tests"
)

// chat sets up #test on Postgres with alice's key approved, posts bodies
// through the hub, and returns the client, alice and the node key.
func chat(t *testing.T, bodies ...string) (*laraveltest.Client, models.User, ssh.PublicKey) {
	t.Helper()
	client := tests.New(t)
	alice := newChatter(t, 583231, "alice")
	user := client.Create(factories.User, func(u *models.User) {
		u.GitHubID, u.Login = alice.user.GitHubID, alice.user.Login
	})

	node, err := hub.NodeKey("")
	if err != nil {
		t.Fatal(err)
	}
	hubs := hub.NewHubs(hub.Config{
		Node:  node,
		Guard: &protocol.Guard{Keys: approve{583231: alice.key.PublicKey()}, Nonces: &protocol.MemoryNonces{}},
		Store: models.Messages{},
	}, services.Channels, nil)
	t.Cleanup(hubs.Close)
	services.From(client.Context()).Hubs = hubs

	channel, err := hubs.Get("#test")
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range bodies {
		nonce := make([]byte, protocol.NonceSize)
		rand.Read(nonce)
		s := protocol.Signed{V: 1, Channel: "#test", UID: 583231, ClientTime: time.Now().UnixMilli(), Nonce: nonce, Kind: protocol.KindMsg, Body: body}
		sig, err := protocol.Sign(s, alice.key)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := channel.Post(client.Context(), hub.Author{UID: 583231, Account: "alice"}, s, sig); err != nil {
			t.Fatal(err)
		}
	}

	return client, user, node.PublicKey()
}

func TestMessagesAreSavedAndServedAsVerifiableHistory(t *testing.T) {
	client, user, node := chat(t, "one", "two ✓", "three")

	body := client.ActingAs(&user).Get("/c/test/history").AssertOK().Body
	report := protocol.VerifyHistory(strings.NewReader(body), node)
	if !report.OK() || report.Messages != 3 || report.LastSeq != 3 {
		t.Fatalf("history doesn't verify: %+v\n%s", report, body)
	}

	key := client.Get("/.well-known/mesg-node").AssertOK().Body
	if got, _, _, _, err := ssh.ParseAuthorizedKey([]byte(key)); err != nil || ssh.FingerprintSHA256(got) != ssh.FingerprintSHA256(node) {
		t.Errorf("well-known key = %q, want the node's", key)
	}
}

func TestStoreReadsBackInOrder(t *testing.T) {
	client, _, _ := chat(t, "a", "b", "c", "d")
	store := models.Messages{}

	seq, _, err := store.Head(client.Context(), "#test")
	if err != nil || seq != 4 {
		t.Fatalf("head = %d, %v", seq, err)
	}
	latest, err := store.Latest(client.Context(), "#test", 2)
	if err != nil || len(latest) != 2 || latest[0].Body != "c" || latest[1].Body != "d" {
		t.Fatalf("latest = %+v, %v", latest, err)
	}
	after, err := store.After(client.Context(), "#test", 1, 2)
	if err != nil || len(after) != 2 || after[0].Body != "b" || after[1].Body != "c" {
		t.Fatalf("after = %+v, %v", after, err)
	}
	if seq, _, _ := store.Head(client.Context(), "#empty"); seq != 0 {
		t.Errorf("empty channel head = %d", seq)
	}
}

func TestStoreRefusesATakenSeq(t *testing.T) {
	client, _, _ := chat(t, "first")
	m, err := models.Messages{}.Latest(client.Context(), "#test", 1)
	if err != nil {
		t.Fatal(err)
	}
	again := m[0]
	again.MsgID, again.Nonce = "another", make([]byte, protocol.NonceSize)
	if err := (models.Messages{}).Append(client.Context(), again); err == nil {
		t.Fatal("saved a second message at seq 1")
	}
}

func TestStoreRefusesAReusedNonce(t *testing.T) {
	client, _, _ := chat(t, "first")
	m, err := models.Messages{}.Latest(client.Context(), "#test", 1)
	if err != nil {
		t.Fatal(err)
	}
	again := m[0]
	again.MsgID, again.Seq = "another", 2
	if err := (models.Messages{}).Append(client.Context(), again); err == nil {
		t.Fatal("saved a replayed nonce")
	}
}

func TestDeletingAnAccountErasesItsMessages(t *testing.T) {
	client, user, _ := chat(t, "mine")
	if _, err := db.Table("users").WhereEq("id", user.ID).Delete(client.Context()); err != nil {
		t.Fatal(err)
	}
	if n, err := db.Table("messages").Count(client.Context()); err != nil || n != 0 {
		t.Fatalf("%d messages left, %v", n, err)
	}
}

func TestHistoryNeedsASignedInUser(t *testing.T) {
	client := tests.New(t)
	if status := client.Get("/c/test/history").Status; status == 200 {
		t.Fatal("guest read the history")
	}
}
