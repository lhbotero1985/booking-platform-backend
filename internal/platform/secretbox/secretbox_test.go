package secretbox_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/platform/secretbox"
)

func key(t *testing.T) []byte {
	t.Helper()
	k := make([]byte, secretbox.KeySize)
	if _, err := rand.Read(k); err != nil {
		t.Fatal(err)
	}
	return k
}

func TestSealAndOpen(t *testing.T) {
	k := key(t)
	b, err := secretbox.New(k)
	if err != nil {
		t.Fatal(err)
	}
	secret, owner := []byte("EAAtoken-of-a-business"), []byte("business-1")
	s1, err := b.Seal(secret, owner)
	if err != nil {
		t.Fatal(err)
	}
	s2, _ := b.Seal(secret, owner)
	if bytes.Equal(s1, s2) {
		t.Fatal("same ciphertext twice: the nonce must be random")
	}
	if bytes.Contains(s1, secret) {
		t.Fatal("plaintext visible in the ciphertext")
	}
	got, err := b.Open(s1, owner)
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("open: %q %v", got, err)
	}

	// Another owner, another key, a flipped bit or a short value: never opens, same error.
	other, _ := secretbox.New(key(t))
	flipped := bytes.Clone(s1)
	flipped[len(flipped)-1] ^= 1
	for name, try := range map[string]func() ([]byte, error){
		"other owner": func() ([]byte, error) { return b.Open(s1, []byte("business-2")) },
		"other key":   func() ([]byte, error) { return other.Open(s1, owner) },
		"flipped":     func() ([]byte, error) { return b.Open(flipped, owner) },
		"short":       func() ([]byte, error) { return b.Open(s1[:10], owner) },
		"empty":       func() ([]byte, error) { return b.Open(nil, owner) },
	} {
		if out, err := try(); !errors.Is(err, secretbox.ErrOpen) || out != nil {
			t.Errorf("%s: %q %v", name, out, err)
		}
	}
}

func TestParseKey(t *testing.T) {
	k := key(t)
	for _, s := range []string{base64.StdEncoding.EncodeToString(k), base64.RawURLEncoding.EncodeToString(k), " " + base64.URLEncoding.EncodeToString(k) + "\n"} {
		got, err := secretbox.ParseKey(s)
		if err != nil || !bytes.Equal(got, k) {
			t.Errorf("%q: %v", s, err)
		}
	}
	for _, s := range []string{"", "short", base64.StdEncoding.EncodeToString(k[:16]), base64.StdEncoding.EncodeToString(append(k, 1))} {
		if _, err := secretbox.ParseKey(s); !errors.Is(err, secretbox.ErrKey) {
			t.Errorf("%q accepted", s)
		}
	}
	if _, err := secretbox.New(k[:31]); !errors.Is(err, secretbox.ErrKey) {
		t.Error("31-byte key accepted")
	}
}
