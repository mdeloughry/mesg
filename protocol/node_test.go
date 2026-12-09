package protocol_test

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"app/protocol"
)

// seeded returns an Ed25519 signer from a fixed seed. Ed25519 and SSHSIG
// are deterministic, so the golden history is too.
func seeded(t *testing.T, b byte) ssh.Signer {
	t.Helper()
	signer, err := ssh.NewSignerFromKey(ed25519.NewKeyFromSeed(bytes.Repeat([]byte{b}, ed25519.SeedSize)))
	if err != nil {
		t.Fatal(err)
	}
	return signer
}

// history builds a small, valid #test history: two authors, a reply and a
// reaction, signed by node.
func history(t *testing.T, node ssh.Signer) []protocol.Message {
	t.Helper()
	alice, bob := seeded(t, 1), seeded(t, 2)
	type entry struct {
		author  ssh.Signer
		account string
		uid     int64
		kind    protocol.Kind
		reply   string
		body    string
	}
	entries := []entry{
		{alice, "alice", 583231, protocol.KindMsg, "", "hello, world"},
		{bob, "bob", 9919, protocol.KindMsg, "", "ça va? 👋"},
		{alice, "alice", 583231, protocol.KindMe, "", "waves"},
		{bob, "bob", 9919, protocol.KindReact, "MSGID0000000000000000000001", "+1"},
	}

	var out []protocol.Message
	for i, e := range entries {
		m := protocol.Message{
			V: protocol.Version, MsgID: "MSGID" + strings.Repeat("0", 21) + string(rune('1'+i)),
			Channel: "#test", Account: e.account, UID: e.uid,
			Time: now.UnixMilli() + int64(i)*1000, ClientTime: now.UnixMilli() + int64(i)*1000 - 40,
			Nonce: bytes.Repeat([]byte{byte(i + 1)}, protocol.NonceSize),
			Kind:  e.kind, Reply: e.reply, Body: e.body, Seq: int64(41 + i),
		}
		m.Sig = sign(t, m.Signed(), e.author)
		nsig, err := protocol.NodeSign(m, node)
		if err != nil {
			t.Fatal(err)
		}
		m.NSig = nsig
		out = append(out, m)
	}
	return out
}

func jsonl(t *testing.T, ms []protocol.Message) []byte {
	t.Helper()
	var b bytes.Buffer
	for _, m := range ms {
		line, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		b.Write(line)
		b.WriteByte('\n')
	}
	return b.Bytes()
}

