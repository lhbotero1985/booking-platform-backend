// Package domain holds the waitlist rules (ADR-0044): an entry waits for a free time of a service
// on a local day of the business, in a part of the day; free times are offered in waves (D1).
//
// Rules (enforced by depguard): standard library and uuid only.
package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Window is the part of the day an entry waits for (D2).
type Window string

// Windows, in local time of the business: morning before 12:00, afternoon 12:00–18:00, evening
// from 18:00, or the whole day.
const (
	WindowMorning   Window = "MORNING"
	WindowAfternoon Window = "AFTERNOON"
	WindowEvening   Window = "EVENING"
	WindowAllDay    Window = "ALL_DAY"
)

// Valid tells whether w is one of the windows.
func (w Window) Valid() bool {
	switch w {
	case WindowMorning, WindowAfternoon, WindowEvening, WindowAllDay:
		return true
	}
	return false
}

// hours returns the local [from, to) hours of the window.
func (w Window) hours() (int, int) {
	switch w {
	case WindowMorning:
		return 0, 12
	case WindowAfternoon:
		return 12, 18
	case WindowEvening:
		return 18, 24
	case WindowAllDay:
	}
	return 0, 24
}

// Range returns the window of a local day (y, m, d) in the zone, as UTC instants [from, to).
// Daylight saving changes are handled by time.Date.
func (w Window) Range(day time.Time, loc *time.Location) (time.Time, time.Time) {
	fromH, toH := w.hours()
	y, m, d := day.Date()
	from := time.Date(y, m, d, fromH, 0, 0, 0, loc)
	to := time.Date(y, m, d, 0, 0, 0, 0, loc).AddDate(0, 0, 1)
	if toH < 24 {
		to = time.Date(y, m, d, toH, 0, 0, 0, loc)
	}
	return from.UTC(), to.UTC()
}

// Status of an entry.
type Status string

// Statuses.
const (
	StatusActive    Status = "ACTIVE"
	StatusBooked    Status = "BOOKED"
	StatusExpired   Status = "EXPIRED"
	StatusCancelled Status = "CANCELLED" //nolint:misspell // stored value
)

// Source tells who created an entry.
type Source string

// Sources.
const (
	SourceCustomer  Source = "CUSTOMER"
	SourceStaff     Source = "STAFF"
	SourceAssistant Source = "ASSISTANT"
)

// MaxActivePerCustomer bounds the active entries of a customer in a business (D2).
const MaxActivePerCustomer = 3

// MinNotice is how long before its start a free time may still be offered (D4).
const MinNotice = time.Hour

// Retention is how long a closed entry is kept (D9).
const Retention = 30 * 24 * time.Hour

// Entry is a customer waiting for a free time.
type Entry struct {
	ID, BusinessID uuid.UUID
	// UserID is the customer's account (uuid.Nil: a customer the staff added without account);
	// CustomerID the customer of the business (uuid.Nil: an account not yet a customer there).
	UserID, CustomerID uuid.UUID
	ServiceID          uuid.UUID
	// ProfessionalID is uuid.Nil for any professional who does the service.
	ProfessionalID uuid.UUID
	// Date is the local day (year, month, day; the clock part is zero, UTC).
	Date          time.Time
	Window        Window
	From, To      time.Time // the window of Date in UTC
	Status        Status
	Source        Source
	CreatedBy     uuid.UUID
	AppointmentID uuid.UUID // the appointment that booked it (BOOKED)
	CreatedAt     time.Time
	UpdatedAt     time.Time
	ClosedAt      *time.Time
}

// Errors of the rules.
var (
	ErrInvalidWindow = errors.New("waitlist: invalid window")
	ErrNotActive     = errors.New("waitlist: entry is not active")
)

// NewEntry builds an active entry of a local day in the business's zone.
func NewEntry(id, businessID, serviceID, professionalID uuid.UUID, date time.Time, w Window, loc *time.Location, src Source, now time.Time) (Entry, error) {
	if !w.Valid() {
		return Entry{}, ErrInvalidWindow
	}
	y, m, d := date.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	from, to := w.Range(day, loc)
	return Entry{
		ID: id, BusinessID: businessID, ServiceID: serviceID, ProfessionalID: professionalID, Date: day, Window: w,
		From: from, To: to, Status: StatusActive, Source: src, CreatedAt: now, UpdatedAt: now,
	}, nil
}

// Fits tells whether a free start is one the entry waits for: inside its window and not before
// now + MinNotice.
func (e Entry) Fits(start, now time.Time) bool {
	return !start.Before(e.From) && start.Before(e.To) && !start.Before(now.Add(MinNotice))
}

// Close ends an active entry.
func (e *Entry) Close(s Status, appointmentID uuid.UUID, now time.Time) error {
	if e.Status != StatusActive {
		return ErrNotActive
	}
	e.Status, e.AppointmentID, e.UpdatedAt = s, appointmentID, now
	e.ClosedAt = &now
	return nil
}

// Over tells whether the window of the entry already ended (nothing left to offer): it expires.
func (e Entry) Over(now time.Time) bool { return !now.Before(e.To) }
