// Package protocol is mesg's message format, version 1: the canonical bytes
// an author signs, and the checks every surface runs before accepting a
// message. It has no framework imports, so Laravel Go upgrades never touch it.
package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unicode"
	"unicode/utf8"
)

const (
	// Version is the message format version.
	Version = 1
	// Namespace is the SSHSIG namespace of every author signature.
	Namespace = "mesg-v1"
	// NonceSize is the length of a message's nonce, in bytes.
	NonceSize = 16
	// MaxBody is the largest body, in bytes.
	MaxBody = 4096
	// MaxChannel is the longest channel name, in bytes.
	MaxChannel = 200
	// MaxReply is the longest msgid a message may reply to, in bytes.
	MaxReply = 128

	// intent leads the canonical bytes, so a signature over a message can
	// never be passed off as a signature over some other kind of payload
	// that shares the namespace.
	intent = "mesg.msg"
)

// Kind is what a message does.
type Kind string

const (
	KindMsg    Kind = "msg"
	KindMe     Kind = "me"
	KindTopic  Kind = "topic"
	KindPin    Kind = "pin"
	KindRedact Kind = "redact"
	KindReact  Kind = "react"
)

// Signed is the part of a message its author signs. The home node adds
// msgid, time, seq and nsig afterwards. The account (GitHub login) isn't
// signed because logins can be renamed: UID is the identity.
type Signed struct {
	V          int
	Channel    string
	UID        int64
	ClientTime int64 // Unix milliseconds, from the author's clock
	Nonce      []byte
	Kind       Kind
	Reply      string // msgid this message answers or acts on, or ""
	Body       string
}

// ErrInvalid wraps every reason a message is malformed.
var ErrInvalid = errors.New("invalid message")

// Validate reports whether m is well formed. It doesn't check the
// signature, the clock or the nonce: Guard.Accept does those too.
func (m Signed) Validate() error {
	switch {
	case m.V != Version:
		return invalid("unsupported version %d", m.V)
	case m.Channel == "" || len(m.Channel) > MaxChannel:
		return invalid("channel must be 1 to %d bytes", MaxChannel)
	case !printable(m.Channel) || containsSpace(m.Channel):
		return invalid("channel has spaces or control characters")
	case m.UID <= 0:
		return invalid("uid must be positive")
	case m.ClientTime <= 0:
		return invalid("client_time must be positive")
	case len(m.Nonce) != NonceSize:
		return invalid("nonce must be %d bytes", NonceSize)
	case len(m.Reply) > MaxReply || !printable(m.Reply) || containsSpace(m.Reply):
		return invalid("reply must be a msgid")
	case len(m.Body) > MaxBody:
		return invalid("body is over %d bytes", MaxBody)
	case !utf8.ValidString(m.Body):
		return invalid("body isn't valid UTF-8")
	}

	switch m.Kind {
	case KindMsg, KindMe:
		if m.Body == "" {
			return invalid("%s needs a body", m.Kind)
		}
	case KindTopic:
		if m.Reply != "" {
			return invalid("topic can't reply")
		}
	case KindPin, KindRedact:
		if m.Reply == "" {
			return invalid("%s needs a reply msgid", m.Kind)
		}
	case KindReact:
		if m.Reply == "" || m.Body == "" {
			return invalid("react needs a reply msgid and a body")
		}
	default:
		return invalid("unknown kind %q", m.Kind)
	}

	return nil
}

// Canonical returns the bytes an author signs: each field in a fixed
// order, using SSH's wire encoding (a string is a big-endian uint32 length
// followed by its bytes; integers are big-endian). It never depends on
// JSON or IRC formatting, so every transport signs the same bytes.
func (m Signed) Canonical() []byte {
	b := make([]byte, 0, 96+len(m.Channel)+len(m.Reply)+len(m.Body))
	b = appendString(b, intent)
	b = binary.BigEndian.AppendUint32(b, uint32(m.V))
	b = appendString(b, m.Channel)
	b = binary.BigEndian.AppendUint64(b, uint64(m.UID))
	b = binary.BigEndian.AppendUint64(b, uint64(m.ClientTime))
	b = appendString(b, string(m.Nonce))
	b = appendString(b, string(m.Kind))
	b = appendString(b, m.Reply)
	b = appendString(b, m.Body)

	return b
}

func appendString(b []byte, s string) []byte {
	b = binary.BigEndian.AppendUint32(b, uint32(len(s)))
	return append(b, s...)
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

func printable(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}

	return true
}

func containsSpace(s string) bool {
	for _, r := range s {
		if unicode.IsSpace(r) {
			return true
		}
	}

	return false
}
