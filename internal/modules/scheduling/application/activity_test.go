package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	professionals "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application/schedtest"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

type fakeUsers struct{}

func (fakeUsers) CountUsers(context.Context, period.Range) (identity.UserCounts, error) {
	return identity.UserCounts{Total: 9, Owners: 2, Professionals: 3, WithoutBusiness: 4, New: []period.Count{{Period: "2030-03-01", Count: 5}}}, nil
}

type fakePros struct{}

func (fakePros) CountProfessionals(context.Context, period.Range) (professionals.ProfessionalCounts, error) {
	return professionals.ProfessionalCounts{Total: 4, Active: 3, New: []period.Count{{Period: "2030-03-05", Count: 1}}}, nil
}

func TestPlatformActivity(t *testing.T) {
	ctx := context.Background()
	e := newBookingEnv(t)
	admin := identity.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}
	q := period.Query{From: "2030-03-01", To: "2030-03-05"}
	if _, err := e.svc.PlatformActivity(ctx, e.ana, q); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("not admin: %v", err)
	}
	if _, err := e.svc.PlatformActivity(ctx, admin, period.Query{From: "2030-03-05", To: "2030-03-01"}); !errors.Is(err, period.ErrInvalidRange) {
		t.Fatalf("range: %v", err)
	}
	ana, err := e.svc.Book(ctx, e.ana, e.in(e.day(9, 0), "reserva-ana-0001"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Book(ctx, e.bob, e.in(e.day(10, 0), "reserva-bob-0001")); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.CustomerChange(ctx, e.ana, ana.ID, application.ActionCancel, "viaje"); err != nil {
		t.Fatal(err)
	}
	a, err := e.svc.PlatformActivity(ctx, admin, q)
	if err != nil {
		t.Fatal(err)
	}
	// Without the counters of accounts and professionals they are zero.
	if a.Totals.Appointments != 1 || a.Totals.Canceled != 1 || a.Totals.NewCustomers != 2 || a.Customers != 2 ||
		a.Totals.NewUsers != 0 || a.Users.Total != 0 || len(a.Series) != 5 || a.Series[4].Value.Appointments != 1 ||
		a.Series[0].Value.NewCustomers != 2 || a.AverageBusinessRating != nil {
		t.Fatalf("activity %+v", a)
	}
	if len(a.TopBusinesses) != 1 || a.TopBusinesses[0].BusinessID != e.biz || a.TopBusinesses[0].Appointments != 1 {
		t.Fatalf("top %+v", a.TopBusinesses)
	}
	// Task M3: both were booked on March 1; Ana's was canceled, so the first real booking is
	// Bob's, two days after the registration of the business.
	if a.Totals.Booked != 1 || a.Series[0].Value.Booked != 1 || a.Totals.FirstBookings != 1 || a.Series[0].Value.FirstBookings != 1 ||
		a.BusinessesWithBookings != 1 || a.Totals.AverageDaysToFirstBooking == nil || *a.Totals.AverageDaysToFirstBooking != 2 {
		t.Fatalf("bookings %+v", a)
	}
	// The first booking was before the range: not a first booking of it, still a business with bookings.
	later, err := e.svc.PlatformActivity(ctx, admin, period.Query{From: "2030-03-02", To: "2030-03-08", GroupBy: "week"})
	if err != nil {
		t.Fatal(err)
	}
	if later.Totals.FirstBookings != 0 || later.Totals.Booked != 0 || later.BusinessesWithBookings != 1 || later.Totals.AverageDaysToFirstBooking != nil ||
		len(later.Series) != 2 || later.Series[0].Period != "2030-02-25" || later.Series[1].Value.Appointments != 1 {
		t.Fatalf("later %+v", later)
	}

	// Only the store, the administrators, the names of businesses and the counters are read.
	svc := application.NewService(application.Deps{Store: schedtest.NewStore(), Businesses: fakeBiz{}, Admins: fakeAdmins{},
		Users: fakeUsers{}, ProfessionalCounts: fakePros{}})
	if a, err = svc.PlatformActivity(ctx, admin, q); err != nil {
		t.Fatal(err)
	}
	if a.Users.Total != 9 || a.Users.New != nil || a.Totals.NewUsers != 5 || a.Series[0].Value.NewUsers != 5 ||
		a.Professionals != 4 || a.ActivePros != 3 || a.Totals.NewProfessionals != 1 || a.Series[4].Value.NewProfessionals != 1 {
		t.Fatalf("counters %+v", a)
	}
}
