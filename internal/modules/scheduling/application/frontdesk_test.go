package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
)

// TestFrontDesk (CL5, ADR-0035): reception and the assistant work on the whole agenda as the
// owner does (see, book for anyone, move, reassign, history, customers' appointments, appointments
// to reassign), but see neither the statistics nor the reviews.
func TestFrontDesk(t *testing.T) {
	ctx := context.Background()
	for _, role := range []identity.Role{identity.RoleReception, identity.RoleAssistant} {
		e := newChangeEnv(t)
		desk := identity.Principal{UserID: uuid.Must(uuid.NewV7())}
		e.roles[[2]uuid.UUID{e.biz, desk.UserID}] = role

		a, err := e.svc.BookManual(ctx, desk, e.biz, application.ManualInput{ProfessionalID: e.pro, ServiceID: e.svcID, Start: e.day(9, 0),
			IdempotencyKey: "mostrador-1-" + string(role), Customer: &application.CustomerInput{FullName: "Carlos", Phone: "3005550101"}})
		if err != nil {
			t.Fatalf("%s books for a professional: %v", role, err)
		}
		tuesday, _ := domain.ParseLocalDate("2030-03-05")
		if page, err := e.svc.Agenda(ctx, desk, e.biz, application.AgendaQuery{View: domain.ViewDay, Date: tuesday}); err != nil || len(page.Items) != 1 {
			t.Errorf("%s agenda = %d %v", role, len(page.Items), err)
		}
		if _, err := e.svc.Agenda(ctx, desk, e.biz, application.AgendaQuery{View: domain.ViewDay, Date: tuesday, ProfessionalID: e.anaPro}); err != nil {
			t.Errorf("%s filters a professional: %v", role, err)
		}
		if _, err := e.svc.StaffChange(ctx, desk, e.biz, a.ID, application.ActionConfirm, ""); err != nil {
			t.Errorf("%s confirms: %v", role, err)
		}
		m, err := e.svc.StaffReschedule(ctx, desk, e.biz, a.ID, e.day(11, 0), e.anaPro)
		if err != nil || m.ProfessionalID != e.anaPro {
			t.Errorf("%s reassigns = %+v %v", role, m, err)
		}
		if _, err := e.svc.History(ctx, desk, e.biz, a.ID); err != nil {
			t.Errorf("%s history: %v", role, err)
		}
		if _, err := e.svc.StaffAppointmentDetail(ctx, desk, e.biz, a.ID); err != nil {
			t.Errorf("%s detail: %v", role, err)
		}
		if _, err := e.svc.ToReassign(ctx, desk, e.biz); err != nil {
			t.Errorf("%s appointments to reassign: %v", role, err)
		}
		if _, err := e.svc.BusinessStats(ctx, desk, e.biz, application.StatsQuery{}); !errors.Is(err, authz.ErrForbidden) {
			t.Errorf("%s statistics: %v", role, err)
		}
		if _, err := e.svc.BusinessReviews(ctx, desk, e.biz, application.ReviewsQuery{}); !errors.Is(err, authz.ErrForbidden) {
			t.Errorf("%s reviews: %v", role, err)
		}
		if _, err := e.svc.StaffChange(ctx, desk, e.biz, a.ID, application.ActionCancel, "El cliente llamó"); err != nil {
			t.Errorf("%s cancels: %v", role, err)
		}
	}
}
