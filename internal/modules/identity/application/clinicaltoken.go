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

// ErrClinicalNotContracted means the business never had Booka Clínica (C1.5): no token.
var ErrClinicalNotContracted = errors.New("identity: the business does not have Booka Clínica")

// ClinicalProducts reads the status of Booka Clínica of a business (the subscriptions module,
// plugged by the composition root): "ACTIVE" or "READ_ONLY"; ok false when it never had it.
type ClinicalProducts interface {
	ClinicalStatus(ctx context.Context, businessID uuid.UUID) (status string, ok bool, err error)
}

// ClinicalBusinesses tells what Booka Clinical a business brings by its types (CL4, the
// businesses module): its name, kind (HEALTH, AESTHETIC; "" none) and suggested profession.
type ClinicalBusinesses interface {
	ClinicalBusiness(ctx context.Context, businessID uuid.UUID) (name, kind, profession string, err error)
}

// SetClinicalBusinesses plugs the businesses module (cmd/api): a business token of a clinical type
// carries its kind, name and suggested profession, so the clinical backend enrolls it by itself.
func (s *Service) SetClinicalBusinesses(b ClinicalBusinesses) { s.clinicalBusinesses = b }

// ClinicalClaims are the facts a clinical token asserts.
type ClinicalClaims struct {
	TokenID    uuid.UUID // jti, for the audit trail of both backends
	UserID     uuid.UUID // sub
	SessionID  uuid.UUID // session the token was issued from
	BusinessID uuid.UUID // the only business the token is valid for (uuid.Nil: a platform token)
	Role       contract.Role
	// ClinicalStatus is the status of Booka Clínica of the business when the token was issued:
	// ACTIVE, or READ_ONLY (the clinical backend refuses every change). C1.5.
	ClinicalStatus string
	// ClinicalKind, BusinessName and SuggestedProfession (CL4): only for a business of a clinical
	// type, so the clinical backend enrolls it by itself at its owner's first entry.
	ClinicalKind        string
	BusinessName        string
	SuggestedProfession string
	// UserName is the account's full name (CL5): the clinical backend names the member it creates
	// for the person at its first entry.
	UserName string
	// PatientCustomers (patient tokens, PC-C17): the account's customer records in businesses with
	// Booka Clinical, by its verified email, so the clinical backend shows the person their records
	// there without a code.
	PatientCustomers []PatientCustomer
	IssuedAt         time.Time
	ExpiresAt        time.Time
}

// PatientCustomer is a customer record of a business (PC-C17).
type PatientCustomer struct{ BusinessID, CustomerID uuid.UUID }

// PatientCustomers returns the customer records with this email in businesses with Booka Clinical
// (the composition root joins the scheduling and subscriptions modules).
type PatientCustomers func(ctx context.Context, email string) ([]PatientCustomer, error)

// SetPatientCustomers plugs the customer records of patient tokens (composition root, PC-C17).
func (s *Service) SetPatientCustomers(f PatientCustomers) { s.patientCustomers = f }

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

// SetClinicalProducts plugs the status of Booka Clínica (cmd/api). Without it no business has the
// product, so no token is issued.
func (s *Service) SetClinicalProducts(p ClinicalProducts) { s.clinicalProducts = p }

// IssueClinicalToken returns a token for the caller's active membership in businessID.
//
// Only real memberships count (OWNER or PROFESSIONAL): PLATFORM_ADMIN gets no implicit role here,
// because the platform administrator must not read clinical records (ADR-0034). Without a
// membership the business "does not exist" for the caller (ErrNotFound), as everywhere else.
// Roles are read from the database on every call, so a revoked member gets no new token; a token
// already issued lives at most the TTL. The business must have Booka Clínica, active or ended
// (ErrClinicalNotContracted otherwise); the token carries its status, so an ended product reaches
// the clinical backend within the TTL.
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
	status, contracted := "", false
	if s.clinicalProducts != nil {
		if status, contracted, err = s.clinicalProducts.ClinicalStatus(ctx, businessID); err != nil {
			return ClinicalToken{}, err
		}
	}
	if !contracted {
		s.auditDetached(ctx, s.newAudit(ctx, AuditClinicalTokenIssued, OutcomeDenied).actor(p.UserID).business(businessID).
			meta("reason", reasonClinicalNotContracted))
		return ClinicalToken{}, ErrClinicalNotContracted
	}
	now := s.clock.Now().UTC().Truncate(time.Second)
	c := ClinicalClaims{
		TokenID: uuid.Must(uuid.NewV7()), UserID: p.UserID, SessionID: p.SessionID, BusinessID: businessID,
		Role: role, ClinicalStatus: status, IssuedAt: now, ExpiresAt: now.Add(s.clinicalTTL),
	}
	if err := s.store.WithinTx(ctx, func(tx Tx) error {
		u, err := tx.UserByID(ctx, p.UserID)
		switch {
		case err == nil:
			c.UserName = u.FullName()
		case errors.Is(err, ErrNotFound): // no name: the clinical backend uses a generic one
			return nil
		}
		return err
	}); err != nil {
		return ClinicalToken{}, err
	}
	if s.clinicalBusinesses != nil {
		name, kind, profession, err := s.clinicalBusinesses.ClinicalBusiness(ctx, businessID)
		if err != nil {
			return ClinicalToken{}, err
		}
		if kind != "" {
			c.ClinicalKind, c.BusinessName, c.SuggestedProfession = kind, name, profession
		}
	}
	tok, err := s.clinicalSigner.Sign(c)
	if err != nil {
		return ClinicalToken{}, err
	}
	s.auditDetached(ctx, s.newAudit(ctx, AuditClinicalTokenIssued, OutcomeSuccess).actor(p.UserID).business(businessID).
		resource("clinical_token", c.TokenID).meta("role", string(role)).meta("clinical_status", status))
	return ClinicalToken{Token: tok, ExpiresAt: c.ExpiresAt}, nil
}

