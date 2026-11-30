package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/domain"
)

func day(s string) time.Time {
	d, err := domain.ParseDate(s)
	if err != nil {
		panic(err)
	}
	return d
}

// TestDiscountedPrice (ADR-0032): the percentage off, rounded down to whole pesos.
func TestDiscountedPrice(t *testing.T) {
	for _, c := range []struct {
		list    int64
		percent int
		want    int64
	}{
		{2_500_000, 0, 2_500_000},
		{2_500_000, 20, 2_000_000},
		{2_500_000, 15, 2_125_000},
		{3_333_300, 10, 2_999_900}, // 29.999,70 pesos → 29.999
		{100, 90, 0},               // 1 peso → 0,10 → 0
		{0, 50, 0},
		{domain.MaxPriceMinor, 90, domain.MaxPriceMinor / 10},
	} {
		if got := domain.DiscountedPrice(c.list, c.percent); got != c.want || got%domain.PriceStepMinor != 0 {
			t.Errorf("DiscountedPrice(%d, %d) = %d, want %d", c.list, c.percent, got, c.want)
		}
	}
}

// TestDiscountAppliesOn: its period (both ends included), its weekdays, its services, not ended.
func TestDiscountAppliesOn(t *testing.T) {
	svc, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	tueWed, err := domain.WeekdaysOf([]time.Weekday{time.Tuesday, time.Wednesday})
	if err != nil {
		t.Fatal(err)
	}
	d := domain.Discount{Percent: 20, StartsOn: day("2026-12-01"), EndsOn: day("2026-12-31"), Weekdays: tueWed, ServiceIDs: []uuid.UUID{svc}}
	for date, want := range map[string]bool{
		"2026-12-01": true,  // Tuesday, first day
		"2026-12-02": true,  // Wednesday
		"2026-12-03": false, // Thursday
		"2026-11-25": false, // Wednesday before the period
		"2026-12-30": true,  // Wednesday, near the end
		"2027-01-05": false, // Tuesday after it
	} {
		if got := d.AppliesOn(svc, day(date)); got != want {
			t.Errorf("AppliesOn(%s) = %v", date, got)
		}
	}
	if d.AppliesOn(other, day("2026-12-01")) {
		t.Error("applies to a service it does not have")
	}
	// A local time is reduced to its calendar day.
	bogota := time.FixedZone("COT", -5*3600)
	if !d.AppliesOn(svc, time.Date(2026, 12, 1, 23, 30, 0, 0, bogota)) {
		t.Error("23:30 on Tuesday the 1st in Bogotá")
	}
	every := d
	every.Weekdays = domain.AllWeekdays
	if !every.AppliesOn(svc, day("2026-12-31")) {
		t.Error("last day, every weekday")
	}
	if err := every.End(time.Now()); err != nil || every.AppliesOn(svc, day("2026-12-31")) {
		t.Errorf("ended: %v", err)
	}
	if err := every.End(time.Now()); !errors.Is(err, domain.ErrDiscountEnded) {
		t.Errorf("ended twice: %v", err)
	}
}

// TestDiscountState: SCHEDULED, ACTIVE, FINISHED and ENDED on a given day.
func TestDiscountState(t *testing.T) {
	d := domain.Discount{StartsOn: day("2026-12-01"), EndsOn: day("2026-12-31"), Weekdays: domain.AllWeekdays}
	for today, want := range map[string]string{"2026-11-30": "SCHEDULED", "2026-12-01": "ACTIVE", "2026-12-31": "ACTIVE", "2027-01-01": "FINISHED"} {
		if got := d.State(day(today)); got != want {
			t.Errorf("State(%s) = %s, want %s", today, got, want)
		}
	}
	now := time.Now()
	d.EndedAt = &now
	if got := d.State(day("2026-12-15")); got != "ENDED" {
		t.Errorf("ended = %s", got)
	}
}

// TestDiscountValidate: every rule reports its field.
func TestDiscountValidate(t *testing.T) {
	svc := uuid.Must(uuid.NewV7())
	ok := domain.Discount{Name: "Promo diciembre", Percent: 20, StartsOn: day("2026-12-01"), EndsOn: day("2027-12-01"),
		Weekdays: domain.AllWeekdays, ServiceIDs: []uuid.UUID{svc}}
	fields := func(d domain.Discount) map[string]bool {
		out := map[string]bool{}
		d.Validate(func(f string, _ error) { out[f] = true })
		return out
	}
	if f := fields(ok); len(f) != 0 {
		t.Fatalf("valid discount: %v", f)
	}
	bad := ok
	bad.Name, bad.Percent, bad.EndsOn, bad.Weekdays, bad.ServiceIDs = "x", 91, day("2027-12-02"), 0, []uuid.UUID{svc, svc}
	if f := fields(bad); !f["name"] || !f["percent"] || !f["endsOn"] || !f["weekdays"] || !f["serviceIds"] {
		t.Errorf("invalid discount: %v", f)
	}
	inverted := ok
	inverted.EndsOn = day("2026-11-30")
	if !fields(inverted)["endsOn"] {
		t.Error("ends before it starts")
	}
	none := ok
	none.Percent, none.ServiceIDs = 0, nil
	if f := fields(none); !f["percent"] || !f["serviceIds"] {
		t.Errorf("0%% and no services: %v", f)
	}
	if _, err := domain.WeekdaysOf([]time.Weekday{7}); !errors.Is(err, domain.ErrInvalidWeekdays) {
		t.Errorf("weekday 7: %v", err)
	}
	if w, _ := domain.WeekdaysOf(nil); w != domain.AllWeekdays || len(w.Days()) != 7 || w.Days()[0] != time.Monday {
		t.Errorf("every day = %v", w.Days())
	}
	if _, err := domain.ParseDate("2026-02-30"); err == nil {
		t.Error("February 30th")
	}
}
