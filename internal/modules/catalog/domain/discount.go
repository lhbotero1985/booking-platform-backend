package domain

import (
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
)

// Discount errors.
var (
	ErrInvalidDiscountName = errors.New("catalog: invalid discount name")
	ErrInvalidPercent      = errors.New("catalog: invalid discount percent")
	ErrInvalidPeriod       = errors.New("catalog: invalid discount period")
	ErrInvalidWeekdays     = errors.New("catalog: invalid discount weekdays")
	ErrInvalidServices     = errors.New("catalog: invalid discount services")
	ErrDiscountEnded       = errors.New("catalog: discount already ended")
)

// Discount limits (match the CHECK constraints of migration 00046, ADR-0032).
const (
	MaxDiscountName      = 60
	MinPercent           = 1
	MaxPercent           = 90
	MaxDiscountDays      = 366 // from the first to the last day
	MaxDiscountServices  = 50
	AllWeekdays          = Weekdays(1<<7 - 1)
	dateLayout           = "2006-01-02"
	discountStateEnded   = "ENDED"
	discountStateDone    = "FINISHED"
	discountStateActive  = "ACTIVE"
	discountStateComing  = "SCHEDULED"
	hoursPerDay          = 24
	percentBase          = 100
	maxDiscountNameRunes = MaxDiscountName
)

// Weekdays is a set of days of the week: bit n is time.Weekday(n) (Sunday = 0).
type Weekdays uint8

// WeekdaysOf builds the set of the given days; an empty list is every day.
func WeekdaysOf(days []time.Weekday) (Weekdays, error) {
	if len(days) == 0 {
		return AllWeekdays, nil
	}
	var w Weekdays
	for _, d := range days {
		if d < time.Sunday || d > time.Saturday {
			return 0, ErrInvalidWeekdays
		}
		w |= 1 << d
	}
	return w, nil
}

// Has tells whether the set includes the day.
func (w Weekdays) Has(d time.Weekday) bool { return w&(1<<d) != 0 }

// Days lists the days of the set, Monday first (as people read a week).
func (w Weekdays) Days() []time.Weekday {
	var out []time.Weekday
	for _, d := range []time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday} {
		if w.Has(d) {
			out = append(out, d)
		}
	}
	return out
}

// Valid tells whether the set has at least one day and nothing else.
func (w Weekdays) Valid() bool { return w >= 1 && w <= AllWeekdays }

// ParseDate parses a calendar day "YYYY-MM-DD" into midnight UTC (a civil date, no time zone).
func ParseDate(s string) (time.Time, error) {
	d, err := time.Parse(dateLayout, s)
	if err != nil {
		return time.Time{}, ErrInvalidPeriod
	}
	return d, nil
}

// CivilDate is the calendar day of t (in t's location) as midnight UTC.
func CivilDate(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Discount is a promotion of a business (ADR-0032): a percentage off some of its services, for the
// appointments whose local date is within [StartsOn, EndsOn] and on one of Weekdays. EndedAt set
// means its OWNER ended it: it no longer applies to new bookings (booked ones keep their price).
type Discount struct {
	ID         uuid.UUID
	BusinessID uuid.UUID
	Name       string
	Percent    int
	StartsOn   time.Time // civil dates (midnight UTC)
	EndsOn     time.Time
	Weekdays   Weekdays
	ServiceIDs []uuid.UUID
	EndedAt    *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// ParseDiscountName validates a promotion name (2–60 printable runes, one line).
func ParseDiscountName(s string) (string, error) {
	v, ok := text(s, MinName, maxDiscountNameRunes, false)
	if !ok {
		return "", ErrInvalidDiscountName
	}
	return v, nil
}

// Validate checks every rule of a discount; it returns the first broken one per field through
// the callback (field, error), so the caller reports them all.
func (d *Discount) Validate(report func(field string, err error)) {
	if _, err := ParseDiscountName(d.Name); err != nil {
		report("name", err)
	}
	if d.Percent < MinPercent || d.Percent > MaxPercent {
		report("percent", ErrInvalidPercent)
	}
	if d.EndsOn.Before(d.StartsOn) || d.EndsOn.Sub(d.StartsOn) > (MaxDiscountDays-1)*hoursPerDay*time.Hour {
		report("endsOn", ErrInvalidPeriod)
	}
	if !d.Weekdays.Valid() {
		report("weekdays", ErrInvalidWeekdays)
	}
	if n := len(d.ServiceIDs); n == 0 || n > MaxDiscountServices || hasDuplicates(d.ServiceIDs) {
		report("serviceIds", ErrInvalidServices)
	}
}

func hasDuplicates(ids []uuid.UUID) bool {
	seen := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		if seen[id] {
			return true
		}
		seen[id] = true
	}
	return false
}

// AppliesOn tells whether the discount lowers the price of an appointment on that local day
// (a civil date) for one of its services.
func (d *Discount) AppliesOn(serviceID uuid.UUID, day time.Time) bool {
	day = CivilDate(day)
	return d.EndedAt == nil && !day.Before(d.StartsOn) && !day.After(d.EndsOn) &&
		d.Weekdays.Has(day.Weekday()) && slices.Contains(d.ServiceIDs, serviceID)
}

// State is where the discount stands on that local day: SCHEDULED (not started), ACTIVE,
// FINISHED (its last day passed) or ENDED (its OWNER ended it).
func (d *Discount) State(today time.Time) string {
	today = CivilDate(today)
	switch {
	case d.EndedAt != nil:
		return discountStateEnded
	case today.Before(d.StartsOn):
		return discountStateComing
	case today.After(d.EndsOn):
		return discountStateDone
	default:
		return discountStateActive
	}
}

// End stops the discount for new bookings.
func (d *Discount) End(now time.Time) error {
	if d.EndedAt != nil {
		return ErrDiscountEnded
	}
	d.EndedAt, d.UpdatedAt = &now, now
	return nil
}

// DiscountedPrice is the list price less percent, rounded down to whole units (prices have no
// cents, PriceStepMinor).
func DiscountedPrice(listMinor int64, percent int) int64 {
	if percent <= 0 {
		return listMinor
	}
	p := listMinor * int64(percentBase-percent) / percentBase
	return p - p%PriceStepMinor
}
