// Package secret encrypts tenant credentials, such as AI provider API keys,
// before they are stored. Plain values never leave the server.
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"strings"
)

// ErrUnavailable means no usable encryption key is configured.
var ErrUnavailable = errors.New("chiave di cifratura del server non configurata (ITSM_ENCRYPTION_KEY, almeno 32 caratteri)")

// ErrUndecryptable means a stored value cannot be opened with the current key.
var ErrUndecryptable = errors.New("credenziale non leggibile con la chiave di cifratura attuale: inseriscila di nuovo")

// Box seals values with AES-256-GCM. The key is derived from the operator's
// secret, so rotating ITSM_ENCRYPTION_KEY makes stored values unreadable:
// back it up together with the database.
type Box struct{ aead cipher.AEAD }

// New returns a Box, or ErrUnavailable when the secret is shorter than 32 characters.
func New(key string) (*Box, error) {
	if len(key) < 32 {
		return nil, ErrUnavailable
	}
	sum := sha256.Sum256([]byte("itsm-secret-box:" + key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal encrypts value. scope (for example the tenant id) is authenticated,
// so a ciphertext copied to another tenant does not open.
func (b *Box) Seal(value, scope string) (string, error) {
	if b == nil {
		return "", ErrUnavailable
	}
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	out := b.aead.Seal(nonce, nonce, []byte(value), []byte(scope))
	return "v1." + base64.RawStdEncoding.EncodeToString(out), nil
}

// Open decrypts a value produced by Seal with the same scope.
func (b *Box) Open(token, scope string) (string, error) {
	if b == nil {
		return "", ErrUnavailable
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(token, "v1."))
	n := b.aead.NonceSize()
	if err != nil || len(raw) < n {
		return "", ErrUndecryptable
	}
	plain, err := b.aead.Open(nil, raw[:n], raw[n:], []byte(scope))
	if err != nil {
		return "", ErrUndecryptable
	}
	return string(plain), nil
}

// Hint shows only the last four characters, for display.
func Hint(value string) string {
	if len(value) < 8 {
		return "…"
	}
	return "…" + value[len(value)-4:]
}
