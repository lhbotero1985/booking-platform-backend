package domain

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func bogota(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Bogota")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestWindowRange(t *testing.T) {
	loc := bogota(t)
	day := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		w        Window
		from, to string
	}{
		{WindowMorning, "2026-12-21T05:00:00Z", "2026-12-21T17:00:00Z"},
		{WindowAfternoon, "2026-12-21T17:00:00Z", "2026-12-21T23:00:00Z"},
		{WindowEvening, "2026-12-21T23:00:00Z", "2026-12-22T05:00:00Z"},
		{WindowAllDay, "2026-12-21T05:00:00Z", "2026-12-22T05:00:00Z"},
	}
	for _, c := range cases {
		from, to := c.w.Range(day, loc)
		if from.Format(time.RFC3339) != c.from || to.Format(time.RFC3339) != c.to {
			t.Errorf("%s: %s–%s", c.w, from.Format(time.RFC3339), to.Format(time.RFC3339))
		}
	}
	if Window("NIGHT").Valid() || !WindowEvening.Valid() {
		t.Error("Valid")
	}
}

func TestNewEntryAndFits(t *testing.T) {
	loc := bogota(t)
	now := time.Date(2026, 12, 21, 13, 0, 0, 0, time.UTC) // 08:00 in Bogotá
	if _, err := NewEntry(uuid.New(), uuid.New(), uuid.New(), uuid.Nil, now, "X", loc, SourceCustomer, now); !errors.Is(err, ErrInvalidWindow) {
		t.Fatalf("invalid window: %v", err)
	}
	e, err := NewEntry(uuid.New(), uuid.New(), uuid.New(), uuid.Nil, time.Date(2026, 12, 21, 23, 0, 0, 0, time.UTC), WindowMorning, loc, SourceCustomer, now)
	if err != nil {
		t.Fatal(err)
	}
	if e.Status != StatusActive || e.Date.Day() != 21 || e.Date.Hour() != 0 {
		t.Fatalf("entry %+v", e)
	}
	cases := []struct {
		start string
		want  bool
	}{
		{"2026-12-21T13:30:00Z", false}, // less than an hour away
		{"2026-12-21T14:00:00Z", true},  // 09:00, exactly an hour
		{"2026-12-21T16:30:00Z", true},  // 11:30
		{"2026-12-21T17:00:00Z", false}, // 12:00, afternoon
	}
	for _, c := range cases {
		s, _ := time.Parse(time.RFC3339, c.start)
		if got := e.Fits(s, now); got != c.want {
			t.Errorf("Fits(%s) = %v", c.start, got)
		}
	}
	if e.Over(now) || !e.Over(e.To) {
		t.Error("Over")
	}
	if err := e.Close(StatusBooked, uuid.New(), now); err != nil || e.ClosedAt == nil || e.AppointmentID == uuid.Nil {
		t.Fatalf("Close: %v %+v", err, e)
	}
	if err := e.Close(StatusCancelled, uuid.Nil, now); !errors.Is(err, ErrNotActive) {
		t.Errorf("second Close: %v", err)
	}
}

func TestPlanWave(t *testing.T) {
	d1 := time.Date(2026, 12, 21, 0, 0, 0, 0, time.UTC)
	d2 := d1.AddDate(0, 0, 1)
	slot := Slot{ProfessionalID: uuid.New(), Start: d1.Add(15 * time.Hour)}
	mk := func(d time.Time, slots ...Slot) Waiting {
		return Waiting{Entry: Entry{ID: uuid.New(), Date: d}, Slots: slots}
	}
	waiting := []Waiting{
		mk(d1, slot), mk(d1), mk(d1, slot, Slot{Start: slot.Start.Add(time.Hour)}), mk(d1, slot), mk(d1, slot), mk(d2, slot),
	}
	picked, more := PlanWave(waiting, map[time.Time]int{d1: 1})
	if len(picked) != 3 || !more {
		t.Fatalf("picked %d, more %v", len(picked), more)
	}
	if picked[0].Entry.ID != waiting[0].Entry.ID || picked[1].Entry.ID != waiting[2].Entry.ID || picked[2].Entry.ID != waiting[5].Entry.ID {
		t.Errorf("order: %+v", picked)
	}
	if !picked[1].Slot.Start.Equal(slot.Start) {
		t.Error("earliest slot")
	}
	if picked, more := PlanWave(waiting[:2], nil); len(picked) != 1 || more {
		t.Errorf("small wave: %d %v", len(picked), more)
	}
	o := Offer{CreatedAt: d1}
	if !o.Open(d1.Add(29*time.Minute)) || o.Open(d1.Add(WaveWait)) {
		t.Error("Open")
	}
}
