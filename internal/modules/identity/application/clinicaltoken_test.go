package application_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

type recordingSigner struct{ got []application.ClinicalClaims }

// products is the status of Booka Clínica per business (C1.5); absent: never had it.
type products map[uuid.UUID]string

func (p products) ClinicalStatus(_ context.Context, id uuid.UUID) (string, bool, error) {
	s, ok := p[id]
	return s, ok, nil
}

func (s *recordingSigner) Sign(c application.ClinicalClaims) (string, error) {
	s.got = append(s.got, c)
	return "signed", nil
}

func newClinicalService(t *testing.T) (*application.Service, *apptest.Store, *recordingSigner, products) {
	t.Helper()
	store := apptest.NewStore()
	svc := application.NewService(application.Deps{Store: store, Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{},
		Clock: clock.NewFixed(time.Date(2026, 11, 29, 12, 0, 0, 500, time.UTC))})
	signer := &recordingSigner{}
	svc.SetClinicalSigner(signer, 0)
	prods := products{}
	svc.SetClinicalProducts(prods)
	return svc, store, signer, prods
}

func TestIssueClinicalTokenForAMember(t *testing.T) {
	svc, store, signer, prods := newClinicalService(t)
	p := contract.Principal{UserID: uuid.New(), SessionID: uuid.New()}
	biz := uuid.New()
	store.GrantMembership(p.UserID, biz, contract.RoleProfessional)
	prods[biz] = "ACTIVE"

	tok, err := svc.IssueClinicalToken(context.Background(), p, biz)
	if err != nil || tok.Token != "signed" {
		t.Fatalf("token = %+v, %v", tok, err)
	}
	c := signer.got[0]
	want := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC) // whole seconds (JWT NumericDate)
	if c.UserID != p.UserID || c.SessionID != p.SessionID || c.BusinessID != biz || c.Role != contract.RoleProfessional || c.ClinicalStatus != "ACTIVE" ||
		!c.IssuedAt.Equal(want) || !c.ExpiresAt.Equal(want.Add(application.DefaultClinicalTokenTTL)) || c.TokenID == uuid.Nil {
		t.Fatalf("claims = %+v", c)
	}
	if !tok.ExpiresAt.Equal(c.ExpiresAt) {
		t.Errorf("expiresAt = %v", tok.ExpiresAt)
	}
	if !slices.Contains(store.AuditActions(), "clinical.token_issued:SUCCESS") {
		t.Errorf("audit = %v", store.AuditActions())
	}

	// An ended product still gives tokens, marked READ_ONLY (the records are only read).
	prods[biz] = "READ_ONLY"
	if _, err := svc.IssueClinicalToken(context.Background(), p, biz); err != nil || signer.got[1].ClinicalStatus != "READ_ONLY" {
		t.Fatalf("read-only = %v, %+v", err, signer.got)
	}
}

// TestIssueClinicalTokenNeedsTheProduct (C1.5): a member of a business that never had Booka
// Clínica gets no token, and the refusal is audited; without the products plugged no business
// has it.
func TestIssueClinicalTokenNeedsTheProduct(t *testing.T) {
	svc, store, signer, _ := newClinicalService(t)
	p := contract.Principal{UserID: uuid.New()}
	biz := uuid.New()
	store.GrantMembership(p.UserID, biz, contract.RoleOwner)
	if _, err := svc.IssueClinicalToken(context.Background(), p, biz); !errors.Is(err, application.ErrClinicalNotContracted) {
		t.Fatalf("not contracted = %v", err)
	}
	svc.SetClinicalProducts(nil)
	if _, err := svc.IssueClinicalToken(context.Background(), p, biz); !errors.Is(err, application.ErrClinicalNotContracted) {
		t.Fatalf("no products = %v", err)
	}
	if len(signer.got) != 0 || !slices.Contains(store.AuditActions(), "clinical.token_issued:DENIED") {
		t.Errorf("signed = %d, audit = %v", len(signer.got), store.AuditActions())
	}
}

