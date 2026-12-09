package protocol_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hiddeco/sshsig"
	"golang.org/x/crypto/ssh"

	"app/protocol"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

var now = time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)

func message() protocol.Signed {
	return protocol.Signed{
		V:          protocol.Version,
		Channel:    "#test",
		UID:        583231,
		ClientTime: now.UnixMilli(),
		Nonce:      bytes.Repeat([]byte{0xab}, protocol.NonceSize),
		Kind:       protocol.KindMsg,
		Body:       "hello, world",
	}
}

func ed25519Signer(t *testing.T) ssh.Signer {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

func p256Signer(t *testing.T) ssh.Signer {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

// approved approves exactly one key for one uid.
type approved struct {
	uid int64
	key ssh.PublicKey
}

func (a approved) Approved(_ context.Context, uid int64, key ssh.PublicKey) (bool, error) {
	return uid == a.uid && bytes.Equal(key.Marshal(), a.key.Marshal()), nil
}

func guard(signer ssh.Signer) *protocol.Guard {
	return &protocol.Guard{
		Keys:   approved{uid: 583231, key: signer.PublicKey()},
		Nonces: &protocol.MemoryNonces{Now: func() time.Time { return now }},
		Now:    func() time.Time { return now },
	}
}

func sign(t *testing.T, m protocol.Signed, signer ssh.Signer) string {
	t.Helper()
	sig, err := protocol.Sign(m, signer)
	if err != nil {
		t.Fatal(err)
	}
	return sig
}

func TestCanonicalMatchesGoldenFile(t *testing.T) {
	type vector struct {
		Name    string `json:"name"`
		Message struct {
			V          int    `json:"v"`
			Channel    string `json:"channel"`
			UID        int64  `json:"uid"`
			ClientTime int64  `json:"client_time"`
			Nonce      string `json:"nonce"`
			Kind       string `json:"kind"`
			Reply      string `json:"reply"`
			Body       string `json:"body"`
		} `json:"message"`
		Canonical string `json:"canonical_hex"`
	}

	path := filepath.Join("testdata", "canonical-v1.json")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var vectors []vector
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}

	for i, v := range vectors {
		nonce, err := base64.RawURLEncoding.DecodeString(v.Message.Nonce)
		if err != nil {
			t.Fatal(err)
		}
		m := protocol.Signed{
			V: v.Message.V, Channel: v.Message.Channel, UID: v.Message.UID,
			ClientTime: v.Message.ClientTime, Nonce: nonce, Kind: protocol.Kind(v.Message.Kind),
			Reply: v.Message.Reply, Body: v.Message.Body,
		}
		if err := m.Validate(); err != nil {
			t.Fatalf("%s: %v", v.Name, err)
		}
		got := hex.EncodeToString(m.Canonical())
		if *update {
			vectors[i].Canonical = got
			continue
		}
		if got != v.Canonical {
			t.Errorf("%s:\n got %s\nwant %s", v.Name, got, v.Canonical)
		}
	}

	if *update {
		out, _ := json.MarshalIndent(vectors, "", "  ")
		if err := os.WriteFile(path, append(out, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestAcceptsEd25519AndP256(t *testing.T) {
	for name, signer := range map[string]ssh.Signer{"ed25519": ed25519Signer(t), "p256": p256Signer(t)} {
		t.Run(name, func(t *testing.T) {
			m := message()
			key, err := guard(signer).Accept(t.Context(), m, sign(t, m, signer))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(key.Marshal(), signer.PublicKey().Marshal()) {
				t.Fatal("returned a different key")
			}
		})
	}
}

func TestRejectsChangedFields(t *testing.T) {
	signer := ed25519Signer(t)
	sig := sign(t, message(), signer)

	changes := map[string]func(*protocol.Signed){
		"channel":     func(m *protocol.Signed) { m.Channel = "#other" },
		"uid":         func(m *protocol.Signed) { m.UID = 1 },
		"client_time": func(m *protocol.Signed) { m.ClientTime++ },
		"nonce":       func(m *protocol.Signed) { m.Nonce = bytes.Repeat([]byte{1}, protocol.NonceSize) },
		"kind":        func(m *protocol.Signed) { m.Kind = protocol.KindMe },
		"reply":       func(m *protocol.Signed) { m.Reply = "abc" },
		"body":        func(m *protocol.Signed) { m.Body = "hello, world!" },
	}
	for field, change := range changes {
		t.Run(field, func(t *testing.T) {
			m := message()
			change(&m)
			g := guard(signer)
			g.Keys = approved{uid: m.UID, key: signer.PublicKey()}
			if _, err := g.Accept(t.Context(), m, sig); !errors.Is(err, protocol.ErrSignature) {
				t.Fatalf("err = %v, want ErrSignature", err)
			}
		})
	}
}

func TestRejectsForeignSignatures(t *testing.T) {
	signer := ed25519Signer(t)
	m := message()

	raw := func(s ssh.Signer, h sshsig.HashAlgorithm, namespace string) string {
		sig, err := sshsig.Sign(bytes.NewReader(m.Canonical()), s, h, namespace)
		if err != nil {
			t.Fatal(err)
		}
		return base64.StdEncoding.EncodeToString(sig.Marshal())
	}

	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	rsaSigner, _ := ssh.NewSignerFromKey(rsaKey)

	cases := map[string]struct {
		sig  string
		want error
	}{
		"other namespace": {raw(signer, sshsig.HashSHA512, "file"), protocol.ErrSignature},
		"sha256":          {raw(signer, sshsig.HashSHA256, protocol.Namespace), protocol.ErrSignature},
		"rsa key":         {raw(rsaSigner, sshsig.HashSHA512, protocol.Namespace), protocol.ErrKeyType},
		"not base64":      {"!!!", protocol.ErrSignature},
		"garbage":         {base64.StdEncoding.EncodeToString([]byte("SSHSIG nope")), protocol.ErrSignature},
		"too long":        {strings.Repeat("A", protocol.MaxSignature+4), protocol.ErrSignature},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := guard(signer).Accept(t.Context(), m, c.sig); !errors.Is(err, c.want) {
				t.Fatalf("err = %v, want %v", err, c.want)
			}
		})
	}
}

func TestRejectsUnapprovedKey(t *testing.T) {
	signer, stranger := ed25519Signer(t), ed25519Signer(t)
	m := message()

	_, err := guard(signer).Accept(t.Context(), m, sign(t, m, stranger))
	if !errors.Is(err, protocol.ErrKeyNotApproved) {
		t.Fatalf("err = %v, want ErrKeyNotApproved", err)
	}
}

func TestClockWindow(t *testing.T) {
	signer := ed25519Signer(t)

	for offset, ok := range map[time.Duration]bool{
		-protocol.Skew:               true,
		protocol.Skew:                true,
		-protocol.Skew - time.Second: false,
		protocol.Skew + time.Second:  false,
	} {
		m := message()
		m.ClientTime = now.Add(offset).UnixMilli()
		_, err := guard(signer).Accept(t.Context(), m, sign(t, m, signer))
		if ok && err != nil {
			t.Errorf("offset %s: %v", offset, err)
		}
		if !ok && !errors.Is(err, protocol.ErrClock) {
			t.Errorf("offset %s: err = %v, want ErrClock", offset, err)
		}
	}
}

func TestNonceIsSingleUse(t *testing.T) {
	signer := ed25519Signer(t)
	g := guard(signer)
	m := message()
	sig := sign(t, m, signer)

	if _, err := g.Accept(t.Context(), m, sig); err != nil {
		t.Fatal(err)
	}
	if _, err := g.Accept(t.Context(), m, sig); !errors.Is(err, protocol.ErrReplay) {
		t.Fatalf("err = %v, want ErrReplay", err)
	}
}

func TestBadSignatureDoesNotSpendNonce(t *testing.T) {
	signer := ed25519Signer(t)
	g := guard(signer)
	m := message()

	forged := m
	forged.Body = "forged"
	if _, err := g.Accept(t.Context(), forged, sign(t, m, signer)); !errors.Is(err, protocol.ErrSignature) {
		t.Fatalf("err = %v, want ErrSignature", err)
	}
	if _, err := g.Accept(t.Context(), m, sign(t, m, signer)); err != nil {
		t.Fatalf("real message refused after a forgery with its nonce: %v", err)
	}
}

func TestValidate(t *testing.T) {
	cases := map[string]func(*protocol.Signed){
		"version":         func(m *protocol.Signed) { m.V = 2 },
		"empty channel":   func(m *protocol.Signed) { m.Channel = "" },
		"channel space":   func(m *protocol.Signed) { m.Channel = "#a b" },
		"long channel":    func(m *protocol.Signed) { m.Channel = "#" + strings.Repeat("a", protocol.MaxChannel) },
		"uid":             func(m *protocol.Signed) { m.UID = 0 },
		"client_time":     func(m *protocol.Signed) { m.ClientTime = 0 },
		"short nonce":     func(m *protocol.Signed) { m.Nonce = []byte{1} },
		"unknown kind":    func(m *protocol.Signed) { m.Kind = "post" },
		"empty msg":       func(m *protocol.Signed) { m.Body = "" },
		"long body":       func(m *protocol.Signed) { m.Body = strings.Repeat("a", protocol.MaxBody+1) },
		"bad utf8":        func(m *protocol.Signed) { m.Body = "\xff" },
		"reply control":   func(m *protocol.Signed) { m.Reply = "a\nb" },
		"topic reply":     func(m *protocol.Signed) { m.Kind, m.Reply = protocol.KindTopic, "abc" },
		"redact no reply": func(m *protocol.Signed) { m.Kind = protocol.KindRedact },
		"react no body":   func(m *protocol.Signed) { m.Kind, m.Reply, m.Body = protocol.KindReact, "abc", "" },
	}
	for name, change := range cases {
		m := message()
		change(&m)
		if err := m.Validate(); !errors.Is(err, protocol.ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}

	ok := message()
	ok.Kind, ok.Reply, ok.Body = protocol.KindRedact, "abc", ""
	if err := ok.Validate(); err != nil {
		t.Errorf("redact without reason: %v", err)
	}
}

// TestOpenSSHInterop signs the canonical bytes with ssh-keygen, the way
// the terminal and CI will, and checks the Go side accepts it.
func TestOpenSSHInterop(t *testing.T) {
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("ssh-keygen not installed")
	}

	for _, kind := range []string{"ed25519", "ecdsa"} {
		t.Run(kind, func(t *testing.T) {
			dir := t.TempDir()
			keyPath := filepath.Join(dir, "id")
			args := []string{"-q", "-t", kind, "-N", "", "-f", keyPath}
			if kind == "ecdsa" {
				args = append(args, "-b", "256")
			}
			if out, err := exec.Command(keygen, args...).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}

			m := message()
			msgPath := filepath.Join(dir, "msg")
			if err := os.WriteFile(msgPath, m.Canonical(), 0o600); err != nil {
				t.Fatal(err)
			}
			if out, err := exec.Command(keygen, "-Y", "sign", "-n", protocol.Namespace, "-f", keyPath, msgPath).CombinedOutput(); err != nil {
				t.Fatalf("%v: %s", err, out)
			}

			armored, err := os.ReadFile(msgPath + ".sig")
			if err != nil {
				t.Fatal(err)
			}
			sig, err := protocol.FromArmored(armored)
			if err != nil {
				t.Fatal(err)
			}
			pubLine, err := os.ReadFile(keyPath + ".pub")
			if err != nil {
				t.Fatal(err)
			}
			pub, _, _, _, err := ssh.ParseAuthorizedKey(pubLine)
			if err != nil {
				t.Fatal(err)
			}

			g := &protocol.Guard{
				Keys:   approved{uid: m.UID, key: pub},
				Nonces: &protocol.MemoryNonces{},
				Now:    func() time.Time { return now },
			}
			if _, err := g.Accept(t.Context(), m, sig); err != nil {
				t.Fatal(err)
			}
		})
	}
}
