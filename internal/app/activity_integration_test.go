//go:build integration

package app

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	notifapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application"
	notifpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/postgres"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	scheddomain "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
	schedpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// TestActivityOnPostgres (ADR-0027): the platform's activity with the real SQL: appointments by
// the local day they take place and their status, customers, visible reviews, the businesses with
// the most appointments, and the accounts and professionals of the identity and professionals
// modules.
func TestActivityOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newBookingWorld(t)
	sched := schedapp.NewService(schedapp.Deps{
		Store: schedpg.NewStore(w.pool), Authz: w.identity, Businesses: w.bizSvc, Catalog: w.catalog, Professionals: w.profs,
		Bookable: w.profs, Customers: w.identity, Clock: w.clk, Schedules: w.profs, Currencies: w.bizSvc, Memberships: w.identity,
		Admins: w.identity, Users: w.identity, ProfessionalCounts: w.profs,
	})
	carlos, err := sched.CreateCustomer(ctx, w.owner, w.biz, schedapp.CustomerInput{FullName: "Carlos", Phone: "3005550101"})
	if err != nil {
		t.Fatal(err)
	}
	insert := func(start time.Time, st scheddomain.Status) uuid.UUID {
		t.Helper()
		a, err := scheddomain.NewAppointment(uuid.Must(uuid.NewV7()), w.biz, w.pro,
			scheddomain.ServiceSnapshot{ServiceID: w.svc, Name: "Corte", DurationMinutes: 40, PriceMinor: 2_500_000, Currency: "COP"},
			scheddomain.Customer{CustomerID: carlos.ID, Name: carlos.FullName, Phone: carlos.Phone}, start, 0, w.owner.UserID, scheddomain.ViaStaff, w.clk.Now())
		if err != nil {
			t.Fatal(err)
		}
		a.Status = st
		if st == scheddomain.StatusCancelled {
			a.CancelledAt, a.CancelReason, a.CancelledBy = w.clk.Now(), "Viaje", scheddomain.ActorCustomer
		}
		if err := schedpg.NewStore(w.pool).WithinTx(ctx, func(ctx context.Context, tx schedapp.Tx) error { return tx.InsertAppointment(ctx, a) }); err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	// 23:30 of 4 March in Bogotá is 04:30 UTC of the 5th: it counts on the 4th.
	late := insert(time.Date(2030, 3, 4, 23, 30, 0, 0, w.bogota), scheddomain.StatusCompleted)
	insert(time.Date(2030, 3, 5, 9, 0, 0, 0, w.bogota), scheddomain.StatusConfirmed)
	insert(time.Date(2030, 3, 5, 10, 0, 0, 0, w.bogota), scheddomain.StatusCancelled)
	noShow := insert(time.Date(2030, 3, 5, 11, 0, 0, 0, w.bogota), scheddomain.StatusNoShow)
	insert(time.Date(2030, 4, 2, 9, 0, 0, 0, w.bogota), scheddomain.StatusConfirmed) // outside the range
	review := func(appt uuid.UUID, biz, pro int, hidden bool) {
		t.Helper()
		var hiddenAt, hiddenBy any
		if hidden {
			hiddenAt, hiddenBy = w.clk.Now(), w.owner.UserID
		}
		if _, err := w.pool.Exec(ctx, `INSERT INTO appointment_reviews (id, business_id, appointment_id, professional_id, customer_user_id,
			author_name, service_name, business_rating, professional_rating, hidden_at, hidden_by, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, 'Carlos', 'Corte', $6, $7, $8, $9, $10, $10)`,
			uuid.Must(uuid.NewV7()), w.biz, appt, w.pro, w.owner.UserID, biz, pro, hiddenAt, hiddenBy,
			time.Date(2030, 3, 5, 15, 0, 0, 0, time.UTC)); err != nil {
			t.Fatal(err)
		}
	}
	review(late, 5, 4, false)

	admin := identitycontract.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}
	if _, err := sched.PlatformActivity(ctx, w.owner, period.Query{From: "2030-03-01", To: "2030-03-31"}); err == nil {
		t.Fatal("an owner must not read the platform's activity")
	}
	a, err := sched.PlatformActivity(ctx, admin, period.Query{From: "2030-03-01", To: "2030-03-31", GroupBy: "day"})
	if err != nil {
		t.Fatal(err)
	}
	day := func(d int) schedapp.ActivityFigures { return a.Series[d-1].Value }
	if a.Totals.Appointments != 3 || a.Totals.Completed != 1 || a.Totals.Canceled != 1 || a.Totals.NoShow != 1 ||
		day(4).Completed != 1 || day(5).Appointments != 2 || day(5).Canceled != 1 || len(a.Series) != 31 {
		t.Fatalf("appointments %+v; 4th %+v; 5th %+v", a.Totals, day(4), day(5))
	}
	if a.Customers != 1 || a.Totals.NewCustomers != 1 || a.Totals.NewReviews != 1 || day(5).NewReviews != 1 || *a.AverageBusinessRating != 5 || *a.AverageProfessionalRating != 4 {
		t.Fatalf("customers %d, reviews %d, ratings %v %v", a.Customers, a.Totals.NewReviews, a.AverageBusinessRating, a.AverageProfessionalRating)
	}
	if len(a.TopBusinesses) != 1 || a.TopBusinesses[0].BusinessID != w.biz || a.TopBusinesses[0].Appointments != 3 ||
		a.TopBusinesses[0].Completed != 1 || a.TopBusinesses[0].Name == "" {
		t.Fatalf("top %+v", a.TopBusinesses)
	}
	// The owner and the barber: one OWNER, one PROFESSIONAL (the owner is not one of them).
	if a.Users.Total < 2 || a.Users.Owners != 1 || a.Users.Professionals != 1 || a.Professionals != 1 || a.ActivePros != 1 {
		t.Fatalf("users %+v, professionals %d/%d", a.Users, a.Professionals, a.ActivePros)
	}
	// The accounts and the profile were created today (system clock), not in 2030; the customer
	// with the engine's clock (2030).
	if a.Totals.NewUsers != 0 || a.Totals.NewProfessionals != 0 {
		t.Fatalf("new in 2030: %+v", a.Totals)
	}
	bogota, _ := time.LoadLocation(period.DefaultTimeZone)
	today := time.Now().In(bogota).Format("2006-01-02")
	if a, err = sched.PlatformActivity(ctx, admin, period.Query{From: today, To: today}); err != nil {
		t.Fatal(err)
	}
	if a.Totals.NewUsers != a.Users.Total || a.Totals.NewProfessionals != 1 || a.Totals.NewCustomers != 0 {
		t.Fatalf("today %+v (users %d)", a.Totals, a.Users.Total)
	}
	// Task M3: the five were booked on 1 March 2030 (the engine's clock); without the canceled
	// one, four are real and the first real booking of the business is that day, about four years
	// after its registration (today, system clock). Weeks are labeled with their Monday.
	if a, err = sched.PlatformActivity(ctx, admin, period.Query{From: "2030-03-01", To: "2030-03-10", GroupBy: "week"}); err != nil {
		t.Fatal(err)
	}
	if a.Totals.Booked != 4 || a.Totals.FirstBookings != 1 || a.BusinessesWithBookings != 1 || len(a.Series) != 2 ||
		a.Series[0].Period != "2030-02-25" || a.Series[0].Value.FirstBookings != 1 || a.Series[1].Value.Appointments != 3 ||
		a.Totals.AverageDaysToFirstBooking == nil || *a.Totals.AverageDaysToFirstBooking < 365 {
		t.Fatalf("bookings %+v %+v", a.Totals, a.Series)
	}
	if a, err = sched.PlatformActivity(ctx, admin, period.Query{From: "2030-03-02", To: "2030-03-31"}); err != nil ||
		a.Totals.FirstBookings != 0 || a.Totals.Booked != 0 || a.BusinessesWithBookings != 1 {
		t.Fatalf("after the first booking %+v %v", a.Totals, err)
	}
	// A hidden review is not counted.
	review(noShow, 1, 1, true)
	if a, err = sched.PlatformActivity(ctx, admin, period.Query{From: "2030-03-05", To: "2030-03-05"}); err != nil || a.Totals.NewReviews != 1 {
		t.Fatalf("hidden review counted: %+v %v", a.Totals, err)
	}

	// The messages of the appointments, by local day, channel and status.
	event := uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(ctx, `INSERT INTO appointment_events (id, business_id, appointment_id, type, status, professional_id, start_at, occurred_at)
		SELECT $1, business_id, id, 'CREATED', status, professional_id, start_at, created_at FROM appointments WHERE id = $2`, event, late); err != nil {
		t.Fatal(err)
	}
	message := func(channel, role, status string, created time.Time) {
		t.Helper()
		var skip any
		if status == "SKIPPED" {
			skip = "NO_PHONE"
		}
		if _, err := w.pool.Exec(ctx, `INSERT INTO notification_messages (id, business_id, appointment_id, event_id, kind, channel,
			recipient_role, recipient, professional_id, start_at, status, skip_reason, send_at, created_at, updated_at)
			SELECT $1, business_id, id, $2, 'APPOINTMENT_CREATED', $3, $4, '+573001234567', professional_id, start_at, $5, $6, $7, $7, $7
			FROM appointments WHERE id = $8`, uuid.Must(uuid.NewV7()), event, channel, role, status, skip, created, late); err != nil {
			t.Fatal(err)
		}
	}
	march5 := time.Date(2030, 3, 5, 15, 0, 0, 0, time.UTC)
	message("WHATSAPP", "CUSTOMER", "DELIVERED", march5)
	message("WHATSAPP", "PROFESSIONAL", "FAILED", march5)
	message("EMAIL", "CUSTOMER", "SKIPPED", time.Date(2030, 3, 6, 4, 0, 0, 0, time.UTC)) // 23:00 of the 5th in Bogotá
	notif := notifapp.NewService(notifapp.Deps{Store: notifpg.NewStore(w.pool, nil), Authz: w.identity})
	if _, err := notif.MessagesMetrics(ctx, w.owner, period.Query{From: "2030-03-05", To: "2030-03-05"}); err == nil {
		t.Fatal("an owner must not read the messages of the platform")
	}
	m, err := notif.MessagesMetrics(ctx, admin, period.Query{From: "2030-03-05", To: "2030-03-05"})
	if err != nil {
		t.Fatal(err)
	}
	if wa, em := m.Channels[0], m.Channels[1]; wa.Channel != "WHATSAPP" || wa.Totals.Total != 2 || wa.Totals.Delivered != 1 || wa.Totals.Failed != 1 ||
		em.Channel != "EMAIL" || em.Totals.Skipped != 1 || em.Series[0].Value.Skipped != 1 {
		t.Fatalf("messages %+v", m.Channels)
	}
}
