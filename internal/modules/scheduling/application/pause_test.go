package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	businesses "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/contract"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
)

// TestCancelFutureAppointments (ADR-0029, T1): the pause of a business cancels, by the business
// and in the OWNER's name, every appointment that has not started; the ones already canceled or
// in the past stay as they are; repeating it finds nothing.
func TestCancelFutureAppointments(t *testing.T) {
	ctx := context.Background()
	e := newChangeEnv(t)
	nine, err := e.svc.Book(ctx, e.bookingEnv.ana, e.in(e.day(9, 0), "pausa-ana-0001"))
	if err != nil {
		t.Fatal(err)
	}
	ten, err := e.svc.Book(ctx, e.bob, e.in(e.day(10, 0), "pausa-bob-0001"))
	if err != nil {
		t.Fatal(err)
	}
	eleven, err := e.svc.Book(ctx, e.bob, e.in(e.day(11, 0), "pausa-bob-0002"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CustomerChange(ctx, e.bob, eleven.ID, application.ActionCancel, ""); err != nil {
		t.Fatal(err)
	}
	// 09:30: the 09:00 one has started; the 10:00 one is still ahead.
	e.at(t, e.day(9, 30))

	n, err := e.svc.CancelFutureAppointments(ctx, e.biz, e.owner.UserID)
	if err != nil || n != 1 {
		t.Fatalf("canceled %d: %v", n, err)
	}
	h, err := e.svc.History(ctx, e.owner, e.biz, ten.ID)
	if err != nil {
		t.Fatal(err)
	}
	last := h[len(h)-1]
	if last.Type != domain.EventCancelled || last.Actor != e.owner.UserID || last.ActorRole != domain.ActorBusiness || last.Reason != application.PauseReason {
		t.Errorf("cancellation event = %+v", last)
	}
	if h, _ := e.svc.History(ctx, e.owner, e.biz, nine.ID); h[len(h)-1].Type == domain.EventCancelled {
		t.Error("an appointment that had started was canceled")
	}
	if n, err := e.svc.CancelFutureAppointments(ctx, e.biz, e.owner.UserID); err != nil || n != 0 {
		t.Errorf("repeat: %d %v", n, err)
	}
}

// TestPausedBusinessStaff (ADR-0029): while the business is paused its staff can neither book
// nor move appointments (409 BUSINESS_INACTIVE). (The fake lets customers book it: the real
// businesses module hides a paused business from them.)
func TestPausedBusinessStaff(t *testing.T) {
	ctx := context.Background()
	e := newBookingEnvWith(t, func(p *businesses.BookingPolicy) { p.Inactive = true })
	owner := identity.Principal{UserID: uuid.Must(uuid.NewV7())}
	e.roles[[2]uuid.UUID{e.biz, owner.UserID}] = identity.RoleOwner
	_, err := e.svc.BookManual(ctx, owner, e.biz, application.ManualInput{
		ProfessionalID: e.pro, ServiceID: e.svcID, Start: e.day(9, 0), IdempotencyKey: "pausa-manual-01",
		Customer: &application.CustomerInput{FullName: "Laura", Phone: "3115550303"},
	})
	if !errors.Is(err, application.ErrBusinessInactive) {
		t.Errorf("manual booking: %v", err)
	}
	a, err := e.svc.Book(ctx, e.ana, e.in(e.day(9, 0), "pausa-ana-0002"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.StaffReschedule(ctx, owner, e.biz, a.ID, e.day(10, 0), uuid.Nil); !errors.Is(err, application.ErrBusinessInactive) {
		t.Errorf("staff reschedule: %v", err)
	}
	// Canceling is still possible.
	if c, err := e.svc.StaffChange(ctx, owner, e.biz, a.ID, application.ActionCancel, "cerrado"); err != nil || c.Status != domain.StatusCancelled {
		t.Errorf("staff cancel: %v", err)
	}
}
