package application_test

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/application/catalogtest"
	catalog "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/contract"
	professionals "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
)

// TestDiscounts (ADR-0032): the OWNER creates, changes and ends promotions; a service has one
// per date; the booking price and the public catalog take the discount of their day. The clock
// is Tuesday 24 November 2026, 07:00 in Bogotá.
func TestDiscounts(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	juan := uuid.Must(uuid.NewV7())
	e.profs.Add(e.biz, juan)
	pub := &catalogtest.Public{
		Slugs:    map[string]uuid.UUID{"barberia": e.biz},
		Bookable: map[uuid.UUID][]professionals.PublicProfessional{e.biz: {{ID: juan, BusinessID: e.biz, DisplayName: "Juan"}}},
	}
	e.svc.SetPublicDeps(application.PublicDeps{Directory: pub, Professionals: pub, Zones: pub})
	corte, err := e.svc.CreateService(ctx, e.owner, e.biz, application.ServiceInput{Name: "Corte", DurationMinutes: ptr(30), PriceMinor: ptr(int64(2_500_000))})
	if err != nil {
		t.Fatal(err)
	}
	barba, _ := e.svc.CreateService(ctx, e.owner, e.biz, application.ServiceInput{Name: "Barba", DurationMinutes: ptr(20), PriceMinor: ptr(int64(1_500_000))})
	if _, err := e.svc.ReplaceProfessionalServices(ctx, e.owner, e.biz, juan, []uuid.UUID{corte.ID, barba.ID}); err != nil {
		t.Fatal(err)
	}
	promo := func(name string, percent int, from, to string, days []string, ids ...uuid.UUID) application.DiscountInput {
		in := application.DiscountInput{Name: &name, Percent: &percent, StartsOn: &from, EndsOn: &to, ServiceIDs: &ids}
		if days != nil {
			in.Weekdays = &days
		}
		return in
	}

	// Only the OWNER; another business is 404.
	if _, err := e.svc.CreateDiscount(ctx, e.barber, e.biz, promo("Promo", 20, "2026-11-24", "2026-12-31", nil, corte.ID)); !errors.Is(err, authz.ErrForbidden) {
		t.Errorf("professional: %v", err)
	}
	if _, err := e.svc.ListDiscounts(ctx, e.owner, uuid.Must(uuid.NewV7())); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("another business: %v", err)
	}

	// Validation.
	if got := fieldCodes(t, mustFail(e.svc.CreateDiscount(ctx, e.owner, e.biz, application.DiscountInput{}))); got["name"] != "REQUIRED" || got["serviceIds"] != "REQUIRED" {
		t.Errorf("empty = %v", got)
	}
	bad := promo("P", 95, "2026-12-01", "2026-11-01", []string{"LUNES"}, corte.ID, corte.ID)
	// P-23: every invalid field at once, also after an input error (name, weekdays).
	if got := fieldCodes(t, mustFail(e.svc.CreateDiscount(ctx, e.owner, e.biz, bad))); !maps.Equal(got, map[string]string{
		"name": "INVALID_NAME", "weekdays": "INVALID_WEEKDAYS", "percent": "INVALID_PERCENT", "endsOn": "INVALID_PERIOD", "serviceIds": "INVALID_SERVICES",
	}) {
		t.Errorf("invalid = %v", got)
	}
	// The proposal's example: a one-letter name and 95%.
	if got := fieldCodes(t, mustFail(e.svc.CreateDiscount(ctx, e.owner, e.biz, promo("P", 95, "2026-12-01", "2026-12-31", nil, corte.ID)))); !maps.Equal(got, map[string]string{
		"name": "INVALID_NAME", "percent": "INVALID_PERCENT",
	}) {
		t.Errorf("name and percent = %v", got)
	}
	bad = promo("Promo", 95, "2026-12-01", "2026-11-01", nil, corte.ID, corte.ID)
	if got := fieldCodes(t, mustFail(e.svc.CreateDiscount(ctx, e.owner, e.biz, bad))); got["percent"] != "INVALID_PERCENT" || got["endsOn"] != "INVALID_PERIOD" || got["serviceIds"] != "INVALID_SERVICES" {
		t.Errorf("invalid = %v", got)
	}
	if got := fieldCodes(t, mustFail(e.svc.CreateDiscount(ctx, e.owner, e.biz, promo("Promo", 20, "2026-12-01", "2026-12-31", nil, uuid.Must(uuid.NewV7()))))); got["serviceIds"] != "SERVICE_NOT_FOUND" {
		t.Errorf("unknown service = %v", got)
	}
	// An unreadable date: no period error on top of it, but the other fields are still checked.
	if got := fieldCodes(t, mustFail(e.svc.CreateDiscount(ctx, e.owner, e.biz, promo("Promo", 95, "1-12-2026", "2026-12-31", nil, corte.ID)))); !maps.Equal(got, map[string]string{
		"startsOn": "INVALID_DATE", "percent": "INVALID_PERCENT",
	}) {
		t.Errorf("bad date = %v", got)
	}

	// 20% on the corte on Tuesdays and Wednesdays, from today to the end of the year.
	tueWed, err := e.svc.CreateDiscount(ctx, e.owner, e.biz, promo("Martes y miércoles", 20, "2026-11-24", "2026-12-31", []string{"tuesday", "WEDNESDAY"}, corte.ID))
	if err != nil {
		t.Fatal(err)
	}
	if tueWed.State != "ACTIVE" || len(tueWed.Weekdays.Days()) != 2 {
		t.Errorf("created = %+v", tueWed)
	}
	// The same service on overlapping dates is refused, even on other weekdays; another service is fine.
	if _, err := e.svc.CreateDiscount(ctx, e.owner, e.biz, promo("Diciembre", 10, "2026-12-15", "2027-01-15", []string{"FRIDAY"}, corte.ID, barba.ID)); !errors.Is(err, application.ErrDiscountOverlap) {
		t.Errorf("overlap: %v", err)
	}
	december, err := e.svc.CreateDiscount(ctx, e.owner, e.biz, promo("Diciembre", 10, "2026-12-01", "2026-12-31", nil, barba.ID))
	if err != nil || december.State != "SCHEDULED" {
		t.Fatalf("december: %+v %v", december, err)
	}

	// The booking price is the one of the appointment's day.
	price := func(svc uuid.UUID, date string) catalog.Price {
		t.Helper()
		d, _ := time.Parse(time.DateOnly, date)
		b, err := e.svc.BookableService(ctx, e.biz, svc, juan, d)
		if err != nil {
			t.Fatal(err)
		}
		return b.Price
	}
	if p := price(corte.ID, "2026-11-25"); p.PriceMinor != 2_000_000 || p.ListPriceMinor != 2_500_000 || p.DiscountPercent != 20 || p.DiscountName != "Martes y miércoles" {
		t.Errorf("Wednesday = %+v", p)
	}
	if p := price(corte.ID, "2026-11-26"); p.PriceMinor != 2_500_000 || p.DiscountPercent != 0 {
		t.Errorf("Thursday = %+v", p)
	}
	if p := price(barba.ID, "2026-11-30"); p.DiscountPercent != 0 {
		t.Errorf("barba before December = %+v", p)
	}
	if p := price(barba.ID, "2026-12-04"); p.PriceMinor != 1_350_000 {
		t.Errorf("barba in December = %+v", p)
	}

	// The public catalog shows today's discount (Tuesday): the corte, not the barba yet.
	pc, err := e.svc.PublicCatalog(ctx, "barberia")
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range pc.Services {
		switch s.ID {
		case corte.ID:
			if s.Today.DiscountPercent != 20 || s.Today.PriceMinor != 2_000_000 || !s.Today.DiscountEndsOn.Equal(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)) {
				t.Errorf("corte today = %+v", s.Today)
			}
		case barba.ID:
			if s.Today.DiscountPercent != 0 {
				t.Errorf("barba today = %+v", s.Today)
			}
		}
	}
	if got, _ := e.svc.DiscountedAmong(ctx, map[uuid.UUID]time.Time{e.biz: time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)}); !got[e.biz] {
		t.Error("the business has no discount today")
	}
	if got, _ := e.svc.DiscountedAmong(ctx, map[uuid.UUID]time.Time{e.biz: time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)}); got[e.biz] {
		t.Error("a discount on Thursday")
	}

	// Changing it: the percentage and the days; audited with the fields.
	changed, err := e.svc.UpdateDiscount(ctx, e.owner, e.biz, tueWed.ID, application.DiscountInput{Percent: ptr(30), Weekdays: &[]string{}})
	if err != nil || changed.Percent != 30 || changed.Weekdays.Days()[0] != time.Monday || len(changed.Weekdays.Days()) != 7 {
		t.Fatalf("update: %+v %v", changed, err)
	}
	if p := price(corte.ID, "2026-11-26"); p.DiscountPercent != 30 {
		t.Errorf("Thursday after the change = %+v", p)
	}
	if _, err := e.svc.UpdateDiscount(ctx, e.owner, e.biz, tueWed.ID, application.DiscountInput{ServiceIDs: &[]uuid.UUID{corte.ID, barba.ID}}); !errors.Is(err, application.ErrDiscountOverlap) {
		t.Errorf("update into an overlap: %v", err)
	}

	// Ending it: no longer applies; cannot change nor end again; its dates are free.
	ended, err := e.svc.EndDiscount(ctx, e.owner, e.biz, tueWed.ID)
	if err != nil || ended.State != "ENDED" || ended.EndedAt == nil {
		t.Fatalf("end: %+v %v", ended, err)
	}
	if p := price(corte.ID, "2026-11-25"); p.DiscountPercent != 0 {
		t.Errorf("after ending = %+v", p)
	}
	if _, err := e.svc.EndDiscount(ctx, e.owner, e.biz, tueWed.ID); !errors.Is(err, application.ErrDiscountEnded) {
		t.Errorf("end again: %v", err)
	}
	if _, err := e.svc.UpdateDiscount(ctx, e.owner, e.biz, tueWed.ID, application.DiscountInput{Percent: ptr(5)}); !errors.Is(err, application.ErrDiscountEnded) {
		t.Errorf("change an ended one: %v", err)
	}
	if _, err := e.svc.CreateDiscount(ctx, e.owner, e.biz, promo("Otra", 5, "2026-11-24", "2026-11-30", nil, corte.ID)); err != nil {
		t.Errorf("the dates of an ended one: %v", err)
	}
	list, err := e.svc.ListDiscounts(ctx, e.owner, e.biz)
	if err != nil || len(list) != 3 || list[0].ID != december.ID {
		t.Errorf("list = %d %v", len(list), err)
	}
	want := []string{"catalog.discount_created", "catalog.discount_created", "catalog.discount_updated", "catalog.discount_ended", "catalog.discount_created"}
	got := e.store.AuditActions()
	if len(got) < len(want) || !equal(got[len(got)-len(want):], want) {
		t.Errorf("audit = %v", got)
	}
}

func mustFail[T any](_ T, err error) error { return err }

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
