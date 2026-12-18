// Package secretbox encrypts small secrets kept in the database (BOT7 M4, ADR-0041: the Meta
// token of each business) with AES-256-GCM. Each value is sealed with a random nonce and with
// additional data that names its owner (the business id), so a ciphertext copied to another row
// does not open. The key never leaves the process and the plaintext is never logged.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"strings"
)

// KeySize is the length of an AES-256 key.
const KeySize = 32

var (
	// ErrKey is returned when the key is not 32 bytes in base64.
	ErrKey = errors.New("secretbox: the key must be 32 bytes in base64")
	// ErrOpen is returned for a wrong key, a wrong owner or a damaged value (never says which).
	ErrOpen = errors.New("secretbox: cannot open the value")
)

// Box seals and opens values with one key.
type Box struct {
	aead cipher.AEAD
}

// ParseKey reads a key written in base64 (standard or URL alphabet, with or without padding).
func ParseKey(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
		if k, err := enc.DecodeString(s); err == nil && len(k) == KeySize {
			return k, nil
		}
	}
	return nil, ErrKey
}

// New builds a Box from a 32-byte key.
func New(key []byte) (*Box, error) {
	if len(key) != KeySize {
		return nil, ErrKey
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &Box{aead: aead}, nil
}

// Seal encrypts plaintext for owner: nonce || ciphertext.
func (b *Box) Seal(plaintext, owner []byte) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return b.aead.Seal(nonce, nonce, plaintext, owner), nil
}

// Open decrypts a value sealed for owner.
func (b *Box) Open(sealed, owner []byte) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(sealed) < n+b.aead.Overhead() {
		return nil, ErrOpen
	}
	out, err := b.aead.Open(nil, sealed[:n], sealed[n:], owner)
	if err != nil {
		return nil, ErrOpen
	}
	return out, nil
}
