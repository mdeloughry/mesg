package protocol

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/hiddeco/sshsig"
	"golang.org/x/crypto/ssh"
)

// MaxSignature is the longest encoded signature accepted, in bytes. An
// Ed25519 or P-256 SSHSIG is well under half of it.
const MaxSignature = 1024

var (
	// ErrSignature means the signature is malformed or doesn't match.
	ErrSignature = errors.New("bad signature")
	// ErrKeyType means the key isn't Ed25519 or ECDSA P-256.
	ErrKeyType = errors.New("unsupported key type")
)

// allowedKeys are the key types mesg accepts: Ed25519 everywhere, and
// P-256 as a fallback for browsers or hardware without Ed25519.
var allowedKeys = map[string]bool{
	ssh.KeyAlgoED25519:  true,
	ssh.KeyAlgoECDSA256: true,
}

// Sign signs m with signer and returns the signature in mesg's wire form:
// the standard base64 of the SSHSIG blob (the body of the PEM block that
// ssh-keygen -Y sign writes). Browsers have their own signer; this one is
// for the terminal, CI and tests.
func Sign(m Signed, signer ssh.Signer) (string, error) {
	if err := m.Validate(); err != nil {
		return "", err
	}
	if !allowedKeys[signer.PublicKey().Type()] {
		return "", fmt.Errorf("%w: %s", ErrKeyType, signer.PublicKey().Type())
	}

	sig, err := sshsig.Sign(bytes.NewReader(m.Canonical()), signer, sshsig.HashSHA512, Namespace)
	if err != nil {
		return "", err
	}

	return base64.StdEncoding.EncodeToString(sig.Marshal()), nil
}

// verify checks that sig is a valid sha512 SSHSIG over m's canonical bytes
// in mesg's namespace, made with an allowed key type, and returns that key.
// It doesn't check that the key belongs to m.UID: Guard.Accept does.
func verify(m Signed, sig string) (ssh.PublicKey, error) {
	return verifySSHSIG(m.Canonical(), sig, Namespace)
}

// verifySSHSIG checks that sig is a valid sha512 SSHSIG over payload in
// namespace, made with an allowed key type, and returns that key.
func verifySSHSIG(payload []byte, sig, namespace string) (ssh.PublicKey, error) {
	if len(sig) > MaxSignature {
		return nil, fmt.Errorf("%w: too long", ErrSignature)
	}
	blob, err := base64.StdEncoding.DecodeString(sig)
	if err != nil {
		return nil, fmt.Errorf("%w: not base64", ErrSignature)
	}
	parsed, err := sshsig.ParseSignature(blob)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSignature, err)
	}

	key := parsed.PublicKey
	if !allowedKeys[key.Type()] {
		return nil, fmt.Errorf("%w: %s", ErrKeyType, key.Type())
	}
	// Our namespaces are constants, never empty: sshsig.Verify would
	// accept an empty one.
	err = sshsig.Verify(bytes.NewReader(payload), parsed, key, sshsig.HashSHA512, namespace)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSignature, err)
	}

	return key, nil
}

// FromArmored converts the PEM output of ssh-keygen -Y sign into mesg's
// wire form.
func FromArmored(armored []byte) (string, error) {
	sig, err := sshsig.Unarmor(armored)
	if err != nil {
		return "", fmt.Errorf("%w: %w", ErrSignature, err)
	}

	return base64.StdEncoding.EncodeToString(sig.Marshal()), nil
}
