package application_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
)

// purger records what the anonymization was asked to do.
type purger struct {
	businesses []uuid.UUID
	accounts   []uuid.UUID
	audits     []string
}

func (p *purger) PurgeOwnedBusiness(_ context.Context, id uuid.UUID) error {
	p.businesses = append(p.businesses, id)
	return nil
}

func (p *purger) PurgeAccount(_ context.Context, id uuid.UUID, _, _ time.Time, e application.AuditEntry) error {
	p.accounts, p.audits = append(p.accounts, id), append(p.audits, e.Action)
	return nil
}

// TestRequestDeletion (ADR-0029, T3): the deletion closes the account like the pause, the sign-in
// says ACCOUNT_DELETION_PENDING, it comes back within 30 days and only after them the job
// anonymizes it, with the businesses it owned alone.
func TestRequestDeletion(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	e.verifiedUser(t, "ana@example.com")
	e.verifiedUser(t, "bob@example.com")
	ana, bob := e.store.User("ana@example.com").ID(), e.store.User("bob@example.com").ID()
	solo := uuid.Must(uuid.NewV7())
	e.store.GrantMembership(ana, solo, contract.RoleOwner)
	fx, pg := &effects{}, &purger{}
	e.svc.SetDeactivationEffects(fx)
	e.svc.SetAccountPurger(pg)
	p := contract.Principal{UserID: ana}

	var verr *application.ValidationError
	if err := e.svc.RequestDeletion(ctx, p, "no es la clave"); !errors.As(err, &verr) {
		t.Fatalf("wrong password: %v", err)
	}
	if err := e.svc.RequestDeletion(ctx, p, goodPassword); err != nil {
		t.Fatal(err)
	}
	if e.store.User("ana@example.com").Status() != domain.UserPendingDeletion || len(fx.users) != 1 || fx.sole[0][0] != solo {
		t.Fatalf("status %s, effects %v %v", e.store.User("ana@example.com").Status(), fx.users, fx.sole)
	}
	if !slices.Contains(e.store.Notices, application.NoticeDeletionRequested+":"+ana.String()) {
		t.Errorf("notices = %v", e.store.Notices)
	}
	if _, err := e.login("ana@example.com", goodPassword, "MOBILE"); !errors.Is(err, application.ErrAccountDeletionPending) {
		t.Errorf("login: %v", err)
	}

	// The email says when.
	before := len(e.mailer.Sent)
	if err := e.svc.SendAccountNotice(ctx, ana, application.NoticeDeletionRequested); err != nil {
		t.Fatal(err)
	}
	if sent := e.mailer.Sent[before:]; len(sent) != 1 || !strings.Contains(sent[0].Body, "19 de diciembre de 2026") || !strings.Contains(sent[0].Body, "Reactivar mi cuenta") {
		t.Errorf("deletion email = %+v", sent)
	}

	// Within the 30 days nothing is deleted.
	if err := e.svc.PurgeDueAccounts(ctx); err != nil || len(pg.accounts) != 0 {
		t.Fatalf("before the 30 days: %v %v", err, pg.accounts)
	}
	// Bob also asks, and comes back: he is never deleted.
	if err := e.svc.RequestDeletion(ctx, contract.Principal{UserID: bob}, goodPassword); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Reactivate(ctx, application.LoginInput{Email: "bob@example.com", Password: goodPassword, ClientType: "MOBILE"}); err != nil {
		t.Fatal(err)
	}
	if e.store.User("bob@example.com").Status() != domain.UserActive {
		t.Fatal("bob did not come back")
	}

	e.clock.Advance(application.DeletionGrace + time.Minute)
	if err := e.svc.PurgeDueAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	if len(pg.accounts) != 1 || pg.accounts[0] != ana || len(pg.businesses) != 1 || pg.businesses[0] != solo || pg.audits[0] != application.AuditAccountDeleted {
		t.Errorf("purged accounts %v, businesses %v, audits %v", pg.accounts, pg.businesses, pg.audits)
	}
	// The email of a request that came back meanwhile is not sent.
	before = len(e.mailer.Sent)
	if err := e.svc.SendAccountNotice(ctx, bob, application.NoticeDeletionRequested); err != nil || len(e.mailer.Sent) != before {
		t.Errorf("email to an account that came back: %v", err)
	}
}

// TestInactiveAccounts (ADR-0029, T4, decision F): an account deactivated for 24 months is warned
// and starts its 30 days; it may still come back; after them it is anonymized.
func TestInactiveAccounts(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	e.verifiedUser(t, "ana@example.com")
	ana := e.store.User("ana@example.com").ID()
	pg := &purger{}
	e.svc.SetDeactivationEffects(&effects{})
	e.svc.SetAccountPurger(pg)
	if err := e.svc.DeactivateAccount(ctx, contract.Principal{UserID: ana}, goodPassword); err != nil {
		t.Fatal(err)
	}
	e.clock.Advance(application.InactivityLimit - time.Hour)
	if err := e.svc.PurgeDueAccounts(ctx); err != nil || e.store.User("ana@example.com").Status() != domain.UserDeactivated {
		t.Fatalf("before the 24 months: %v %s", err, e.store.User("ana@example.com").Status())
	}
	e.clock.Advance(2 * time.Hour)
	if err := e.svc.PurgeDueAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	if e.store.User("ana@example.com").Status() != domain.UserPendingDeletion || len(pg.accounts) != 0 {
		t.Fatalf("after the 24 months: %s, purged %v", e.store.User("ana@example.com").Status(), pg.accounts)
	}
	if !slices.Contains(e.store.Notices, application.NoticeInactivityDeletion+":"+ana.String()) {
		t.Errorf("notices = %v", e.store.Notices)
	}
	if got := e.store.LastAudit(); got.Action != application.AuditAccountDeletionScheduled {
		t.Errorf("last audit = %s", got.Action)
	}
	before := len(e.mailer.Sent)
	if err := e.svc.SendAccountNotice(ctx, ana, application.NoticeInactivityDeletion); err != nil {
		t.Fatal(err)
	}
	if sent := e.mailer.Sent[before:]; len(sent) != 1 || !strings.Contains(sent[0].Body, "dos años") || !strings.Contains(sent[0].Body, "Reactivar mi cuenta") {
		t.Errorf("warning email = %+v", sent)
	}
	// A login says the deletion is pending; after the 30 days it is anonymized.
	if _, err := e.login("ana@example.com", goodPassword, "MOBILE"); !errors.Is(err, application.ErrAccountDeletionPending) {
		t.Errorf("login: %v", err)
	}
	e.clock.Advance(application.DeletionGrace + time.Minute)
	if err := e.svc.PurgeDueAccounts(ctx); err != nil || len(pg.accounts) != 1 || pg.accounts[0] != ana {
		t.Errorf("after the 30 days: %v %v", err, pg.accounts)
	}
}
