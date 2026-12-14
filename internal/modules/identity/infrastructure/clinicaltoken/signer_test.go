package clinicaltoken

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

func testSeed() []byte {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i + 1)
	}
	return seed
}

// publicKeyFromJWKS decodes the only key of the published document, as the clinical backend does.
func publicKeyFromJWKS(t *testing.T, doc []byte) (string, ed25519.PublicKey) {
	t.Helper()
	var set struct {
		Keys []map[string]string `json:"keys"`
	}
	if err := json.Unmarshal(doc, &set); err != nil || len(set.Keys) != 1 {
		t.Fatalf("jwks = %s, %v", doc, err)
	}
	k := set.Keys[0]
	if k["kty"] != "OKP" || k["crv"] != "Ed25519" || k["alg"] != "EdDSA" || k["use"] != "sig" {
		t.Fatalf("key = %v", k)
	}
	if _, ok := k["d"]; ok {
		t.Fatal("the JWKS must never contain the private key")
	}
	x, err := base64.RawURLEncoding.DecodeString(k["x"])
	if err != nil || len(x) != ed25519.PublicKeySize {
		t.Fatalf("x = %q, %v", k["x"], err)
	}
	return k["kid"], ed25519.PublicKey(x)
}

func TestSignVerifiesWithThePublishedKey(t *testing.T) {
	s, err := New(testSeed(), "k1", "https://api.example.test")
	if err != nil {
		t.Fatal(err)
	}
	kid, pub := publicKeyFromJWKS(t, s.JWKS())
	if kid != "k1" {
		t.Fatalf("kid = %q", kid)
	}
	now := time.Now().UTC().Truncate(time.Second)
	in := application.ClinicalClaims{
		TokenID: uuid.New(), UserID: uuid.New(), SessionID: uuid.New(), BusinessID: uuid.New(),
		Role: contract.RoleProfessional, IssuedAt: now, ExpiresAt: now.Add(5 * time.Minute),
	}
	raw, err := s.Sign(in)
	if err != nil {
		t.Fatal(err)
	}
	var got Claims
	tok, err := jwt.ParseWithClaims(raw, &got, func(tok *jwt.Token) (any, error) {
		if tok.Header["kid"] != kid {
			t.Errorf("header kid = %v", tok.Header["kid"])
		}
		return pub, nil
	}, jwt.WithValidMethods([]string{"EdDSA"}), jwt.WithAudience(application.ClinicalTokenAudience),
		jwt.WithIssuer("https://api.example.test"), jwt.WithExpirationRequired())
	if err != nil || !tok.Valid {
		t.Fatalf("parse: %v", err)
	}
	if got.Subject != in.UserID.String() || got.BusinessID != in.BusinessID.String() || got.Role != "PROFESSIONAL" ||
		got.SessionID != in.SessionID.String() || got.ID != in.TokenID.String() || !got.ExpiresAt.Equal(in.ExpiresAt) {
		t.Fatalf("claims = %+v", got)
	}
}

func TestTamperedTokenIsRejected(t *testing.T) {
	s, _ := New(testSeed(), "k1", "https://api.example.test")
	_, pub := publicKeyFromJWKS(t, s.JWKS())
	now := time.Now()
	raw, _ := s.Sign(application.ClinicalClaims{UserID: uuid.New(), BusinessID: uuid.New(), Role: contract.RoleProfessional,
		IssuedAt: now, ExpiresAt: now.Add(time.Minute)})
	parts := strings.Split(raw, ".")
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	forged := strings.Replace(string(payload), `"PROFESSIONAL"`, `"OWNER"`, 1)
	parts[1] = base64.RawURLEncoding.EncodeToString([]byte(forged))
	if _, err := jwt.Parse(strings.Join(parts, "."), func(*jwt.Token) (any, error) { return pub, nil },
		jwt.WithValidMethods([]string{"EdDSA"})); err == nil {
		t.Fatal("a forged role was accepted")
	}
}

func TestNewValidatesItsInput(t *testing.T) {
	if _, err := New([]byte("short"), "k1", "https://x"); err == nil {
		t.Error("short seed accepted")
	}
	if _, err := New(testSeed(), "bad kid!", "https://x"); err == nil {
		t.Error("invalid kid accepted")
	}
	if _, err := New(testSeed(), "k1", ""); err == nil {
		t.Error("empty issuer accepted")
	}
	a, err := Ephemeral("https://x")
	if err != nil || !strings.HasPrefix(a.KeyID(), "dev-") {
		t.Fatalf("ephemeral: %v %v", a, err)
	}
	b, _ := Ephemeral("https://x")
	if string(a.JWKS()) == string(b.JWKS()) {
		t.Error("two ephemeral signers share a key")
	}
}

// A platform token (C3B.2) carries no business and no product status.
func TestSignPlatformToken(t *testing.T) {
	s, err := New(testSeed(), "k1", "https://api.example.test")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	raw, err := s.Sign(application.ClinicalClaims{TokenID: uuid.New(), UserID: uuid.New(), SessionID: uuid.New(),
		Role: application.ClinicalPlatformRole, IssuedAt: now, ExpiresAt: now.Add(5 * time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	got := jwt.MapClaims{}
	if _, _, err := jwt.NewParser().ParseUnverified(raw, got); err != nil {
		t.Fatal(err)
	}
	if _, ok := got["bid"]; ok {
		t.Errorf("bid in a platform token: %v", got)
	}
	if _, ok := got["cst"]; ok {
		t.Errorf("cst in a platform token: %v", got)
	}
	if got["role"] != "PLATFORM_ADMIN" {
		t.Errorf("role = %v", got["role"])
	}
}
