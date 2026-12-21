// Package application holds the prospecting use cases (ADR-0045): the weekly sweep of Google
// Places and what the platform administrator sees and does in the Admin.
//
// Rules (enforced by depguard): may import domain, the identity contract and platform packages
// (audit, clock); no HTTP, database drivers or River.
package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Errors of the use cases and the ports.
var (
	ErrNotFound      = errors.New("prospecting: not found")
	ErrNotConfigured = errors.New("prospecting: Google Places key not configured")
	ErrSweepRunning  = errors.New("prospecting: a sweep is already running")
	// ErrPlaceNotFound: Google no longer has the place.
	ErrPlaceNotFound = errors.New("prospecting: place not found on Google")
	// ErrQuota: Google refused for quota; the sweep stops and the next one continues.
	ErrQuota = errors.New("prospecting: Google Places quota exceeded")
	// ErrKeyRejected: the key is wrong, restricted or the API is not enabled.
	ErrKeyRejected = errors.New("prospecting: Google Places key rejected")
)

// Audited actions (audit_log.action).
const (
	AuditSweepStarted   = "admin.prospect_sweep_started"
	AuditProspectViewed = "admin.prospect_viewed"
	AuditProspectChange = "admin.prospect_updated"
	AuditNoteAdded      = "admin.prospect_note_added"
)

// SearchRequest is one page of a Text Search restricted to a rectangle.
type SearchRequest struct {
	Query     string
	Type      string
	Area      domain.Rect
	PageToken string
}

// SearchPage is what a Text Search page returned.
type SearchPage struct {
	IDs           []string
	NextPageToken string
}

// Places is Google Places API (New).
type Places interface {
	// SearchIDs returns up to 20 place IDs (free); NextPageToken is "" on the last page.
	SearchIDs(ctx context.Context, req SearchRequest) (SearchPage, error)
	// Details returns the data of a place (billed); ErrPlaceNotFound when Google lost it.
	Details(ctx context.Context, placeID string) (domain.Details, error)
}

// KnownBusiness is a Booka business, to hide the prospects that already are customers.
type KnownBusiness struct {
	Phone string // E.164
	Name  string
	City  string // city name
}

// BookaBusinesses lists the Booka businesses (implemented in internal/app).
type BookaBusinesses interface {
	KnownBusinesses(ctx context.Context) ([]KnownBusiness, error)
}

// Authorizer is the part of the identity contract these use cases need.
type Authorizer interface {
	RequirePlatformAdmin(ctx context.Context, p identity.Principal) error
}

// Store runs a unit of work in a database transaction.
type Store interface {
	WithinTx(ctx context.Context, fn func(tx Tx) error) error
}

// Note is a note of the administrator on a prospect.
type Note struct {
	ID         uuid.UUID
	ProspectID uuid.UUID
	Body       string
	AuthorID   *uuid.UUID
	CreatedAt  time.Time
}

// Filter selects the prospects of the list. Without Status, DO_NOT_CONTACT ones are left out.
// Prospects without details, closed for good or already in Booka never appear.
type Filter struct {
	City       string
	Category   string
	Status     domain.Status
	NoWebsite  bool // no website, or only a social network or WhatsApp link
	WithPhone  bool
	MinRating  float64
	MinReviews int
	MinScore   int
	Search     string // part of the name
	Sort       string // SortScore (default), SortReviews, SortRating, SortRecent
	Limit      int
	Offset     int
}

// Sorts of the list.
const (
	SortScore   = "score"
	SortReviews = "reviews"
	SortRating  = "rating"
	SortRecent  = "recent"
)

// Count is a number of prospects by a key.
type Count struct {
	Key   string
	Count int
}

// Totals are the figures of the prospects.
type Totals struct {
	Total          int // detailed, open and not in Booka
	Pending        int // waiting for details
	InBooka        int
	Closed         int
	NoWebsite      int
	WithPhone      int
	ScoreAtLeast80 int
	ByStatus       []Count
	ByCategory     []Count
	ByCity         []Count
}

// Tx is the persistence available inside a transaction.
type Tx interface {
	// Sweeps.
	InsertSweep(ctx context.Context, s domain.Sweep) error // ErrSweepRunning when one is running
	UpdateSweep(ctx context.Context, s domain.Sweep) error
	Sweep(ctx context.Context, id uuid.UUID) (domain.Sweep, error)
	ListSweeps(ctx context.Context, limit int) ([]domain.Sweep, error)
	LastSweep(ctx context.Context) (*domain.Sweep, error)
	SweepStartedSince(ctx context.Context, since time.Time) (bool, error)
	// FailStaleSweeps closes the RUNNING sweeps started before (a worker that died).
	FailStaleSweeps(ctx context.Context, before, now time.Time) (int, error)
	EnqueueSweep(ctx context.Context, sweepID uuid.UUID) error

	// Prospects.
	// UpsertSeen records a place the search returned; new reports whether it was unknown.
	UpsertSeen(ctx context.Context, id uuid.UUID, placeID, city, category string, now time.Time) (bool, error)
	PendingDetails(ctx context.Context, limit int) ([]domain.Prospect, error)
	CountPendingDetails(ctx context.Context) (int, error)
	SaveDetails(ctx context.Context, p domain.Prospect) error
	ListProspects(ctx context.Context, f Filter) ([]domain.Prospect, int, error)
	Prospect(ctx context.Context, id uuid.UUID) (domain.Prospect, error)
	ProspectForUpdate(ctx context.Context, id uuid.UUID) (domain.Prospect, error)
	UpdateTracking(ctx context.Context, p domain.Prospect) error
	InsertNote(ctx context.Context, n Note) error
	Notes(ctx context.Context, prospectID uuid.UUID) ([]Note, error)
	Totals(ctx context.Context) (Totals, error)

	// Usage of Google by month (first day of the month, UTC).
	AddDetailCalls(ctx context.Context, month time.Time, n int) error
	DetailCalls(ctx context.Context, month time.Time) (int, error)

	AppendAudit(ctx context.Context, e *audit.Entry) error
}
