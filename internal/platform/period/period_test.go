package period

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	r, err := Parse(Query{From: "2026-11-01", To: "2026-11-30"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Grouping != Day || r.TimeZone() != DefaultTimeZone || r.From() != "2026-11-01" || r.To() != "2026-11-30" {
		t.Fatalf("defaults: %+v %s", r, r.TimeZone())
	}
	// Bogotá is UTC-5: the range starts at 05:00 UTC and ends at 05:00 UTC of December 1st.
	if want := time.Date(2026, 11, 1, 5, 0, 0, 0, time.UTC); !r.Start().Equal(want) {
		t.Fatalf("start %s", r.Start())
	}
	if want := time.Date(2026, 12, 1, 5, 0, 0, 0, time.UTC); !r.End().Equal(want) {
		t.Fatalf("end %s", r.End())
	}
	if len(r.Periods()) != 30 {
		t.Fatalf("periods %d", len(r.Periods()))
	}
	// 23:30 of November 30 in Bogotá is already December in UTC.
	if got := r.Label(time.Date(2026, 12, 1, 4, 30, 0, 0, time.UTC)); got != "2026-11-30" {
		t.Fatalf("label %s", got)
	}

	m, err := Parse(Query{From: "2026-01-15", To: "2027-02-01", GroupBy: "month", TimeZone: "UTC"})
	if err != nil {
		t.Fatal(err)
	}
	if got := m.Periods(); len(got) != 14 || got[0] != "2026-01" || got[13] != "2027-02" {
		t.Fatalf("months %v", got)
	}
	if m.SQLUnit() != "month" || m.SQLFormat() != "YYYY-MM" {
		t.Fatalf("sql %s %s", m.SQLUnit(), m.SQLFormat())
	}
	y, _ := Parse(Query{From: "2025-06-01", To: "2026-06-01", GroupBy: "year"})
	if got := y.Periods(); !slices.Equal(got, []string{"2025", "2026"}) || y.SQLFormat() != "YYYY" {
		t.Fatalf("years %v", got)
	}
}

func TestParseErrors(t *testing.T) {
	_, err := Parse(Query{From: "2026-13-01", To: "x", GroupBy: "fortnight", TimeZone: "Mars/Olympus"})
	var inv *InvalidError
	if !errors.As(err, &inv) || len(inv.Fields) != 4 {
		t.Fatalf("got %v", err)
	}
	if _, err := Parse(Query{From: "2026-01-01", To: "2026-01-02", TimeZone: "Local"}); !errors.As(err, &inv) {
		t.Fatalf("Local accepted: %v", err)
	}
	for _, q := range []Query{
		{From: "2026-02-01", To: "2026-01-31"},                  // to before from
		{From: "2026-01-01", To: "2027-01-02"},                  // 367 days by day
		{From: "2020-01-01", To: "2025-01-03", GroupBy: "year"}, // more than five years
	} {
		if _, err := Parse(q); !errors.Is(err, ErrInvalidRange) {
			t.Fatalf("%+v: %v", q, err)
		}
	}
	if _, err := Parse(Query{From: "2026-01-01", To: "2026-12-31"}); err != nil { // 365 days
		t.Fatal(err)
	}
}

func TestSeries(t *testing.T) {
	r, _ := Parse(Query{From: "2026-11-01", To: "2026-11-03"})
	got := Series(r, map[string]int{"2026-11-02": 7, "2026-10-31": 9})
	want := []Point[int]{{"2026-11-01", 0}, {"2026-11-02", 7}, {"2026-11-03", 0}}
	if !slices.Equal(got, want) {
		t.Fatalf("%v", got)
	}
}

func TestWeek(t *testing.T) {
	// Wednesday 2026-11-04 to Monday 2026-11-16: the weeks of Monday 2, 9 and 16.
	r, err := Parse(Query{From: "2026-11-04", To: "2026-11-16", GroupBy: "week"})
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Periods(); !slices.Equal(got, []string{"2026-11-02", "2026-11-09", "2026-11-16"}) {
		t.Fatalf("weeks %v", got)
	}
	if r.SQLUnit() != "week" || r.SQLFormat() != "YYYY-MM-DD" {
		t.Fatalf("sql %s %s", r.SQLUnit(), r.SQLFormat())
	}
	// Sunday 2026-11-15 23:30 in Bogotá belongs to the week of Monday 9.
	if got := r.Label(time.Date(2026, 11, 16, 4, 30, 0, 0, time.UTC)); got != "2026-11-09" {
		t.Fatalf("label %s", got)
	}
	if _, err := Parse(Query{From: "2022-01-01", To: "2026-12-31", GroupBy: "week"}); err != nil {
		t.Fatalf("five years by week: %v", err)
	}
}

func TestPeriodEndAndRequire(t *testing.T) {
	r, _ := Parse(Query{From: "2026-01-15", To: "2026-03-10", GroupBy: "month", TimeZone: "UTC"})
	if got := r.PeriodEnd("2026-01"); !got.Equal(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("january %s", got)
	}
	// The last period ends with the range.
	if got := r.PeriodEnd("2026-03"); !got.Equal(r.End()) {
		t.Fatalf("march %s", got)
	}
	w, _ := Parse(Query{From: "2026-11-04", To: "2026-11-30", GroupBy: "week"})
	if got := w.PeriodEnd("2026-11-09"); !got.Equal(time.Date(2026, 11, 16, 5, 0, 0, 0, time.UTC)) {
		t.Fatalf("week %s", got)
	}
	if err := r.Require(Month, Year); err != nil {
		t.Fatal(err)
	}
	var inv *InvalidError
	if err := w.Require(Month, Year); !errors.As(err, &inv) || inv.Fields[0].Field != "groupBy" {
		t.Fatalf("week allowed: %v", err)
	}
}
