// Package application holds the waitlist use cases (ADR-0044): customers join the waitlist of a
// day (LE-1), the staff sees and manages it (LE-4), free times are offered in waves (LE-2) and the
// owner sees its figures (LE-6).
//
// Rules (enforced by depguard): may import domain, the contracts of other modules and platform
// packages; no HTTP, database drivers or River.
package application

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
	waitlist "github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// Errors of the use cases.
var (
	// ErrNotFound: the business does not take bookings, or the service, professional, customer
	// or entry does not exist there (or is not the caller's).
	ErrNotFound = errors.New("waitlist: not found")
	// ErrPhoneRequired: the customer's account has no phone (as for a booking).
	ErrPhoneRequired = errors.New("waitlist: phone required")
	// ErrLimit: the customer already has MaxActivePerCustomer active entries in the business.
	ErrLimit = errors.New("waitlist: too many active entries")
	// ErrDuplicate: the customer already waits for that service, professional, day and window.
	ErrDuplicate = errors.New("waitlist: already waiting")
	// ErrNotActive: the entry already ended.
	ErrNotActive = errors.New("waitlist: entry not active")
)

// SlotsAvailableError means the day has free times that fit the request (D3): the customer books
// one instead.
type SlotsAvailableError struct{ Slots []domain.Slot }

func (e *SlotsAvailableError) Error() string { return "waitlist: free times available" }

// Field error codes.
const (
	CodeRequired   = "REQUIRED"
	CodeInvalid    = "INVALID"
	CodeOutOfRange = "DATE_OUT_OF_RANGE"
)

// FieldError is a validation failure on one input field.
type FieldError struct{ Field, Code string }

// ValidationError groups every invalid field of a request.
type ValidationError struct{ Fields []FieldError }

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for _, f := range e.Fields {
		parts = append(parts, f.Field+":"+f.Code)
	}
	return "waitlist: validation failed (" + strings.Join(parts, ", ") + ")"
}

func (e *ValidationError) add(field, code string) {
	e.Fields = append(e.Fields, FieldError{field, code})
}

func (e *ValidationError) orNil() error {
	if len(e.Fields) == 0 {
		return nil
	}
	slices.SortFunc(e.Fields, func(a, b FieldError) int { return strings.Compare(a.Field, b.Field) })
	return e
}

// Audited actions of the staff.
const (
	AuditEntryAdded   = "waitlist.entry_added"
	AuditEntryRemoved = "waitlist.entry_removed"
)

// Store runs a unit of work in a transaction.
type Store interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error
}

// Tx is the persistence available inside a transaction (always scoped by business, except the
// customer's own entries, scoped by account).
type Tx interface {
	InsertEntry(ctx context.Context, e domain.Entry) error
	// Entry locks and returns an entry of the business; false when absent.
	Entry(ctx context.Context, businessID, id uuid.UUID) (domain.Entry, bool, error)
	// EntryOfUser locks and returns an entry of the account; false when absent.
	EntryOfUser(ctx context.Context, userID, id uuid.UUID) (domain.Entry, bool, error)
	// CloseEntry stores the status, appointment and closing time of an entry.
	CloseEntry(ctx context.Context, e domain.Entry) error
	// ActiveOfCustomer lists the active entries of a customer in the business, by account or by
	// customer of the business (uuid.Nil: not matched).
	ActiveOfCustomer(ctx context.Context, businessID, userID, customerID uuid.UUID) ([]domain.Entry, error)
	// EntriesOfUser lists the active entries of the account in every business, newest first.
	EntriesOfUser(ctx context.Context, userID uuid.UUID, limit int) ([]domain.Entry, error)
	// DayEntries lists every entry of a local day of the business, in order of arrival.
	DayEntries(ctx context.Context, businessID uuid.UUID, date time.Time) ([]domain.Entry, error)
	// ActiveEntries lists the active entries of the business, in order of arrival.
	ActiveEntries(ctx context.Context, businessID uuid.UUID) ([]domain.Entry, error)
	// OffersOf lists the offers of the entries.
	OffersOf(ctx context.Context, businessID uuid.UUID, entryIDs []uuid.UUID) ([]domain.Offer, error)
	// InsertOffer reports false when that time was already offered to the entry.
	InsertOffer(ctx context.Context, o domain.Offer) (bool, error)
	// Offer returns an offer of the business with its entry; false when absent.
	Offer(ctx context.Context, businessID, id uuid.UUID) (domain.Offer, domain.Entry, bool, error)
	// BookedBy lists the active entries a new appointment fulfills: same business and service,
	// same account or customer, start inside the window.
	BookedBy(ctx context.Context, businessID, userID, customerID, serviceID uuid.UUID, start time.Time) ([]domain.Entry, error)
	// ExpireOver closes as EXPIRED the active entries whose window ended.
	ExpireOver(ctx context.Context, now time.Time) (int, error)
	// PurgeClosed deletes the entries closed before.
	PurgeClosed(ctx context.Context, before time.Time) (int, error)
	// LockBusiness serializes the offers of a business until commit.
	LockBusiness(ctx context.Context, businessID uuid.UUID) error
	// EnqueueMatch queues the search of free times of the business, due at at (zero: now).
	EnqueueMatch(ctx context.Context, businessID uuid.UUID, at time.Time) error
	Metrics(ctx context.Context, businessID uuid.UUID) (Metrics, error)
	AppendAudit(ctx context.Context, e *audit.Entry) error
}

// Identity is what this module needs from the identity contract.
type Identity interface {
	RequireBusinessRole(ctx context.Context, p identity.Principal, businessID uuid.UUID, allowed ...identity.Role) (identity.Role, error)
	CustomerProfile(ctx context.Context, userID uuid.UUID) (identity.Customer, error)
}

// Business is a business that takes bookings, as its public page shows it.
type Business struct {
	ID             uuid.UUID
	Name, Slug     string
	Location       *time.Location
	MaxAdvanceDays int
}

// Offering is what the business offers: its bookable services with who does each, and the names
// of its bookable professionals.
type Offering struct {
	Services      map[uuid.UUID]OfferedService
	Professionals map[uuid.UUID]string
}

// OfferedService is a bookable service.
type OfferedService struct {
	Name            string
	ProfessionalIDs []uuid.UUID
}

// Availability reads the public availability (the same engine as the business's page).
type Availability interface {
	// PublicBusiness returns ErrNotFound when the business does not take online bookings.
	PublicBusiness(ctx context.Context, businessID uuid.UUID) (Business, error)
	Offering(ctx context.Context, b Business) (Offering, error)
	// FreeStarts lists the free starts of a service with a professional on a local day (none
	// when the day is outside the business's horizon).
	FreeStarts(ctx context.Context, b Business, serviceID, professionalID uuid.UUID, date time.Time) ([]time.Time, error)
}

// Service implements the waitlist use cases.
type Service struct {
	store     Store
	identity  Identity
	customers scheduling.CustomerDirectory
	avail     Availability
	clock     clock.Clock
	// offers hears of every offer (LE-3: the notices); nil: nobody.
	offers waitlist.OfferListener
}

// Deps are the persistence and the contracts of other modules the use cases need.
type Deps struct {
	Store        Store
	Identity     Identity
	Customers    scheduling.CustomerDirectory
	Availability Availability
	Clock        clock.Clock // nil: the system clock
}

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	return &Service{store: d.Store, identity: d.Identity, customers: d.Customers, avail: d.Availability, clock: d.Clock}
}

// SetOfferListener links who is told of each offer (LE-3: the notifications). Wiring only,
// before serving.
func (s *Service) SetOfferListener(l waitlist.OfferListener) { s.offers = l }
