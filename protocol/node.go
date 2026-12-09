package protocol

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"

	"github.com/hiddeco/sshsig"
	"golang.org/x/crypto/ssh"
)

const (
	// NodeNamespace is the SSHSIG namespace of every node signature. It
	// differs from Namespace, so an author signature can never pass as a
	// node signature or the other way round.
	NodeNamespace = "mesg-node-v1"
	// MaxAccount is the longest GitHub login.
	MaxAccount = 39

	nodeIntent = "mesg.node"
)

// Nonce is a message nonce. In JSON it's base64url without padding.
type Nonce []byte

func (n Nonce) MarshalText() ([]byte, error) {
	return []byte(base64.RawURLEncoding.EncodeToString(n)), nil
}

func (n *Nonce) UnmarshalText(b []byte) error {
	raw, err := base64.RawURLEncoding.DecodeString(string(b))
	if err != nil {
		return invalid("nonce isn't base64url")
	}
	*n = raw

	return nil
}

// Message is a message as the home node stores, sends and serves it: the
// author's signed fields and signature, plus the fields the node assigns
// (msgid, account, time, seq) and the node's signature over all of it.
type Message struct {
	V          int    `json:"v"`
	MsgID      string `json:"msgid"`
	Channel    string `json:"channel"`
	Account    string `json:"account"`
	UID        int64  `json:"uid"`
	Time       int64  `json:"time"` // Unix milliseconds, from the home node's clock
	ClientTime int64  `json:"client_time"`
	Nonce      Nonce  `json:"nonce"`
	Reply      string `json:"reply"`
	Kind       Kind   `json:"kind"`
	Body       string `json:"body"`
	Sig        string `json:"sig"`
	Seq        int64  `json:"seq"`
	NSig       string `json:"nsig"`
}

// Signed returns the part of m its author signed.
func (m Message) Signed() Signed {
	return Signed{
		V: m.V, Channel: m.Channel, UID: m.UID, ClientTime: m.ClientTime,
		Nonce: m.Nonce, Kind: m.Kind, Reply: m.Reply, Body: m.Body,
	}
}

// Validate reports whether m is well formed, including the fields the
// node assigns. It doesn't check either signature.
func (m Message) Validate() error {
	if err := m.Signed().Validate(); err != nil {
		return err
	}

	switch {
	case m.MsgID == "" || len(m.MsgID) > MaxReply || !printable(m.MsgID) || containsSpace(m.MsgID) || m.MsgID[0] == ':':
		return invalid("msgid must be 1 to %d bytes, without spaces or a leading colon", MaxReply)
	case m.Account == "" || len(m.Account) > MaxAccount || !printable(m.Account) || containsSpace(m.Account):
		return invalid("account must be a GitHub login")
	case m.Time <= 0:
		return invalid("time must be positive")
	case m.Seq <= 0:
		return invalid("seq must be positive")
	}

	return nil
}

// NodeCanonical returns the bytes the home node signs: the intent
// "mesg.node", then msgid, seq, time, account, the author's canonical
// bytes and the author's SSHSIG blob, in SSH wire encoding. Covering the
// author's bytes and signature means the node vouches for exactly what the
// author signed, and that it accepted that key for that uid.
func (m Message) NodeCanonical() ([]byte, error) {
	sig, err := base64.StdEncoding.DecodeString(m.Sig)
	if err != nil {
		return nil, fmt.Errorf("%w: sig isn't base64", ErrSignature)
	}
	author := m.Signed().Canonical()

	b := make([]byte, 0, 64+len(m.MsgID)+len(m.Account)+len(author)+len(sig))
	b = appendString(b, nodeIntent)
	b = appendString(b, m.MsgID)
	b = binary.BigEndian.AppendUint64(b, uint64(m.Seq))
	b = binary.BigEndian.AppendUint64(b, uint64(m.Time))
	b = appendString(b, m.Account)
	b = appendString(b, string(author))
	b = appendString(b, string(sig))

	return b, nil
}

// NodeSign returns the home node's signature over m, in the same wire form
// as an author signature. The node calls it after Guard.Accept passes and
// it has assigned msgid, account, time and seq.
func NodeSign(m Message, signer ssh.Signer) (string, error) {
	if err := m.Validate(); err != nil {
		return "", err
	}
	if !allowedKeys[signer.PublicKey().Type()] {
		return "", fmt.Errorf("%w: %s", ErrKeyType, signer.PublicKey().Type())
	}
	payload, err := m.NodeCanonical()
	if err != nil {
		return "", err
	}

	sig, err := sshsig.Sign(bytes.NewReader(payload), signer, sshsig.HashSHA512, NodeNamespace)
	if err != nil {
		return "", err
	}

	return base64.StdEncoding.EncodeToString(sig.Marshal()), nil
}

// Verify checks m's author signature and its node signature against
// node, the home node's public key, and returns the author's key. It
// doesn't check that the author key belongs to m.UID: only the home node
// knows that, and a good nsig is its word that it did.
func (m Message) Verify(node ssh.PublicKey) (ssh.PublicKey, error) {
	if err := m.Validate(); err != nil {
		return nil, err
	}
	author, err := verify(m.Signed(), m.Sig)
	if err != nil {
		return nil, fmt.Errorf("sig: %w", err)
	}
	payload, err := m.NodeCanonical()
	if err != nil {
		return nil, err
	}
	signer, err := verifySSHSIG(payload, m.NSig, NodeNamespace)
	if err != nil {
		return nil, fmt.Errorf("nsig: %w", err)
	}
	if !bytes.Equal(signer.Marshal(), node.Marshal()) {
		return nil, fmt.Errorf("nsig: %w: signed by %s, not the home node", ErrSignature, ssh.FingerprintSHA256(signer))
	}

	return author, nil
}
