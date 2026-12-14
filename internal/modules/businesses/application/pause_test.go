package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application/biztest"
	bizcontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// passwords is a fake identity.Passwords: "clave-correcta" is right; Throttle answers 429.
type passwords struct{ throttle bool }

func (f passwords) ConfirmPassword(_ context.Context, _ identity.Principal, pw string) error {
	switch {
	case f.throttle:
		return &identity.ThrottledError{RetryAfter: time.Minute}
	case pw != "clave-correcta":
		return identity.ErrWrongPassword
	}
	return nil
}

// canceler records the cancellations it was asked for.
type canceler struct {
	calls  []uuid.UUID
	actors []uuid.UUID
}

func (c *canceler) CancelFutureAppointments(_ context.Context, businessID, actor uuid.UUID) (int, error) {
	c.calls, c.actors = append(c.calls, businessID), append(c.actors, actor)
	return 2, nil
}

// TestBusinessPause (ADR-0029, T1): the OWNER pauses its business with its password; it leaves
// the directory, its staff cannot book, its appointments are canceled; it comes back while
// entitled; the administrator's suspension is not the owner's to undo.
func TestBusinessPause(t *testing.T) {
	ctx := context.Background()
	owner, barber := identity.Principal{UserID: uuid.Must(uuid.NewV7())}, identity.Principal{UserID: uuid.Must(uuid.NewV7())}
	admin := identity.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}
	store, ent := biztest.NewStore(), &biztest.Entitlements{IDs: map[uuid.UUID]bool{}}
	az := biztest.Authorizer{Memberships: map[uuid.UUID][]identity.Membership{}}
	svc := application.NewService(application.Deps{
		Store: store, Authz: az, Members: &biztest.Members{}, Owners: &biztest.Owners{}, Trials: &biztest.Trials{},
		Summaries: biztest.Summaries{}, Entitlements: ent, Places: biztest.Places{cali: caliCity},
		Clock: clock.NewFixed(time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)),
	})
	b, err := svc.CreateOwnBusiness(ctx, owner, validBusiness())
	if err != nil {
		t.Fatal(err)
	}
	id := b.ID()
	ent.IDs[id] = true
	az.Memberships[owner.UserID] = []identity.Membership{{BusinessID: id, Role: identity.RoleOwner}}
	az.Memberships[barber.UserID] = []identity.Membership{{BusinessID: id, Role: identity.RoleProfessional}}

	// Not plugged: refused, nothing changes.
	if _, err := svc.InactivateBusiness(ctx, owner, id, "clave-correcta"); !errors.Is(err, application.ErrPauseUnavailable) {
		t.Fatalf("without the pause plugged: %v", err)
	}
	c := &canceler{}
	svc.SetPause(passwords{}, c)

	// Who and which password.
	if _, err := svc.InactivateBusiness(ctx, barber, id, "clave-correcta"); !errors.Is(err, authz.ErrForbidden) {
		t.Errorf("professional: %v", err)
	}
	if _, err := svc.InactivateBusiness(ctx, identity.Principal{UserID: uuid.Must(uuid.NewV7())}, id, "clave-correcta"); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("stranger: %v", err)
	}
	if codes := fieldCodes(t, func() error { _, err := svc.InactivateBusiness(ctx, owner, id, " "); return err }()); codes["password"] != application.CodeRequired {
		t.Errorf("no password: %v", codes)
	}
	if codes := fieldCodes(t, func() error { _, err := svc.InactivateBusiness(ctx, owner, id, "otra"); return err }()); codes["password"] != application.CodeInvalidPassword {
		t.Errorf("wrong password: %v", codes)
	}
	if len(c.calls) != 0 {
		t.Fatalf("canceled before a valid request: %v", c.calls)
	}

	// Paused: hidden, not bookable by customers, flagged for the staff, its appointments canceled.
	res, err := svc.InactivateBusiness(ctx, owner, id, "clave-correcta")
	if err != nil || res.Business.Status() != domain.StatusInactive || res.Canceled != 2 || len(c.calls) != 1 || c.actors[0] != owner.UserID {
		t.Fatalf("inactivate: %+v %v (calls %v)", res, err, c.calls)
	}
	if items, _, _ := svc.SearchPublic(ctx, application.SearchQuery{CityID: cali}); len(items) != 0 {
		t.Errorf("a paused business is listed: %d", len(items))
	}
	if _, err := svc.PublicBookingPolicyOf(ctx, id); !errors.Is(err, bizcontract.ErrBusinessNotFound) {
		t.Errorf("customers can still book it: %v", err)
	}
	if pol, err := svc.BookingPolicyOf(ctx, id); err != nil || !pol.Inactive {
		t.Errorf("staff policy: %+v %v", pol, err)
	}
	if paused, err := svc.Inactive(ctx, id); err != nil || !paused {
		t.Errorf("Inactive: %v %v", paused, err)
	}
	if paused, err := svc.Inactive(ctx, uuid.Must(uuid.NewV7())); err != nil || paused {
		t.Errorf("unknown business paused: %v %v", paused, err)
	}
	// Repeating it cancels what is left again (a failed cancellation is retried).
	if res, err := svc.InactivateBusiness(ctx, owner, id, "clave-correcta"); err != nil || res.Business.Status() != domain.StatusInactive || len(c.calls) != 2 {
		t.Errorf("repeat: %v (calls %d)", err, len(c.calls))
	}

	// Back: only while entitled.
	ent.IDs[id] = false
	if _, err := svc.ReactivateBusiness(ctx, owner, id, "clave-correcta"); !errors.Is(err, application.ErrPaymentRequired) {
		t.Errorf("not entitled: %v", err)
	}
	ent.IDs[id] = true
	if codes := fieldCodes(t, func() error { _, err := svc.ReactivateBusiness(ctx, owner, id, "otra"); return err }()); codes["password"] != application.CodeInvalidPassword {
		t.Errorf("reactivate, wrong password: %v", codes)
	}
	back, err := svc.ReactivateBusiness(ctx, owner, id, "clave-correcta")
	if err != nil || back.Status() != domain.StatusActive {
		t.Fatalf("reactivate: %v %v", back, err)
	}
	if again, err := svc.ReactivateBusiness(ctx, owner, id, "clave-correcta"); err != nil || again.Status() != domain.StatusActive {
		t.Errorf("reactivate an active business: %v %v", again, err)
	}
	if items, _, _ := svc.SearchPublic(ctx, application.SearchQuery{CityID: cali}); len(items) != 1 {
		t.Errorf("reactivated business not listed: %d", len(items))
	}

	// The administrator's suspension: the owner can neither pause nor undo it.
	if _, err := svc.SuspendBusiness(ctx, admin, id); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InactivateBusiness(ctx, owner, id, "clave-correcta"); !errors.Is(err, domain.ErrNotActive) {
		t.Errorf("pause a suspended business: %v", err)
	}
	if _, err := svc.ReactivateBusiness(ctx, owner, id, "clave-correcta"); !errors.Is(err, domain.ErrNotInactive) {
		t.Errorf("owner lifts a suspension: %v", err)
	}

	// Too many wrong passwords: the identity backoff passes through.
	svc.SetPause(passwords{throttle: true}, c)
	var throttled *identity.ThrottledError
	if _, err := svc.InactivateBusiness(ctx, owner, id, "clave-correcta"); !errors.As(err, &throttled) {
		t.Errorf("throttled: %v", err)
	}

	var actions []string
	for _, a := range store.AuditActions() {
		if a == application.AuditBusinessInactivated || a == application.AuditBusinessReactivated {
			actions = append(actions, a)
		}
	}
	if len(actions) != 2 || actions[0] != application.AuditBusinessInactivated || actions[1] != application.AuditBusinessReactivated {
		t.Errorf("audit = %v (the repeat and the no-op are not audited)", actions)
	}
}
