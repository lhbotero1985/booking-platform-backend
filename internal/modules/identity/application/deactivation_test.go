package application_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
)

// effects records what the other modules were asked to do (ADR-0029); Err makes them fail.
type effects struct {
	users []uuid.UUID
	sole  [][]uuid.UUID
	err   error
}

func (f *effects) AccountDeactivating(_ context.Context, userID uuid.UUID, sole []uuid.UUID) error {
	if f.err != nil {
		return f.err
	}
	f.users, f.sole = append(f.users, userID), append(f.sole, sole)
	return nil
}

// TestDeactivateAccount (ADR-0029, T2): with its password the account pauses itself; the other
// modules act first (a failure leaves it active); every session ends; signing in answers
// ACCOUNT_DEACTIVATED and Reactivate brings it back with a session.
func TestDeactivateAccount(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	e.verifiedUser(t, "ana@example.com")
	e.verifiedUser(t, "bob@example.com")
	ana, bob := e.store.User("ana@example.com").ID(), e.store.User("bob@example.com").ID()
	solo, shared, works := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	e.store.GrantMembership(ana, solo, contract.RoleOwner)
	e.store.GrantMembership(ana, shared, contract.RoleOwner)
	e.store.GrantMembership(bob, shared, contract.RoleOwner)
	e.store.GrantMembership(ana, works, contract.RoleProfessional)
	e.store.GrantMembership(bob, works, contract.RoleOwner)
	res, _ := e.login("ana@example.com", goodPassword, "MOBILE")
	other, _ := e.login("ana@example.com", goodPassword, "WEB")
	p, err := e.svc.Authenticate(ctx, res.Token.Reveal())
	if err != nil {
		t.Fatal(err)
	}

	var verr *application.ValidationError
	if err := e.svc.DeactivateAccount(ctx, p, "no es la clave"); !errors.As(err, &verr) || verr.Fields[0].Code != application.CodeInvalidPassword {
		t.Fatalf("wrong password: %v", err)
	}
	if err := e.svc.DeactivateAccount(ctx, p, ""); !errors.As(err, &verr) || verr.Fields[0].Code != application.CodeRequired {
		t.Fatalf("no password: %v", err)
	}
	// The other modules fail: the account stays active.
	fx := &effects{err: errors.New("scheduling down")}
	e.svc.SetDeactivationEffects(fx)
	if err := e.svc.DeactivateAccount(ctx, p, goodPassword); err == nil {
		t.Fatal("deactivated although the other modules failed")
	}
	if e.store.User("ana@example.com").Status() != domain.UserActive {
		t.Fatal("a failed deactivation closed the account")
	}

	fx.err = nil
	if err := e.svc.DeactivateAccount(ctx, p, goodPassword); err != nil {
		t.Fatal(err)
	}
	if len(fx.users) != 1 || fx.users[0] != ana || len(fx.sole[0]) != 1 || fx.sole[0][0] != solo {
		t.Errorf("effects = %v %v (want only the business where ana is the only OWNER)", fx.users, fx.sole)
	}
	if e.store.User("ana@example.com").Status() != domain.UserDeactivated {
		t.Fatal("not deactivated")
	}
	for _, tok := range []string{res.Token.Reveal(), other.Token.Reveal()} {
		if _, err := e.svc.Authenticate(ctx, tok); !errors.Is(err, application.ErrUnauthenticated) {
			t.Error("a session survived the deactivation")
		}
	}
	if !slices.Contains(e.store.Notices, application.NoticeAccountDeactivated+":"+ana.String()) {
		t.Errorf("notices = %v", e.store.Notices)
	}
	if got := e.store.LastAudit(); got.Action != application.AuditAccountDeactivated {
		t.Errorf("last audit = %s", got.Action)
	}

	// Signing in: the right password says it is deactivated; a wrong one stays generic.
	if _, err := e.login("ana@example.com", goodPassword, "MOBILE"); !errors.Is(err, application.ErrAccountDeactivated) {
		t.Errorf("login: %v", err)
	}
	if _, err := e.login("ana@example.com", "no es la clave 123", "MOBILE"); !errors.Is(err, application.ErrInvalidCredentials) {
		t.Errorf("login, wrong password: %v", err)
	}
	if _, err := e.svc.Reactivate(ctx, application.LoginInput{Email: "ana@example.com", Password: "no es la clave 123", ClientType: "MOBILE"}); !errors.Is(err, application.ErrInvalidCredentials) {
		t.Errorf("reactivate, wrong password: %v", err)
	}
	back, err := e.svc.Reactivate(ctx, application.LoginInput{Email: "ana@example.com", Password: goodPassword, ClientType: "MOBILE"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Authenticate(ctx, back.Token.Reveal()); err != nil || e.store.User("ana@example.com").Status() != domain.UserActive {
		t.Errorf("reactivated session: %v, status %s", err, e.store.User("ana@example.com").Status())
	}
	if _, err := e.login("ana@example.com", goodPassword, "MOBILE"); err != nil {
		t.Errorf("login after reactivating: %v", err)
	}
	// An active account just signs in through Reactivate.
	if _, err := e.svc.Reactivate(ctx, application.LoginInput{Email: "bob@example.com", Password: goodPassword, ClientType: "MOBILE"}); err != nil {
		t.Errorf("reactivate an active account: %v", err)
	}
	var reactivated bool
	for _, a := range e.store.AuditActions() {
		reactivated = reactivated || strings.HasPrefix(a, application.AuditAccountReactivated)
	}
	if !reactivated {
		t.Error("the reactivation was not audited")
	}
}

// TestAccountDeactivatedNotice: the email to the account and to the OWNERs of the businesses
// where it is a PROFESSIONAL.
func TestAccountDeactivatedNotice(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	e.verifiedUser(t, "ana@example.com")
	e.verifiedUser(t, "bob@example.com")
	ana, bob := e.store.User("ana@example.com").ID(), e.store.User("bob@example.com").ID()
	works := uuid.Must(uuid.NewV7())
	e.store.GrantMembership(ana, works, contract.RoleProfessional)
	e.store.GrantMembership(bob, works, contract.RoleOwner)
	before := len(e.mailer.Sent)
	if err := e.svc.SendAccountNotice(ctx, ana, application.NoticeAccountDeactivated); err != nil {
		t.Fatal(err)
	}
	sent := e.mailer.Sent[before:]
	if len(sent) != 2 || sent[0].To != "ana@example.com" || sent[1].To != "bob@example.com" ||
		!strings.Contains(sent[0].Body, "Reactivar mi cuenta") || !strings.Contains(sent[1].Body, "por reasignar") {
		t.Errorf("sent = %+v", sent)
	}
	if err := e.svc.SendAccountNotice(ctx, ana, "nope"); err == nil {
		t.Error("an unknown notice was accepted")
	}
	if err := e.svc.SendAccountNotice(ctx, uuid.Must(uuid.NewV7()), application.NoticeAccountDeactivated); err != nil {
		t.Errorf("unknown account: %v", err)
	}
}
