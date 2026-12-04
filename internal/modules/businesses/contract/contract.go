// Package contract is the public API of the businesses module for other modules (T5.5).
package contract

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrBusinessNotFound is returned when the business does not exist.
var ErrBusinessNotFound = errors.New("businesses: business not found")

// Currencies tells the ISO 4217 currency in which a business sets its prices. It performs no
// authorization: callers ask for a business the principal was already authorized for.
type Currencies interface {
	CurrencyOf(ctx context.Context, businessID uuid.UUID) (string, error)
}

// PublicDirectory resolves the slug of a business customers can see (ACTIVE and entitled, the
// same rules as the public detail) to its id; ErrBusinessNotFound otherwise.
type PublicDirectory interface {
	PublicBusinessID(ctx context.Context, slug string) (uuid.UUID, error)
}

// BookingPolicy is what the availability engine needs from a public business (T6.2).
type BookingPolicy struct {
	BusinessID          uuid.UUID
	TimeZone            string // IANA
	SlotIntervalMinutes int
	BufferMinutes       int
	MinLeadMinutes      int
	MaxAdvanceDays      int
	// Cut-offs for the customer to cancel or reschedule (T6.6).
	CancellationCutoffHours int
	RescheduleCutoffHours   int
	// MaxCustomerReschedules: times the customer may move one appointment; 0 = no limit (T7.8).
	MaxCustomerReschedules int
	// Reminder before each appointment (T7.4): on/off and how many hours before (1–72).
	RemindersEnabled    bool
	ReminderHoursBefore int
	// Inactive: the owner paused the business (ADR-0029); its staff cannot book nor move
	// appointments until it is reactivated.
	Inactive bool
}

// Pauses tells whether the owner paused a business (ADR-0029): the renewal does not charge it.
// An unknown business is not paused. No authorization (background jobs).
type Pauses interface {
	Inactive(ctx context.Context, businessID uuid.UUID) (bool, error)
}

// PublicBooking resolves the slug of a business customers can see (same rules as
// PublicDirectory) to its booking policy; ErrBusinessNotFound otherwise.
type PublicBooking interface {
	PublicBookingPolicy(ctx context.Context, slug string) (BookingPolicy, error)
	// PublicBookingPolicyOf is the same by id (T6.3: customers book by business id).
	PublicBookingPolicyOf(ctx context.Context, businessID uuid.UUID) (BookingPolicy, error)
	// BookingPolicyOf returns the policy of any existing business, without the public
	// visibility rules (T6.4: its staff books manually). No authorization: callers check the
	// caller's role first.
	BookingPolicyOf(ctx context.Context, businessID uuid.UUID) (BookingPolicy, error)
	// BusinessSummaries returns name, slug and time zone of existing businesses (T6.5: a
	// customer's appointments in every business); unknown ids are left out.
	BusinessSummaries(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]BusinessSummary, error)
}

// BusinessSummary identifies a business to its customers.
type BusinessSummary struct {
	ID       uuid.UUID
	Name     string
	Slug     string
	TimeZone string
	// Status of the business (ACTIVE, SUSPENDED…; P-1: the selector of its staff).
	Status string
	// Contact shown in the appointment emails (T7.6).
	AddressLine  string
	ContactPhone string   // E.164
	Latitude     *float64 // nil when the business has no coordinates
	Longitude    *float64
	// CreatedAt: its registration (the administrator's metrics, task M3).
	CreatedAt time.Time
}

// ClinicalProfile is what Booka Clinical a business brings by its types (CL3, ADR-0035): Kind is
// HEALTH (clinical records), AESTHETIC (aesthetic sheet) or "" (none); Profession is the one the
// type suggests ("" none).
type ClinicalProfile struct {
	Kind       string
	Profession string
}

// ClinicalProfiles tells the clinical profile of a business by its types. An unknown business has
// none. No authorization.
type ClinicalProfiles interface {
	ClinicalProfile(ctx context.Context, businessID uuid.UUID) (ClinicalProfile, error)
}
