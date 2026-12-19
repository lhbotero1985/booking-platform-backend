// Package contract is the public API of the professionals module for other modules (T5.6).
package contract

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// Directory tells whether a professional profile exists in a business. It performs no
// authorization: callers ask for a business the principal was already authorized for.
type Directory interface {
	IsProfessionalOf(ctx context.Context, businessID, professionalID uuid.UUID) (bool, error)
}

// PublicProfessional is what customers may see of a bookable professional (T5.7): no account,
// email or membership data.
type PublicProfessional struct {
	ID          uuid.UUID
	BusinessID  uuid.UUID
	DisplayName string
	Bio         string
	SortOrder   int
	Portfolio   []PortfolioPhoto // images of its best work, in order (2026-11-27)
	PhotoKey    string           // its profile photo in the media store, "" without one (M2)
}

// PortfolioPhoto is a public portfolio image; Key is its key in the media store.
type PortfolioPhoto struct {
	ID            uuid.UUID
	Key, Caption  string
	Width, Height int
}

// Bookable lists, per business, the professionals customers can book: profile ACTIVE and the
// account still a member. No authorization (public data).
type Bookable interface {
	BookableProfessionals(ctx context.Context, businessIDs []uuid.UUID) (map[uuid.UUID][]PublicProfessional, error)
}

// Scheduled tells which professionals of the given businesses have working hours (task M3: the
// setup of a business is complete). Keyed by professional id; no authorization.
type Scheduled interface {
	ScheduledAmong(ctx context.Context, businessIDs []uuid.UUID) (map[uuid.UUID]bool, error)
}

// RosterEntry is a professional profile as the agenda shows it.
type RosterEntry struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	DisplayName string
	// PhotoKey is its profile photo in the media store (P-17); "" without one or when the
	// professional is no longer bookable (inactive, or no longer an active member), like the
	// catalog.
	PhotoKey string
}

// MinuteRange is [Start, End) in minutes since local midnight.
type MinuteRange struct{ Start, End int }

// Interval is an absolute [Start, End) in UTC.
type Interval struct{ Start, End time.Time }

// DayAgenda is a professional's schedule for one weekday (local times of the business) and the
// absences overlapping a period.
type DayAgenda struct {
	WorkingHours []MinuteRange
	Breaks       []MinuteRange
	Absences     []Interval
}

// Agenda reads a professional's agenda for the availability engine (T6.2). No authorization:
// callers check that the professional is bookable. ErrProfessionalNotFound if it does not exist in
// the business.
type Agenda interface {
	// LockAgenda takes the row lock that serializes every write to the professional's agenda
	// (ADR-0004): bookings, schedules and absences. Call it with the caller's transaction in ctx
	// (db.ContextWithTx); the lock lasts until that transaction ends.
	LockAgenda(ctx context.Context, businessID, professionalID uuid.UUID) error
	// ProfessionalUserID returns the account of a professional profile (T6.4: a PROFESSIONAL
	// books only in its own agenda); ErrProfessionalNotFound if absent in the business.
	ProfessionalUserID(ctx context.Context, businessID, professionalID uuid.UUID) (uuid.UUID, error)
	// Roster lists every professional profile of a business, any status (T6.5: the agenda
	// shows past appointments of professionals who are no longer active).
	Roster(ctx context.Context, businessID uuid.UUID) ([]RosterEntry, error)
	DayAgenda(ctx context.Context, businessID, professionalID uuid.UUID, weekday time.Weekday, from, to time.Time) (DayAgenda, error)
}

// DaySchedule is a professional's working ranges and breaks of one weekday (local times).
type DaySchedule struct {
	WorkingHours []MinuteRange
	Breaks       []MinuteRange
}

// WeekSchedule is a professional's current weekly schedule (by time.Weekday), the absences
// overlapping a period and when the profile was created (P-12 statistics: the available minutes
// of past periods use the current schedule, decision of the user 2026-11-27).
type WeekSchedule struct {
	Days      [7]DaySchedule
	Absences  []Interval
	CreatedAt time.Time
}

// Schedules reads the schedules of every professional profile of a business (any status) for the
// statistics. No authorization: callers check the caller's role first.
type Schedules interface {
	WeekSchedules(ctx context.Context, businessID uuid.UUID, from, to time.Time) (map[uuid.UUID]WeekSchedule, error)
}

// ErrProfessionalNotFound means there is no such professional in the business.
var ErrProfessionalNotFound = errors.New("professionals: professional not found")

// ActiveCounter counts the ACTIVE professional profiles of a business (the plans of ADR-0023
// bound them). Called with the caller's transaction in ctx it reads inside it. No authorization.
type ActiveCounter interface {
	ActiveProfessionals(ctx context.Context, businessID uuid.UUID) (int, error)
}

// PlanFitter makes a business fit a plan with fewer professionals (phase PG, PG-B3, ADR-0042):
// the profile of ownerID stays ACTIVE first, then the oldest, up to keep; the others become
// INACTIVE without losing their appointments. Returns how many changed. Call it with the
// caller's transaction in ctx (db.ContextWithTx).
type PlanFitter interface {
	FitProfessionals(ctx context.Context, businessID, ownerID uuid.UUID, keep int) (int, error)
}

// ProfessionalCounts are the professionals of every business (the administrator's metrics,
// ADR-0027); New are the profiles created in each period.
type ProfessionalCounts struct {
	Total, Active int
	New           []period.Count
}

// Counter counts the professionals of the platform.
type Counter interface {
	CountProfessionals(ctx context.Context, r period.Range) (ProfessionalCounts, error)
}
