// Package spike holds the throwaway browser signer check for #2. Its routes
// only exist when APP_ENV=local. Delete it once the results are recorded.
package spike

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"go.laravel.com/inertia"
	"go.laravel.com/web"
	"golang.org/x/crypto/ssh"

	"app/protocol"
)

// Show renders the check page with the golden vectors from the protocol
// package's testdata (read from disk: local only).
func Show(r *web.Request) *web.Response {
	raw, err := os.ReadFile(filepath.Join("protocol", "testdata", "canonical-v1.json"))
	if err != nil {
		return web.Abort(http.StatusInternalServerError)
	}

	return inertia.Render("spike/Signer", inertia.Props{"vectors": json.RawMessage(raw)})
}

type item struct {
	Name    string `json:"name"`
	Live    bool   `json:"live"`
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
	Sig string `json:"sig"`
}

type result struct {
	Name   string `json:"name"`
	Guard  string `json:"guard"`
	Keygen string `json:"keygen"`
}

type oneKey struct{ key ssh.PublicKey }

func (k oneKey) Approved(_ context.Context, _ int64, key ssh.PublicKey) (bool, error) {
	return bytes.Equal(k.key.Marshal(), key.Marshal()), nil
}

// Verify checks each signature with protocol.Guard (golden vectors use
// their own client_time as "now"; live messages use the real clock) and
// with ssh-keygen -Y verify.
func Verify(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PublicKey string `json:"publicKey"`
		Items     []item `json:"items"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(req.PublicKey))
	if err != nil {
		http.Error(w, "bad public key: "+err.Error(), http.StatusBadRequest)
		return
	}

	nonces := &protocol.MemoryNonces{}
	results := make([]result, 0, len(req.Items))
	for _, it := range req.Items {
		nonce, err := base64.RawURLEncoding.DecodeString(it.Message.Nonce)
		if err != nil {
			results = append(results, result{Name: it.Name, Guard: "bad nonce", Keygen: "skipped"})
			continue
		}
		m := protocol.Signed{
			V: it.Message.V, Channel: it.Message.Channel, UID: it.Message.UID,
			ClientTime: it.Message.ClientTime, Nonce: nonce, Kind: protocol.Kind(it.Message.Kind),
			Reply: it.Message.Reply, Body: it.Message.Body,
		}
		now := time.Now
		if !it.Live {
			now = func() time.Time { return time.UnixMilli(m.ClientTime) }
		}
		g := protocol.Guard{Keys: oneKey{pub}, Nonces: nonces, Now: now}

		res := result{Name: it.Name, Guard: "ok", Keygen: keygenVerify(r.Context(), req.PublicKey, m.Canonical(), it.Sig)}
		if _, err := g.Accept(r.Context(), m, it.Sig); err != nil {
			res.Guard = err.Error()
		}
		results = append(results, res)
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"fingerprint": ssh.FingerprintSHA256(pub), "results": results})
}

func keygenVerify(ctx context.Context, publicKey string, canonical []byte, sig string) string {
	keygen, err := exec.LookPath("ssh-keygen")
	if err != nil {
		return "ssh-keygen not installed"
	}
	blob, err := base64.StdEncoding.DecodeString(sig)
	if err != nil {
		return "not base64"
	}
	dir, err := os.MkdirTemp("", "mesg-spike-")
	if err != nil {
		return err.Error()
	}
	defer os.RemoveAll(dir)

	var armored strings.Builder
	armored.WriteString("-----BEGIN SSH SIGNATURE-----\n")
	enc := base64.StdEncoding.EncodeToString(blob)
	for len(enc) > 70 {
		armored.WriteString(enc[:70] + "\n")
		enc = enc[70:]
	}
	armored.WriteString(enc + "\n-----END SSH SIGNATURE-----\n")

	signers := filepath.Join(dir, "allowed_signers")
	sigPath := filepath.Join(dir, "msg.sig")
	if err := os.WriteFile(signers, []byte("spike "+strings.TrimSpace(publicKey)+"\n"), 0o600); err != nil {
		return err.Error()
	}
	if err := os.WriteFile(sigPath, []byte(armored.String()), 0o600); err != nil {
		return err.Error()
	}

	cmd := exec.CommandContext(ctx, keygen, "-Y", "verify", "-f", signers, "-I", "spike", "-n", protocol.Namespace, "-s", sigPath)
	cmd.Stdin = bytes.NewReader(canonical)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Sprintf("failed: %s", strings.TrimSpace(string(out)))
	}
	return "ok"
}
