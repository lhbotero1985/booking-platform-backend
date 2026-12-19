package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
)

// monthlyCap is a fake subscriptions.PlanFeatures: n online appointments a month (0: unlimited).
type monthlyCap int

func (n monthlyCap) FeaturesOf(context.Context, uuid.UUID) (subscriptions.Features, error) {
	if n == 0 {
		return subscriptions.Features{}, nil
	}
	v := int(n)
	return subscriptions.Features{MonthlyAppointments: &v}, nil
}

// Phase PG (PG-B2): Booka Gratis takes n online appointments a month in the business's time
// zone; the staff's and last month's do not count, canceled ones do, a replay is not a new one.
func TestPlanCapsOnlineAppointments(t *testing.T) {
	ctx := context.Background()
	e := newBookingEnv(t)
	e.svc.SetPlanFeatures(monthlyCap(3))
	// Now: 1 March 2030 12:00 in Bogotá. 28 Feb 23:30 in Bogotá is last month (1 March UTC).
	old := uuid.Must(uuid.NewV7())
	e.store.Appointments[old] = domain.Appointment{ID: old, BusinessID: e.biz, CreatedVia: domain.ViaApp, Status: domain.StatusConfirmed,
		CreatedAt: time.Date(2030, 3, 1, 4, 30, 0, 0, time.UTC)}
	staff := uuid.Must(uuid.NewV7())
	e.store.Appointments[staff] = domain.Appointment{ID: staff, BusinessID: e.biz, CreatedVia: domain.ViaStaff, Status: domain.StatusConfirmed,
		CreatedAt: e.clk.Now()}
	canceledAppt := uuid.Must(uuid.NewV7())
	e.store.Appointments[canceledAppt] = domain.Appointment{ID: canceledAppt, BusinessID: e.biz, CreatedVia: domain.ViaAssistant, Status: domain.StatusCancelled,
		CreatedAt: e.clk.Now()}

	if used, limit, err := e.svc.OnlineAppointmentsThisMonth(ctx, e.biz); err != nil || used != 1 || limit == nil || *limit != 3 {
		t.Fatalf("before: %d %v %v", used, limit, err)
	}
	if _, err := e.svc.Book(ctx, e.ana, e.in(e.day(9, 0), "plan-ana-0001")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Book(ctx, e.bob, e.in(e.day(10, 0), "plan-bob-0001")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Book(ctx, e.ana, e.in(e.day(11, 0), "plan-ana-0002")); !errors.Is(err, application.ErrPlanAppointmentLimit) {
		t.Fatalf("4th online appointment: %v, want ErrPlanAppointmentLimit", err)
	}
	// Replaying a booking that went through is not a new one.
	if _, err := e.svc.Book(ctx, e.ana, e.in(e.day(9, 0), "plan-ana-0001")); err != nil {
		t.Fatalf("replay: %v", err)
	}
	if used, _, err := e.svc.OnlineAppointmentsThisMonth(ctx, e.biz); err != nil || used != 3 {
		t.Fatalf("after: %d %v", used, err)
	}
	// Next month (1 April in Bogotá) the count starts again.
	e.clk.Set(time.Date(2030, 4, 1, 5, 0, 0, 0, time.UTC))
	if used, _, err := e.svc.OnlineAppointmentsThisMonth(ctx, e.biz); err != nil || used != 0 {
		t.Fatalf("next month: %d %v", used, err)
	}
	// A paid plan: no cap.
	e.svc.SetPlanFeatures(monthlyCap(0))
	if used, limit, err := e.svc.OnlineAppointmentsThisMonth(ctx, e.biz); err != nil || limit != nil || used != 0 {
		t.Fatalf("unlimited: %d %v %v", used, limit, err)
	}
}
