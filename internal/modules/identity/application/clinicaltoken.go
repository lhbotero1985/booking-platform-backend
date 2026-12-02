package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

// Booka Clínica (ADR-0034) is a separate backend. It trusts this one for identity: a member of a
// business asks for a short-lived token scoped to that business and presents it to the clinical
// API, which verifies the signature with the public key of GET /.well-known/jwks.json.

// ClinicalTokenAudience is the "aud" of every clinical token.
const ClinicalTokenAudience = "booka-clinical"

// DefaultClinicalTokenTTL applies when Deps does not set one.
const DefaultClinicalTokenTTL = 5 * time.Minute

// AuditClinicalTokenIssued is recorded for every token handed out (and its denials).
const AuditClinicalTokenIssued = "clinical.token_issued"

// ErrClinicalTokensDisabled means no signing key is configured (the endpoint answers 404).
var ErrClinicalTokensDisabled = errors.New("identity: clinical tokens are not configured")

// ClinicalClaims are the facts a clinical token asserts.
type ClinicalClaims struct {
	TokenID    uuid.UUID // jti, for the audit trail of both backends
	UserID     uuid.UUID // sub
	SessionID  uuid.UUID // session the token was issued from
	BusinessID uuid.UUID // the only business the token is valid for
	Role       contract.Role
	IssuedAt   time.Time
	ExpiresAt  time.Time
}

// ClinicalTokenSigner signs clinical claims (Ed25519 JWT, infrastructure/clinicaltoken).
type ClinicalTokenSigner interface {
	Sign(c ClinicalClaims) (string, error)
}

// ClinicalToken is the signed token and when it stops being valid. Token is a credential: never
// log it.
type ClinicalToken struct {
	Token     string
	ExpiresAt time.Time
}

// SetClinicalSigner enables clinical tokens (cmd/api). ttl <= 0 uses DefaultClinicalTokenTTL.
func (s *Service) SetClinicalSigner(signer ClinicalTokenSigner, ttl time.Duration) {
	if ttl <= 0 {
		ttl = DefaultClinicalTokenTTL
	}
	s.clinicalSigner, s.clinicalTTL = signer, ttl
}

// IssueClinicalToken returns a token for the caller's active membership in businessID.
//
// Only real memberships count (OWNER or PROFESSIONAL): PLATFORM_ADMIN gets no implicit role here,
// because the platform administrator must not read clinical records (ADR-0034). Without a
// membership the business "does not exist" for the caller (ErrNotFound), as everywhere else.
// Roles are read from the database on every call, so a revoked member gets no new token; a token
// already issued lives at most the TTL.
func (s *Service) IssueClinicalToken(ctx context.Context, p contract.Principal, businessID uuid.UUID) (ClinicalToken, error) {
	if s.clinicalSigner == nil {
		return ClinicalToken{}, ErrClinicalTokensDisabled
	}
	if p.UserID == uuid.Nil {
		return ClinicalToken{}, ErrUnauthenticated
	}
	ms, err := s.activeMemberships(ctx, p.UserID)
	if err != nil {
		return ClinicalToken{}, err
	}
	role, err := contract.CheckBusinessRole(ms, businessID, contract.RolesStaff...)
	if err != nil {
		reason := reasonInsufficientRole
		if errors.Is(err, contract.ErrNotFound) {
			reason = reasonNoMembership
		}
		s.auditDetached(ctx, s.newAudit(ctx, AuditClinicalTokenIssued, OutcomeDenied).actor(p.UserID).business(businessID).
			meta("reason", reason))
		return ClinicalToken{}, err
	}
	now := s.clock.Now().UTC().Truncate(time.Second)
	c := ClinicalClaims{
		TokenID: uuid.Must(uuid.NewV7()), UserID: p.UserID, SessionID: p.SessionID, BusinessID: businessID,
		Role: role, IssuedAt: now, ExpiresAt: now.Add(s.clinicalTTL),
	}
	tok, err := s.clinicalSigner.Sign(c)
	if err != nil {
		return ClinicalToken{}, err
	}
	s.auditDetached(ctx, s.newAudit(ctx, AuditClinicalTokenIssued, OutcomeSuccess).actor(p.UserID).business(businessID).
		resource("clinical_token", c.TokenID).meta("role", string(role)))
	return ClinicalToken{Token: tok, ExpiresAt: c.ExpiresAt}, nil
}
