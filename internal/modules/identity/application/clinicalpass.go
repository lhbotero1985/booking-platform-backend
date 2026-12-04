package application

// Clinical passes (CL6, ADR-0035): to attend an appointment in Booka Clinical, Booka signs a short
// pass that says which appointment and which customer it is, so the clinical backend creates or
// recognizes the patient without retyping and without calling Booka.

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

// ClinicalPassAudience is the audience of a clinical pass (not a token: it opens nothing).
const ClinicalPassAudience = "booka-clinical-pass"

// AuditClinicalPassIssued is recorded for every pass handed out.
const AuditClinicalPassIssued = "clinical.pass_issued"

// ErrClinicalReadOnly means the business's Booka Clínica is read-only: nothing new is attended.
var ErrClinicalReadOnly = errors.New("identity: Booka Clínica is read-only for the business")

// ClinicalAppointments reads an appointment for a pass (the scheduling module, plugged by the
// composition root): it authorizes the caller as for the appointment's detail.
type ClinicalAppointments interface {
	ClinicalAppointment(ctx context.Context, p contract.Principal, businessID, id uuid.UUID) (contract.ClinicalAppointment, error)
}

// SetClinicalAppointments enables the clinical passes (cmd/api).
func (s *Service) SetClinicalAppointments(a ClinicalAppointments) { s.clinicalAppointments = a }

// ClinicalPassClaims are the facts a pass asserts.
type ClinicalPassClaims struct {
	TokenID     uuid.UUID
	UserID      uuid.UUID // who asked for it
	Appointment contract.ClinicalAppointment
	IssuedAt    time.Time
	ExpiresAt   time.Time
}

// ClinicalPassSigner signs passes; the clinical token signer implements it (same key, another
// audience).
type ClinicalPassSigner interface {
	SignPass(c ClinicalPassClaims) (string, error)
}

// IssueClinicalPass signs a pass for an appointment of businessID the caller may see (the owner,
// reception, the assistant, or its professional). The business must have Booka Clínica ACTIVE
// (ErrClinicalNotContracted, ErrClinicalReadOnly). It lives as long as a clinical token. Audited.
func (s *Service) IssueClinicalPass(ctx context.Context, p contract.Principal, businessID, appointmentID uuid.UUID) (ClinicalToken, error) {
	signer, ok := s.clinicalSigner.(ClinicalPassSigner)
	if !ok || s.clinicalAppointments == nil {
		return ClinicalToken{}, ErrClinicalTokensDisabled
	}
	if p.UserID == uuid.Nil {
		return ClinicalToken{}, ErrUnauthenticated
	}
	a, err := s.clinicalAppointments.ClinicalAppointment(ctx, p, businessID, appointmentID)
	if err != nil {
		return ClinicalToken{}, err
	}
	status, contracted := "", false
	if s.clinicalProducts != nil {
		if status, contracted, err = s.clinicalProducts.ClinicalStatus(ctx, businessID); err != nil {
			return ClinicalToken{}, err
		}
	}
	switch {
	case !contracted:
		return ClinicalToken{}, ErrClinicalNotContracted
	case status != "ACTIVE":
		return ClinicalToken{}, ErrClinicalReadOnly
	}
	now := s.clock.Now().UTC().Truncate(time.Second)
	c := ClinicalPassClaims{TokenID: uuid.Must(uuid.NewV7()), UserID: p.UserID, Appointment: a, IssuedAt: now, ExpiresAt: now.Add(s.clinicalTTL)}
	tok, err := signer.SignPass(c)
	if err != nil {
		return ClinicalToken{}, err
	}
	s.auditDetached(ctx, s.newAudit(ctx, AuditClinicalPassIssued, OutcomeSuccess).actor(p.UserID).business(businessID).
		resource("appointment", a.ID).meta("pass", c.TokenID.String()))
	return ClinicalToken{Token: tok, ExpiresAt: c.ExpiresAt}, nil
}