func TestIssueClinicalTokenRefusals(t *testing.T) {
	svc, store, signer, prods := newClinicalService(t)
	ctx := context.Background()
	biz := uuid.New()
	prods[biz] = "ACTIVE"
	member := contract.Principal{UserID: uuid.New()}
	store.GrantMembership(member.UserID, biz, contract.RoleOwner)

	// Another business, and the platform administrator without a membership: not found.
	if _, err := svc.IssueClinicalToken(ctx, member, uuid.New()); !errors.Is(err, contract.ErrNotFound) {
		t.Errorf("other business: %v", err)
	}
	admin := contract.Principal{UserID: uuid.New(), IsPlatformAdmin: true}
	if _, err := svc.IssueClinicalToken(ctx, admin, biz); !errors.Is(err, contract.ErrNotFound) {
		t.Errorf("platform admin: %v", err)
	}
	if _, err := svc.IssueClinicalToken(ctx, contract.Principal{}, biz); !errors.Is(err, application.ErrUnauthenticated) {
		t.Errorf("anonymous: %v", err)
	}
	// A revoked member gets no new token.
	store.RevokeMembership(member.UserID, biz)
	if _, err := svc.IssueClinicalToken(ctx, member, biz); !errors.Is(err, contract.ErrNotFound) {
		t.Errorf("revoked: %v", err)
	}
	if len(signer.got) != 0 {
		t.Errorf("signed %d tokens, want 0", len(signer.got))
	}
	if !slices.Contains(store.AuditActions(), "clinical.token_issued:DENIED") {
		t.Errorf("audit = %v", store.AuditActions())
	}

	// Without a signer the feature is off.
	off := application.NewService(application.Deps{Store: store, Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}})
	if _, err := off.IssueClinicalToken(ctx, member, biz); !errors.Is(err, application.ErrClinicalTokensDisabled) {
		t.Errorf("disabled: %v", err)
	}
}

func TestIssuePlatformClinicalToken(t *testing.T) {
	svc, store, signer, _ := newClinicalService(t)
	admin := contract.Principal{UserID: uuid.New(), SessionID: uuid.New(), IsPlatformAdmin: true}
	tok, err := svc.IssuePlatformClinicalToken(context.Background(), admin)
	if err != nil || tok.Token != "signed" {
		t.Fatalf("token = %+v, %v", tok, err)
	}
	c := signer.got[0]
	if c.UserID != admin.UserID || c.SessionID != admin.SessionID || c.BusinessID != uuid.Nil || c.Role != application.ClinicalPlatformRole ||
		c.ClinicalStatus != "" || c.TokenID == uuid.Nil || !c.ExpiresAt.Equal(c.IssuedAt.Add(application.DefaultClinicalTokenTTL)) {
		t.Fatalf("claims = %+v", c)
	}
	// A member of a business (even an owner) is not a platform administrator.
	owner := contract.Principal{UserID: uuid.New(), SessionID: uuid.New()}
	store.GrantMembership(owner.UserID, uuid.New(), contract.RoleOwner)
	if _, err := svc.IssuePlatformClinicalToken(context.Background(), owner); !errors.Is(err, contract.ErrForbidden) {
		t.Errorf("owner = %v", err)
	}
	if _, err := svc.IssuePlatformClinicalToken(context.Background(), contract.Principal{IsPlatformAdmin: true}); !errors.Is(err, application.ErrUnauthenticated) {
		t.Errorf("anonymous = %v", err)
	}
	if len(signer.got) != 1 {
		t.Errorf("signed %d tokens", len(signer.got))
	}
}

func TestIssuePatientClinicalToken(t *testing.T) {
	svc, _, signer, _ := newClinicalService(t)
	customer := contract.Principal{UserID: uuid.New(), SessionID: uuid.New()}
	tok, err := svc.IssuePatientClinicalToken(context.Background(), customer)
	if err != nil || tok.Token != "signed" {
		t.Fatalf("token = %+v, %v", tok, err)
	}
	c := signer.got[0]
	if c.UserID != customer.UserID || c.SessionID != customer.SessionID || c.BusinessID != uuid.Nil || c.Role != application.ClinicalPatientRole ||
		c.ClinicalStatus != "" || c.TokenID == uuid.Nil || !c.ExpiresAt.Equal(c.IssuedAt.Add(application.DefaultClinicalTokenTTL)) {
		t.Fatalf("claims = %+v", c)
	}
	if _, err := svc.IssuePatientClinicalToken(context.Background(), contract.Principal{}); !errors.Is(err, application.ErrUnauthenticated) {
		t.Errorf("anonymous = %v", err)
	}
}
