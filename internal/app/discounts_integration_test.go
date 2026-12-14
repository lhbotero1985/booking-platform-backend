//go:build integration

package app

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	catapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/application"
)

// TestDiscountsOnPostgres (ADR-0032, migration 00046): the weekday bit and the period in SQL, the
// exclusion constraint under concurrency, the appointment's three price columns and their CHECK,
// and "Con descuento" of a business on its day.
func TestDiscountsOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newBookingWorld(t)
	str := func(s string) *string { return &s }
	in := func(name string, percent int, from, to string, days []string, ids ...uuid.UUID) catapp.DiscountInput {
		return catapp.DiscountInput{Name: str(name), Percent: &percent, StartsOn: str(from), EndsOn: str(to), Weekdays: &days, ServiceIDs: &ids}
	}
	tuesdays, err := w.catalog.CreateDiscount(ctx, w.owner, w.biz, in("Martes de marzo", 20, "2030-03-01", "2030-03-31", []string{"TUESDAY"}, w.svc))
	if err != nil {
		t.Fatal(err)
	}
	if got := count(t, w.pool, `SELECT count(*) FROM service_discount_services WHERE discount_id = $1 AND period = daterange('2030-03-01', '2030-03-31', '[]') AND NOT ended`, tuesdays.ID); got != 1 {
		t.Fatalf("stored services = %d", got)
	}
	price := func(date string) int64 {
		t.Helper()
		d, _ := time.Parse(time.DateOnly, date)
		b, err := w.catalog.BookableService(ctx, w.biz, w.svc, w.pro, d)
		if err != nil {
			t.Fatal(err)
		}
		return b.PriceMinor
	}
	for date, want := range map[string]int64{"2030-03-05": 2_000_000, "2030-03-06": 2_500_000, "2030-04-02": 2_500_000, "2030-03-26": 2_000_000} {
		if got := price(date); got != want {
			t.Errorf("price on %s = %d, want %d", date, got, want)
		}
	}

	// The booking through the real modules keeps the three values; the CHECK guards them.
	a, err := w.sched.Book(ctx, w.customer(t), w.in(w.at(9, 0), "reserva-descuento-1"))
	if err != nil {
		t.Fatal(err)
	}
	if got := count(t, w.pool, `SELECT count(*) FROM appointments WHERE id = $1 AND price_minor = 2000000 AND list_price_minor = 2500000 AND discount_percent = 20`, a.ID); got != 1 {
		t.Error("the appointment's price columns")
	}
	if _, err := w.pool.Exec(ctx, `UPDATE appointments SET list_price_minor = price_minor - 100 WHERE id = $1`, a.ID); err == nil {
		t.Error("the CHECK accepted a list price below the price")
	}
	if _, err := w.pool.Exec(ctx, `UPDATE appointments SET discount_percent = 0 WHERE id = $1`, a.ID); err == nil {
		t.Error("the CHECK accepted a discounted price without a percentage")
	}

	// The exclusion constraint: two overlapping discounts at once, only one is stored.
	other, err := w.catalog.CreateService(ctx, w.owner, w.biz, catapp.ServiceInput{Name: "Barba", DurationMinutes: ptrTo(20), PriceMinor: ptrTo(int64(1_500_000))})
	if err != nil {
		t.Fatal(err)
	}
	errs := make([]error, 2)
	var wg sync.WaitGroup
	for i, from := range []string{"2030-05-01", "2030-05-15"} {
		wg.Go(func() {
			_, errs[i] = w.catalog.CreateDiscount(ctx, w.owner, w.biz, in("Mayo", 10, from, "2030-05-31", nil, other.ID))
		})
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), catapp.ErrDiscountOverlap) {
		t.Errorf("concurrent overlapping discounts: %v", errs)
	}
	// Ended, its dates are free again.
	if _, err := w.catalog.EndDiscount(ctx, w.owner, w.biz, tuesdays.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.catalog.CreateDiscount(ctx, w.owner, w.biz, in("Marzo", 5, "2030-03-01", "2030-03-31", nil, w.svc)); err != nil {
		t.Errorf("the dates of an ended discount: %v", err)
	}

	// "Con descuento": on its day, with an ACTIVE service.
	day := func(s string) map[uuid.UUID]time.Time {
		d, _ := time.Parse(time.DateOnly, s)
		return map[uuid.UUID]time.Time{w.biz: d}
	}
	if got, err := w.catalog.DiscountedAmong(ctx, day("2030-03-06")); err != nil || !got[w.biz] {
		t.Errorf("March: %v %v", got, err)
	}
	if got, _ := w.catalog.DiscountedAmong(ctx, day("2030-04-01")); got[w.biz] {
		t.Error("April has no discount")
	}
	if _, err := w.catalog.UpdateService(ctx, w.owner, w.biz, w.svc, catapp.ServicePatch{Status: str("INACTIVE")}); err != nil {
		t.Fatal(err)
	}
	if got, _ := w.catalog.DiscountedAmong(ctx, day("2030-03-06")); got[w.biz] {
		t.Error("an inactive service still marks the business")
	}
}
