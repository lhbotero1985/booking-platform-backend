// Package clinicaltoken signs the tokens of Booka Clínica (ADR-0034) as Ed25519 JWTs (alg EdDSA)
// and publishes the public key as a JWKS document.
package clinicaltoken

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
)

// Claims is the JWT payload. Business claims use short names (bid, role, sid, cst). A platform
// token (role PLATFORM_ADMIN, C3B.2) and a patient token (role PATIENT, clinical C6.1) have no
// bid nor cst.
type Claims struct {
	jwt.RegisteredClaims
	BusinessID string `json:"bid,omitempty"`
	Role       string `json:"role"`
	SessionID  string `json:"sid"`
	// ClinicalStatus is the status of Booka Clínica of the business: ACTIVE or READ_ONLY (C1.5).
	ClinicalStatus string `json:"cst,omitempty"`
	// CL4: the business's clinical kind (HEALTH, AESTHETIC), name and suggested profession, only
	// for a business of a clinical type.
	ClinicalKind        string `json:"ck,omitempty"`
	BusinessName        string `json:"bn,omitempty"`
	SuggestedProfession string `json:"cp,omitempty"`
	// CL5: the person's full name (business tokens), for the member the clinical backend creates.
	UserName string `json:"nm,omitempty"`
	// PC-C17 (patient tokens): the account's customer records in businesses with Booka Clinical.
	PatientCustomers []PatientCustomerClaim `json:"pcs,omitempty"`
}

// PatientCustomerClaim is a customer record of a business (PC-C17).
type PatientCustomerClaim struct {
	BusinessID string `json:"bid"`
	CustomerID string `json:"cus"`
}

var keyID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// Signer implements application.ClinicalTokenSigner.
type Signer struct {
	key    ed25519.PrivateKey
	kid    string
	issuer string
	jwks   []byte
}

var _ application.ClinicalTokenSigner = (*Signer)(nil)

// New builds a signer from a 32-byte Ed25519 seed (the secret), its key ID (published in the JWKS
// and in each token header, so the key can be rotated) and the issuer (this API's public origin).
func New(seed []byte, kid, issuer string) (*Signer, error) {
	if len(seed) != ed25519.SeedSize {
		return nil, fmt.Errorf("clinicaltoken: seed must be %d bytes", ed25519.SeedSize)
	}
	if !keyID.MatchString(kid) {
		return nil, errors.New("clinicaltoken: invalid key ID")
	}
	if issuer == "" {
		return nil, errors.New("clinicaltoken: issuer is required")
	}
	key := ed25519.NewKeyFromSeed(seed)
	jwks, err := json.Marshal(map[string]any{"keys": []map[string]string{{
		"kty": "OKP", "crv": "Ed25519", "alg": "EdDSA", "use": "sig", "kid": kid,
		"x": base64.RawURLEncoding.EncodeToString(key.Public().(ed25519.PublicKey)),
	}}})
	if err != nil {
		return nil, err
	}
	return &Signer{key: key, kid: kid, issuer: issuer, jwks: jwks}, nil
}

// Ephemeral builds a signer with a random key, for development and tests only: tokens stop being
// valid when the process restarts.
func Ephemeral(issuer string) (*Signer, error) {
	seed := make([]byte, ed25519.SeedSize)
	if _, err := rand.Read(seed); err != nil {
		return nil, err
	}
	suffix := make([]byte, 6)
	if _, err := rand.Read(suffix); err != nil {
		return nil, err
	}
	return New(seed, "dev-"+base64.RawURLEncoding.EncodeToString(suffix), issuer)
}

// Sign implements application.ClinicalTokenSigner.
func (s *Signer) Sign(c application.ClinicalClaims) (string, error) {
	claims := Claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    s.issuer,
			Subject:   c.UserID.String(),
			Audience:  jwt.ClaimStrings{application.ClinicalTokenAudience},
			ExpiresAt: jwt.NewNumericDate(c.ExpiresAt),
			NotBefore: jwt.NewNumericDate(c.IssuedAt),
			IssuedAt:  jwt.NewNumericDate(c.IssuedAt),
			ID:        c.TokenID.String(),
		},
		Role:           string(c.Role),
		SessionID:      c.SessionID.String(),
		ClinicalStatus: c.ClinicalStatus,
		ClinicalKind:   c.ClinicalKind, BusinessName: c.BusinessName, SuggestedProfession: c.SuggestedProfession,
		UserName: c.UserName,
	}
	if c.BusinessID != uuid.Nil {
		claims.BusinessID = c.BusinessID.String()
	}
	for _, pc := range c.PatientCustomers {
		claims.PatientCustomers = append(claims.PatientCustomers, PatientCustomerClaim{BusinessID: pc.BusinessID.String(), CustomerID: pc.CustomerID.String()})
	}
	t := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	t.Header["kid"] = s.kid
	return t.SignedString(s.key)
}

// JWKS returns the public key set (GET /.well-known/jwks.json).
func (s *Signer) JWKS() []byte { return s.jwks }

// KeyID returns the key ID.
func (s *Signer) KeyID() string { return s.kid }

// PassClaims are the claims of a clinical pass (CL6): the appointment and its customer.
type PassClaims struct {
	jwt.RegisteredClaims
	BusinessID    string `json:"bid"`
	AppointmentID string `json:"apt"`
	CustomerID    string `json:"cus"`
	CustomerName  string `json:"cn"`
	CustomerPhone string `json:"cph"`
	CustomerEmail string `json:"cem,omitempty"`
	Start         string `json:"st"`
}

var _ application.ClinicalPassSigner = (*Signer)(nil)

// SignPass signs a clinical pass with the same key as the tokens and the pass's own audience.
func (s *Signer) SignPass(c application.ClinicalPassClaims) (string, error) {
	a := c.Appointment
	claims := PassClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: s.issuer, Subject: c.UserID.String(), Audience: jwt.ClaimStrings{application.ClinicalPassAudience},
			ExpiresAt: jwt.NewNumericDate(c.ExpiresAt), NotBefore: jwt.NewNumericDate(c.IssuedAt), IssuedAt: jwt.NewNumericDate(c.IssuedAt),
			ID: c.TokenID.String(),
		},
		BusinessID: a.BusinessID.String(), AppointmentID: a.ID.String(), CustomerID: a.CustomerID.String(),
		CustomerName: a.CustomerName, CustomerPhone: a.CustomerPhone, CustomerEmail: a.CustomerEmail, Start: a.Start.UTC().Format(time.RFC3339),
	}
	t := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	t.Header["kid"] = s.kid
	return t.SignedString(s.key)
}
