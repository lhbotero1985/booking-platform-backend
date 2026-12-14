// Package period reads the ranges of the platform metrics (ADR-0027): from–to local dates in a
// time zone, grouped by day, week (Monday to Sunday, task M3), month or year. It holds no
// business rules.
package period

import (
	"errors"
	"fmt"
	"time"
)

// Grouping is the period of a series.
type Grouping string

// Groupings.
const (
	Day   Grouping = "day"
	Week  Grouping = "week" // Monday to Sunday; labeled with the date of its Monday
	Month Grouping = "month"
	Year  Grouping = "year"
)

// DefaultTimeZone is used when the query names none (the platform's main market).
const DefaultTimeZone = "America/Bogota"

// Range limits (inclusive days from–to): one year by day, five years by week, month or year (the
// same as the statistics of a business).
const (
	MaxDaysByDay   = 366
	MaxDaysByMonth = 5*365 + 2
)

// Field error codes.
const (
	CodeInvalidDate     = "INVALID_DATE"
	CodeInvalidGroupBy  = "INVALID_GROUP_BY"
	CodeInvalidTimeZone = "INVALID_TIME_ZONE"
)

// ErrInvalidRange means to is before from or the range is longer than its grouping allows.
var ErrInvalidRange = errors.New("period: invalid range")

// FieldError is one invalid query parameter.
type FieldError struct {
	Field, Code string
}

// InvalidError lists the invalid query parameters.
type InvalidError struct {
	Fields []FieldError
}

func (e *InvalidError) Error() string {
	return fmt.Sprintf("period: %d invalid parameters", len(e.Fields))
}

// Query is a range as received (strings of the query string).
type Query struct {
	From, To string // YYYY-MM-DD, inclusive
	GroupBy  string // day (default), week, month or year
	TimeZone string // IANA; empty is DefaultTimeZone
}

// Range is a validated range.
type Range struct {
	from, to time.Time // civil dates (midnight UTC)
	Grouping Grouping
	Location *time.Location
}

const dateLayout = "2006-01-02"

// Parse validates q: field errors first (*InvalidError), then ErrInvalidRange.
func Parse(q Query) (Range, error) {
	var r Range
	var bad []FieldError
	var err error
	if r.from, err = time.Parse(dateLayout, q.From); err != nil {
		bad = append(bad, FieldError{"from", CodeInvalidDate})
	}
	if r.to, err = time.Parse(dateLayout, q.To); err != nil {
		bad = append(bad, FieldError{"to", CodeInvalidDate})
	}
	switch g := Grouping(q.GroupBy); g {
	case "":
		r.Grouping = Day
	case Day, Week, Month, Year:
		r.Grouping = g
	default:
		bad = append(bad, FieldError{"groupBy", CodeInvalidGroupBy})
	}
	tz := q.TimeZone
	if tz == "" {
		tz = DefaultTimeZone
	}
	// "Local" is the server's zone, not a calendar of the users.
	if r.Location, err = time.LoadLocation(tz); err != nil || tz == "Local" || len(tz) > 64 {
		bad = append(bad, FieldError{"tz", CodeInvalidTimeZone})
	}
	if len(bad) > 0 {
		return Range{}, &InvalidError{Fields: bad}
	}
	if n := r.days(); n < 1 || n > r.Grouping.maxDays() {
		return Range{}, ErrInvalidRange
	}
	return r, nil
}

func (g Grouping) maxDays() int {
	if g == Day {
		return MaxDaysByDay
	}
	return MaxDaysByMonth
}

func (r Range) days() int { return int(r.to.Sub(r.from).Hours()/24) + 1 }

// From is the first day (YYYY-MM-DD).
func (r Range) From() string { return r.from.Format(dateLayout) }

// To is the last day (YYYY-MM-DD).
func (r Range) To() string { return r.to.Format(dateLayout) }

// TimeZone is the IANA name of the calendar.
func (r Range) TimeZone() string { return r.Location.String() }

// Start is the first instant of the range (00:00 of From in its zone).
func (r Range) Start() time.Time { return midnight(r.from, r.Location) }

// End is the instant after the range (00:00 of the day after To), exclusive.
func (r Range) End() time.Time { return midnight(r.to.AddDate(0, 0, 1), r.Location) }

func midnight(civil time.Time, loc *time.Location) time.Time {
	return time.Date(civil.Year(), civil.Month(), civil.Day(), 0, 0, 0, 0, loc).UTC()
}

// SQLUnit is the date_trunc unit of the grouping.
func (r Range) SQLUnit() string { return string(r.Grouping) }

// SQLFormat is the to_char pattern of the labels ("2026-11-27", "2026-11" or "2026"; a week is
// the date of its Monday, which date_trunc('week') returns).
func (r Range) SQLFormat() string {
	switch r.Grouping {
	case Month:
		return "YYYY-MM"
	case Year:
		return "YYYY"
	case Day, Week:
	}
	return "YYYY-MM-DD"
}

func (r Range) label(civil time.Time) string {
	switch r.Grouping {
	case Month:
		return civil.Format("2006-01")
	case Year:
		return civil.Format("2006")
	case Week:
		back := (int(civil.Weekday()) + 6) % 7 // days since Monday
		return civil.AddDate(0, 0, -back).Format(dateLayout)
	case Day:
	}
	return civil.Format(dateLayout)
}

// Require refuses (as an invalid groupBy) a grouping the series does not offer: the spend of
// the acquisition is monthly, so its metrics group by month or year only.
func (r Range) Require(allowed ...Grouping) error {
	for _, g := range allowed {
		if r.Grouping == g {
			return nil
		}
	}
	return &InvalidError{Fields: []FieldError{{"groupBy", CodeInvalidGroupBy}}}
}

// PeriodEnd is the instant after the period labeled p (exclusive), never after End: the value
// of a stock (the MRR) at the end of each period.
func (r Range) PeriodEnd(p string) time.Time {
	var start time.Time
	var err error
	switch r.Grouping {
	case Month:
		start, err = time.Parse("2006-01", p)
		start = start.AddDate(0, 1, 0)
	case Year:
		start, err = time.Parse("2006", p)
		start = start.AddDate(1, 0, 0)
	case Week:
		start, err = time.Parse(dateLayout, p)
		start = start.AddDate(0, 0, 7)
	case Day:
		start, err = time.Parse(dateLayout, p)
		start = start.AddDate(0, 0, 1)
	}
	if err != nil {
		return r.End()
	}
	if end := midnight(start, r.Location); end.Before(r.End()) {
		return end
	}
	return r.End()
}

// Label is the period of the instant t in the range's calendar.
func (r Range) Label(t time.Time) string { return r.label(t.In(r.Location)) }

// Periods lists the labels of every period touched by the range, in order.
func (r Range) Periods() []string {
	var out []string
	for d := r.from; !d.After(r.to); d = d.AddDate(0, 0, 1) {
		if p := r.label(d); len(out) == 0 || out[len(out)-1] != p {
			out = append(out, p)
		}
	}
	return out
}

// Count is a count of one period (as the queries return it).
type Count struct {
	Period string
	Count  int
}

// Point is the value of one period of a series.
type Point[T any] struct {
	Period string
	Value  T
}

// Series lists every period of the range in order; the missing ones get the zero value.
func Series[T any](r Range, by map[string]T) []Point[T] {
	periods := r.Periods()
	out := make([]Point[T], 0, len(periods))
	for _, p := range periods {
		out = append(out, Point[T]{Period: p, Value: by[p]})
	}
	return out
}
