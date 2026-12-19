package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
)

// TestMetrics (FID-7): the owner's figures; another business's owner and the staff cannot read
// them.
func TestMetrics(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	if _, err := e.svc.Metrics(ctx, e.barber, e.biz); err == nil {
		t.Error("a professional reads the figures")
	}
	if _, err := e.svc.Metrics(ctx, e.ninja, e.biz); err == nil {
		t.Error("another business's owner reads the figures")
	}
	if m, err := e.svc.Metrics(ctx, e.owner, e.biz); err != nil || m != (application.Metrics{}) {
		t.Fatalf("no program: %+v %v", m, err)
	}
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, application.ProgramInput{StampsRequired: ptr(2), Active: ptr(true), Earn: all(), Reward: all()}); err != nil {
		t.Fatal(err)
	}
	ana, bruno := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	for _, ev := range []scheduling.AppointmentEvent{e.completed(ana, e.corte), e.completed(ana, e.corte), e.completed(bruno, e.corte)} {
		if err := e.svc.AppointmentEventRecorded(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	m, err := e.svc.Metrics(ctx, e.owner, e.biz)
	want := application.Metrics{RewardsEarned: 1, RewardsAvailable: 1, AppointmentStamps: 3, CustomersWithStamps: 2, ReturningCustomers: 1}
	if err != nil || m != want {
		t.Errorf("metrics %+v %v, want %+v", m, err, want)
	}
}