func TestHistoryMatchesGoldenFile(t *testing.T) {
	node := seeded(t, 9)
	got := jsonl(t, history(t, node))
	historyPath := filepath.Join("testdata", "history-v1.jsonl")
	keyPath := filepath.Join("testdata", "node-v1.pub")

	if *update {
		if err := os.WriteFile(historyPath, got, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(keyPath, ssh.MarshalAuthorizedKey(node.PublicKey()), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	want, err := os.ReadFile(historyPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("history changed; if that's intended, run go test ./protocol -update\n got %s\nwant %s", got, want)
	}

	report := protocol.VerifyHistory(bytes.NewReader(want), node.PublicKey())
	if !report.OK() || report.Messages != 4 || report.FirstSeq != 41 || report.LastSeq != 44 || len(report.Authors) != 2 {
		t.Errorf("golden history doesn't verify: %+v", report)
	}
}

func TestNodeSignatureAcceptsP256Authors(t *testing.T) {
	node := seeded(t, 9)
	m := history(t, node)[0]
	m.Sig = sign(t, m.Signed(), p256Signer(t))
	nsig, err := protocol.NodeSign(m, node)
	if err != nil {
		t.Fatal(err)
	}
	m.NSig = nsig
	if _, err := m.Verify(node.PublicKey()); err != nil {
		t.Fatal(err)
	}
}

func TestVerifyHistoryFindsTampering(t *testing.T) {
	node := seeded(t, 9)
	other := seeded(t, 8)

	cases := []struct {
		name   string
		change func(ms []protocol.Message) []protocol.Message
		want   string
	}{
		{"edited body", func(ms []protocol.Message) []protocol.Message { ms[1].Body = "edited"; return ms }, "sig:"},
		{"renamed account", func(ms []protocol.Message) []protocol.Message { ms[1].Account = "mallory"; return ms }, "nsig:"},
		{"moved time", func(ms []protocol.Message) []protocol.Message { ms[2].Time++; return ms }, "nsig:"},
		{"dropped message", func(ms []protocol.Message) []protocol.Message { return append(ms[:1], ms[2:]...) }, "seq follows 41"},
		{"swapped order", func(ms []protocol.Message) []protocol.Message { ms[1], ms[2] = ms[2], ms[1]; return ms }, "seq follows 41"},
		{"replayed message", func(ms []protocol.Message) []protocol.Message { return append(ms, ms[3]) }, "used twice"},
		{"author sig as nsig", func(ms []protocol.Message) []protocol.Message { ms[0].NSig = ms[0].Sig; return ms }, "nsig:"},
		{"sig moved to another message", func(ms []protocol.Message) []protocol.Message { ms[0].Sig = ms[2].Sig; return ms }, "sig:"},
		{"signed by another node", func(ms []protocol.Message) []protocol.Message {
			nsig, err := protocol.NodeSign(ms[0], other)
			if err != nil {
				t.Fatal(err)
			}
			ms[0].NSig = nsig
			return ms
		}, "not the home node"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			report := protocol.VerifyHistory(bytes.NewReader(jsonl(t, c.change(history(t, node)))), node.PublicKey())
			if report.OK() {
				t.Fatal("tampered history verified")
			}
			var all []string
			for _, p := range report.Problems {
				all = append(all, p.String())
			}
			if !strings.Contains(strings.Join(all, "\n"), c.want) {
				t.Errorf("problems don't mention %q:\n%s", c.want, strings.Join(all, "\n"))
			}
		})
	}
}

func TestVerifyHistoryRejectsBadLines(t *testing.T) {
	node := seeded(t, 9)
	good := jsonl(t, history(t, node)[:1])

	for name, input := range map[string]string{
		"unknown field": strings.Replace(string(good), `{"v":1,`, `{"v":1,"extra":true,`, 1),
		"not json":      "hello\n",
		"other channel": string(good) + strings.Replace(string(jsonl(t, history(t, node)[1:2])), `"#test"`, `"#other"`, 1),
		"empty":         "",
	} {
		t.Run(name, func(t *testing.T) {
			report := protocol.VerifyHistory(strings.NewReader(input), node.PublicKey())
			if report.OK() {
				t.Fatal("verified")
			}
		})
	}

	if _, err := protocol.NodeSign(protocol.Message{}, node); !errors.Is(err, protocol.ErrInvalid) {
		t.Errorf("NodeSign on an empty message: %v", err)
	}
}

// TestNodeSignatureVerifiesWithOpenSSH checks a third party can verify an
// nsig with nothing but ssh-keygen and the node's public key.
func TestNodeSignatureVerifiesWithOpenSSH(t *testing.T) {
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		t.Skip("ssh-keygen not installed")
	}
	node := seeded(t, 9)
	m := history(t, node)[0]
	payload, err := m.NodeCanonical()
	if err != nil {
		t.Fatal(err)
	}

	var armored strings.Builder
	armored.WriteString("-----BEGIN SSH SIGNATURE-----\n")
	for s := m.NSig; s != ""; {
		n := min(70, len(s))
		armored.WriteString(s[:n] + "\n")
		s = s[n:]
	}
	armored.WriteString("-----END SSH SIGNATURE-----\n")

	dir := t.TempDir()
	sigPath, allowedPath := filepath.Join(dir, "nsig"), filepath.Join(dir, "allowed")
	if err := os.WriteFile(sigPath, []byte(armored.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	allowed := "node " + string(ssh.MarshalAuthorizedKey(node.PublicKey()))
	if err := os.WriteFile(allowedPath, []byte(allowed), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(keygen, "-Y", "verify", "-f", allowedPath, "-I", "node", "-n", protocol.NodeNamespace, "-s", sigPath)
	cmd.Stdin = bytes.NewReader(payload)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
