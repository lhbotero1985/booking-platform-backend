package application_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
)

// passSigner signs tokens and passes.
type passSigner struct {
	recordingSigner
	passes []application.ClinicalPassClaims
}

func (s *passSigner) SignPass(c application.ClinicalPassClaims) (string, error) {
	s.passes = append(s.passes, c)
	return "pass", nil
}

// appointments answers for the appointments the scheduling module would let the caller see.
type appointments map[uuid.UUID]contract.ClinicalAppointment

func (a appointments) ClinicalAppointment(_ context.Context, _ contract.Principal, businessID, id uuid.UUID) (contract.ClinicalAppointment, error) {
	if x, ok := a[id]; ok && x.BusinessID == businessID {
		return x, nil
	}
	return contract.ClinicalAppointment{}, authz.ErrNotFound
}

// TestIssueClinicalPass (CL6): a signed pass for an appointment the caller may see, only while
// Booka Clínica is ACTIVE; audited.
func TestIssueClinicalPass(t *testing.T) {
	ctx := context.Background()
	svc, store, _, prods := newClinicalService(t)
	p := contract.Principal{UserID: uuid.New(), SessionID: uuid.New()}
	biz, apt := uuid.New(), uuid.New()
	if _, err := svc.IssueClinicalPass(ctx, p, biz, apt); !errors.Is(err, application.ErrClinicalTokensDisabled) {
		t.Fatalf("without the appointments = %v", err)
	}
	signer := &passSigner{}
	svc.SetClinicalSigner(signer, 0)
	svc.SetClinicalAppointments(appointments{apt: {ID: apt, BusinessID: biz, CustomerID: uuid.New(), CustomerName: "Marta", CustomerPhone: "+573115550404"}})

	if _, err := svc.IssueClinicalPass(ctx, p, biz, uuid.New()); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("an appointment it cannot see = %v", err)
	}
	if _, err := svc.IssueClinicalPass(ctx, p, biz, apt); !errors.Is(err, application.ErrClinicalNotContracted) {
		t.Errorf("without Booka Clínica = %v", err)
	}
	prods[biz] = "READ_ONLY"
	if _, err := svc.IssueClinicalPass(ctx, p, biz, apt); !errors.Is(err, application.ErrClinicalReadOnly) {
		t.Errorf("read-only = %v", err)
	}
	prods[biz] = "ACTIVE"
	tok, err := svc.IssueClinicalPass(ctx, p, biz, apt)
	if err != nil || tok.Token != "pass" || len(signer.passes) != 1 {
		t.Fatalf("pass = %+v, %v", tok, err)
	}
	c := signer.passes[0]
	if c.UserID != p.UserID || c.Appointment.ID != apt || c.Appointment.CustomerName != "Marta" || c.TokenID == uuid.Nil ||
		c.ExpiresAt.Sub(c.IssuedAt) != application.DefaultClinicalTokenTTL {
		t.Errorf("claims = %+v", c)
	}
	if !slices.Contains(store.AuditActions(), "clinical.pass_issued:SUCCESS") {
		t.Errorf("audit = %v", store.AuditActions())
	}
}