// ClinicalPlatformRole is the role of a platform clinical token (C3B.2): it carries no business,
// and the clinical backend accepts it only on platform routes (its predefined templates), never on
// patient data.
const ClinicalPlatformRole contract.Role = "PLATFORM_ADMIN"

// IssuePlatformClinicalToken returns a token for a PLATFORM_ADMIN to manage the clinical platform's
// predefined templates (C3B.2). It names no business, so it opens no clinical record; it is
// audited like the business tokens.
func (s *Service) IssuePlatformClinicalToken(ctx context.Context, p contract.Principal) (ClinicalToken, error) {
	if s.clinicalSigner == nil {
		return ClinicalToken{}, ErrClinicalTokensDisabled
	}
	if p.UserID == uuid.Nil {
		return ClinicalToken{}, ErrUnauthenticated
	}
	if err := contract.CheckPlatformAdmin(p); err != nil {
		s.auditDetached(ctx, s.newAudit(ctx, AuditClinicalTokenIssued, OutcomeDenied).actor(p.UserID).meta("reason", reasonInsufficientRole).
			meta("role", string(ClinicalPlatformRole)))
		return ClinicalToken{}, err
	}
	now := s.clock.Now().UTC().Truncate(time.Second)
	c := ClinicalClaims{
		TokenID: uuid.Must(uuid.NewV7()), UserID: p.UserID, SessionID: p.SessionID, Role: ClinicalPlatformRole,
		IssuedAt: now, ExpiresAt: now.Add(s.clinicalTTL),
	}
	tok, err := s.clinicalSigner.Sign(c)
	if err != nil {
		return ClinicalToken{}, err
	}
	s.auditDetached(ctx, s.newAudit(ctx, AuditClinicalTokenIssued, OutcomeSuccess).actor(p.UserID).
		resource("clinical_token", c.TokenID).meta("role", string(ClinicalPlatformRole)))
	return ClinicalToken{Token: tok, ExpiresAt: c.ExpiresAt}, nil
}

// ClinicalPatientRole is the role of a patient clinical token (C6.1 of the clinical repository): it
// names no business; Booka Clínica accepts it only on its patient portal routes, for the clinical
// records the patient linked with a code their provider gave them in person.
const ClinicalPatientRole contract.Role = "PATIENT"

// IssuePatientClinicalToken returns a patient token for any authenticated account (C6.1). It
// asserts only who the person is in Booka; which records they may see is decided by Booka Clínica
// (the links redeemed with a provider's code). Audited like the other clinical tokens.
func (s *Service) IssuePatientClinicalToken(ctx context.Context, p contract.Principal) (ClinicalToken, error) {
	if s.clinicalSigner == nil {
		return ClinicalToken{}, ErrClinicalTokensDisabled
	}
	if p.UserID == uuid.Nil {
		return ClinicalToken{}, ErrUnauthenticated
	}
	now := s.clock.Now().UTC().Truncate(time.Second)
	c := ClinicalClaims{
		TokenID: uuid.Must(uuid.NewV7()), UserID: p.UserID, SessionID: p.SessionID, Role: ClinicalPatientRole,
		IssuedAt: now, ExpiresAt: now.Add(s.clinicalTTL),
	}
	if s.patientCustomers != nil {
		// PC-C17: only a verified email proves whose records they are.
		var email string
		if err := s.store.WithinTx(ctx, func(tx Tx) error {
			u, err := tx.UserByID(ctx, p.UserID)
			if err != nil {
				return err
			}
			if u.EmailVerifiedAt() != nil {
				email = string(u.Email())
			}
			return nil
		}); err != nil {
			return ClinicalToken{}, err
		}
		if email != "" {
			cs, err := s.patientCustomers(ctx, email)
			if err != nil {
				return ClinicalToken{}, err
			}
			c.PatientCustomers = cs
		}
	}
	tok, err := s.clinicalSigner.Sign(c)
	if err != nil {
		return ClinicalToken{}, err
	}
	s.auditDetached(ctx, s.newAudit(ctx, AuditClinicalTokenIssued, OutcomeSuccess).actor(p.UserID).
		resource("clinical_token", c.TokenID).meta("role", string(ClinicalPatientRole)))
	return ClinicalToken{Token: tok, ExpiresAt: c.ExpiresAt}, nil
}

// reasonClinicalNotContracted: the business never had Booka Clínica.
const reasonClinicalNotContracted = "clinical_not_contracted"
