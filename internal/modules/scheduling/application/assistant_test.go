package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
)

// The WhatsApp assistant finds the customer of the business by its mobile, with its next and
// last appointments; never one of another business (BOT2).
func TestCustomerForAssistant(t *testing.T) {
	ctx := context.Background()
	e := newBookingEnv(t)
	owner := identity.Principal{UserID: uuid.Must(uuid.NewV7())}
	e.roles[[2]uuid.UUID{e.biz, owner.UserID}] = identity.RoleOwner
	e.ag.owners, e.ag.names = map[uuid.UUID]uuid.UUID{e.pro: uuid.Must(uuid.NewV7())}, map[uuid.UUID]string{e.pro: "Juan"}
	carlos, err := e.svc.CreateCustomer(ctx, owner, e.biz, application.CustomerInput{FullName: "Carlos Pérez", Phone: "3005550101"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.BookManual(ctx, owner, e.biz, application.ManualInput{ProfessionalID: e.pro, ServiceID: e.svcID, CustomerID: carlos.ID, Start: e.day(9, 0), IdempotencyKey: "carlos-asist-001"}); err != nil {
		t.Fatal(err)
	}
	for i := range 7 { // more past appointments than the assistant reads
		start := e.clk.Now().AddDate(0, 0, -(i + 1))
		a := domain.Appointment{ID: uuid.Must(uuid.NewV7()), BusinessID: e.biz, ProfessionalID: e.pro, Start: start, End: start.Add(30 * time.Minute),
			Status: domain.StatusCompleted, Customer: domain.Customer{CustomerID: carlos.ID, Name: "Carlos Pérez"}, Service: domain.ServiceSnapshot{Name: "Corte"}}
		e.store.Appointments[a.ID] = a
	}
	got, err := e.svc.CustomerForAssistant(ctx, e.biz, "+573005550101")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Carlos Pérez" || len(got.Upcoming) != 1 || got.Upcoming[0].ProfessionalName != "Juan" ||
		len(got.Recent) != application.AssistantCustomerAppointments || !got.Recent[0].Start.After(got.Recent[1].Start) {
		t.Fatalf("customer %+v", got)
	}
	if _, err := e.svc.CustomerForAssistant(ctx, e.biz, "+573009999999"); !errors.Is(err, application.ErrCustomerNotFound) {
		t.Errorf("unknown phone: %v", err)
	}
	if _, err := e.svc.CustomerForAssistant(ctx, uuid.Must(uuid.NewV7()), "+573005550101"); !errors.Is(err, application.ErrCustomerNotFound) {
		t.Errorf("same phone in another business: %v", err)
	}
}

// The assistant books for a WhatsApp number with the app's rules: a new number becomes a customer
// created by the assistant, a known one keeps its record and name; the slot must be offered.
func TestBookForAssistant(t *testing.T) {
	ctx := context.Background()
	e := newBookingEnv(t)
	in := application.AssistantBookingInput{BusinessID: e.biz, ServiceID: e.svcID, ProfessionalID: e.pro,
		Phone: "+573009990000", Name: "  Laura   Gómez ", Start: e.day(9, 0)}
	a, err := e.svc.BookForAssistant(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	if a.Status != domain.StatusPendingConfirmation || a.CreatedVia != domain.ViaAssistant || a.CreatedBy != uuid.Nil ||
		a.Customer.Name != "Laura Gómez" || a.Customer.CustomerID == uuid.Nil || a.Customer.UserID != uuid.Nil {
		t.Fatalf("appointment = %+v", a)
	}
	rec := e.store.Customers[a.Customer.CustomerID]
	if rec.CreatedVia != domain.ViaAssistant || rec.CreatedBy != uuid.Nil || rec.Phone != "+573009990000" {
		t.Errorf("customer = %+v", rec)
	}
	ev := e.store.Events[len(e.store.Events)-1]
	if ev.Type != domain.EventCreated || ev.Actor != uuid.Nil || ev.Event.ActorRole != domain.ActorCustomer {
		t.Errorf("event = %+v", ev)
	}

	// Known number: same record, its name wins over the one the model passed.
	in.Start, in.Name = e.day(10, 0), "Otra Persona"
	b, err := e.svc.BookForAssistant(ctx, in)
	if err != nil || b.Customer.CustomerID != a.Customer.CustomerID || b.Customer.Name != "Laura Gómez" {
		t.Fatalf("second = %+v, %v", b, err)
	}

	// Taken, off the grid, outside the agenda: not offered.
	for _, start := range []time.Time{e.day(9, 0), e.day(9, 5), e.day(13, 0)} {
		in.Start = start
		if _, err := e.svc.BookForAssistant(ctx, in); !errors.Is(err, application.ErrSlotUnavailable) {
			t.Errorf("%v: %v", start, err)
		}
	}
	// A new number needs a valid name; a bad number is refused.
	if _, err := e.svc.BookForAssistant(ctx, application.AssistantBookingInput{BusinessID: e.biz, ServiceID: e.svcID, ProfessionalID: e.pro,
		Phone: "+573001234000", Name: " ", Start: e.day(11, 0)}); !errors.Is(err, application.ErrInvalidCustomer) {
		t.Errorf("no name: %v", err)
	}
	if _, err := e.svc.BookForAssistant(ctx, application.AssistantBookingInput{BusinessID: e.biz, ServiceID: e.svcID, ProfessionalID: e.pro,
		Phone: "abc", Name: "Ana", Start: e.day(11, 0)}); !errors.Is(err, application.ErrInvalidCustomer) {
		t.Errorf("bad phone: %v", err)
	}
	// Another business is not bookable.
	if _, err := e.svc.BookForAssistant(ctx, application.AssistantBookingInput{BusinessID: uuid.Must(uuid.NewV7()), ServiceID: e.svcID, ProfessionalID: e.pro,
		Phone: "+573009990000", Name: "Ana", Start: e.day(11, 0)}); !errors.Is(err, application.ErrNotFound) {
		t.Errorf("other business: %v", err)
	}
}

// The cap of active appointments counts the number's appointments in the business.
func TestBookForAssistantCap(t *testing.T) {
	ctx := context.Background()
	e := newBookingEnv(t)
	e.ag.agenda.WorkingHours[0].End = 1200 // 09:00–20:00
	in := application.AssistantBookingInput{BusinessID: e.biz, ServiceID: e.svcID, ProfessionalID: e.pro, Phone: "+573009990000", Name: "Laura"}
	for i := range application.MaxActiveAppointmentsPerBusiness {
		in.Start = e.day(9+i, 0)
		if _, err := e.svc.BookForAssistant(ctx, in); err != nil {
			t.Fatalf("%d: %v", i, err)
		}
	}
	in.Start = e.day(19, 0)
	if _, err := e.svc.BookForAssistant(ctx, in); !errors.Is(err, application.ErrTooManyActiveAppointments) {
		t.Errorf("over the cap: %v", err)
	}
}
