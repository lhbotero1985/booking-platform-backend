package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
)

// completed is the event of an appointment the staff completed.
func (e env) completed(customer, service uuid.UUID) scheduling.AppointmentEvent {
	return scheduling.AppointmentEvent{
		ID: uuid.Must(uuid.NewV7()), BusinessID: e.biz, AppointmentID: uuid.Must(uuid.NewV7()), Type: scheduling.EventCompleted,
		Status: "COMPLETED", CustomerID: customer, ServiceID: service, At: e.clk.Now(),
	}
}

func TestStampsOfCompletedAppointments(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ana := uuid.Must(uuid.NewV7())

	// Without a program nothing happens.
	if err := e.svc.AppointmentEventRecorded(ctx, e.completed(ana, e.corte)); err != nil {
		t.Fatal(err)
	}
	if c := e.store.Card(e.biz, ana); c.TotalStamps != 0 {
		t.Fatalf("no program: %+v", c)
	}
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, application.ProgramInput{StampsRequired: ptr(3), Active: ptr(true), Earn: only(e.corte), Reward: all()}); err != nil {
		t.Fatal(err)
	}

	// Other events, a service that does not earn and an appointment without customer add nothing.
	other := e.completed(ana, e.corte)
	other.Type = scheduling.EventConfirmed
	for _, ev := range []scheduling.AppointmentEvent{other, e.completed(ana, e.barba), e.completed(uuid.Nil, e.corte)} {
		if err := e.svc.AppointmentEventRecorded(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	if c := e.store.Card(e.biz, ana); c.TotalStamps != 0 {
		t.Fatalf("nothing earned yet: %+v", c)
	}

	// Two stamps; the same appointment twice counts once.
	first := e.completed(ana, e.corte)
	for _, ev := range []scheduling.AppointmentEvent{first, first, e.completed(ana, e.corte)} {
		if err := e.svc.AppointmentEventRecorded(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	if c := e.store.Card(e.biz, ana); c.Stamps != 2 || c.TotalStamps != 2 || len(e.store.Rewards(e.biz, ana)) != 0 {
		t.Fatalf("two stamps: %+v", c)
	}
	// The third completes the card: one reward, the card starts again.
	if err := e.svc.AppointmentEventRecorded(ctx, e.completed(ana, e.corte)); err != nil {
		t.Fatal(err)
	}
	rs := e.store.Rewards(e.biz, ana)
	if c := e.store.Card(e.biz, ana); c.Stamps != 0 || c.TotalStamps != 3 || len(rs) != 1 || rs[0].Status != "AVAILABLE" {
		t.Fatalf("reward: card=%+v rewards=%+v", c, rs)
	}

	// Paused: no stamps.
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, application.ProgramInput{StampsRequired: ptr(3), Active: ptr(false), Earn: only(e.corte), Reward: all()}); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.AppointmentEventRecorded(ctx, e.completed(ana, e.corte)); err != nil {
		t.Fatal(err)
	}
	if c := e.store.Card(e.biz, ana); c.TotalStamps != 3 {
		t.Fatalf("paused: %+v", c)
	}
}

func TestLowerStampsSettlesCards(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	ana, luis := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	in := application.ProgramInput{StampsRequired: ptr(10), Active: ptr(true), Earn: all(), Reward: all()}
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, in); err != nil {
		t.Fatal(err)
	}
	for range 7 {
		if err := e.svc.AppointmentEventRecorded(ctx, e.completed(ana, e.corte)); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.svc.AppointmentEventRecorded(ctx, e.completed(luis, e.corte)); err != nil {
		t.Fatal(err)
	}
	// Raising it changes nothing; lowering to 3 gives Ana two rewards (one stamp left), Luis none.
	in.StampsRequired = ptr(12)
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, in); err != nil {
		t.Fatal(err)
	}
	e.clk.Advance(time.Hour)
	in.StampsRequired = ptr(3)
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, in); err != nil {
		t.Fatal(err)
	}
	if c, rs := e.store.Card(e.biz, ana), e.store.Rewards(e.biz, ana); c.Stamps != 1 || c.TotalStamps != 7 || len(rs) != 2 {
		t.Errorf("ana: card=%+v rewards=%d", c, len(rs))
	}
	if c, rs := e.store.Card(e.biz, luis), e.store.Rewards(e.biz, luis); c.Stamps != 1 || len(rs) != 0 {
		t.Errorf("luis: card=%+v rewards=%d", c, len(rs))
	}
}
