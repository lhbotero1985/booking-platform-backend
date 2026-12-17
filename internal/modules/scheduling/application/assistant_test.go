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
