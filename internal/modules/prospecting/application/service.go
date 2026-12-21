package application

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// Config is how prospecting runs (ADR-0045).
type Config struct {
	// Configured: the Google Places key is set; without it the sweeps do not run.
	Configured bool
	// Cities are the keys of the cities swept (D1: first only Cali).
	Cities []string
	// BudgetMicros caps the estimated Google cost of a month in micro-USD (D6: 10 USD).
	BudgetMicros int64
	// Location is the time zone of the weekly sweep (America/Bogota).
	Location *time.Location
}

// Deps are the dependencies of the service.
type Deps struct {
	Store  Store
	Places Places // nil when not configured
	Booka  BookaBusinesses
	Authz  Authorizer
	Clock  clock.Clock
	Config Config
}

// Service implements the prospecting use cases.
type Service struct {
	store  Store
	places Places
	booka  BookaBusinesses
	authz  Authorizer
	clock  clock.Clock
	cfg    Config
}

// NewService builds the service.
func NewService(d Deps) *Service {
	if d.Clock == nil {
		d.Clock = clock.System{}
	}
	if d.Config.Location == nil {
		d.Config.Location = time.UTC
	}
	if d.Places == nil {
		d.Config.Configured = false
	}
	return &Service{store: d.Store, places: d.Places, booka: d.Booka, authz: d.Authz, clock: d.Clock, cfg: d.Config}
}

// Field error codes exposed in Problem.errors[].message.
const (
	CodeRequired        = "REQUIRED"
	CodeTooLong         = "TOO_LONG"
	CodeInvalidStatus   = "INVALID_STATUS"
	CodeInvalidAIUse    = "INVALID_AI_USE"
	CodeInvalidCity     = "INVALID_CITY"
	CodeInvalidCategory = "INVALID_CATEGORY"
	CodeInvalidSort     = "INVALID_SORT"
	CodeInvalidNumber   = "INVALID_NUMBER"
)

// FieldError is a validation failure on one input field.
type FieldError struct {
	Field string
	Code  string
}

// ValidationError groups every invalid field of a request.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for _, f := range e.Fields {
		parts = append(parts, f.Field+":"+f.Code)
	}
	return "prospecting: validation failed (" + strings.Join(parts, ", ") + ")"
}

func (e *ValidationError) add(field, code string) {
	e.Fields = append(e.Fields, FieldError{field, code})
}

func (e *ValidationError) orNil() error {
	if len(e.Fields) == 0 {
		return nil
	}
	return e
}

// staleSweep is how long a RUNNING sweep may last before it counts as dead.
const staleSweep = 3 * time.Hour

// refreshAfter is how old the details may be before opening the card asks Google again (D8).
const refreshAfter = 24 * time.Hour

// MaxNoteLength caps a note.
const MaxNoteLength = 2000

// --- Admin -----------------------------------------------------------------------------------

// Overview is the header of the Admin page.
type Overview struct {
	Configured   bool
	Cities       []string
	BudgetMicros int64
	// Month usage: Place Details calls and their estimated cost.
	MonthDetailCalls int
	MonthCostMicros  int64
	Totals           Totals
	LastSweep        *domain.Sweep
}

// Summary returns the figures and the state of the sweeps (PLATFORM_ADMIN).
func (s *Service) Summary(ctx context.Context, p identity.Principal) (Overview, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return Overview{}, err
	}
	out := Overview{Configured: s.cfg.Configured, Cities: s.cfg.Cities, BudgetMicros: s.cfg.BudgetMicros}
	err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		if out.Totals, err = tx.Totals(ctx); err != nil {
			return err
		}
		if out.MonthDetailCalls, err = tx.DetailCalls(ctx, monthOf(s.clock.Now())); err != nil {
			return err
		}
		out.LastSweep, err = tx.LastSweep(ctx)
		return err
	})
	out.MonthCostMicros = domain.MonthCostMicros(out.MonthDetailCalls)
	return out, err
}

// ListInput are the raw filters of the list.
type ListInput struct {
	City, Category, Status, Sort, Search string
	NoWebsite, WithPhone                 bool
	MinRating                            float64
	MinReviews, MinScore, Limit, Offset  int
}

// List returns a page of prospects and the total that match (PLATFORM_ADMIN).
func (s *Service) List(ctx context.Context, p identity.Principal, in ListInput) ([]domain.Prospect, int, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return nil, 0, err
	}
	f, err := parseFilter(in)
	if err != nil {
		return nil, 0, err
	}
	var items []domain.Prospect
	var total int
	err = s.store.WithinTx(ctx, func(tx Tx) (err error) {
		items, total, err = tx.ListProspects(ctx, f)
		return err
	})
	return items, total, err
}

func parseFilter(in ListInput) (Filter, error) {
	var verr ValidationError
	f := Filter{
		Category: in.Category, NoWebsite: in.NoWebsite, WithPhone: in.WithPhone, MinRating: in.MinRating,
		MinReviews: in.MinReviews, MinScore: in.MinScore, Search: strings.TrimSpace(in.Search),
		Sort: in.Sort, Limit: in.Limit, Offset: in.Offset,
	}
	if in.City != "" {
		c, err := domain.CityByKey(in.City)
		if err != nil {
			verr.add("city", CodeInvalidCity)
		}
		f.City = c.Key
	}
	if in.Category != "" {
		if _, ok := domain.CategoryByKey(in.Category); !ok {
			verr.add("category", CodeInvalidCategory)
		}
	}
	if in.Status != "" {
		st, err := domain.ParseStatus(in.Status)
		if err != nil {
			verr.add("status", CodeInvalidStatus)
		}
		f.Status = st
	}
	switch f.Sort {
	case "":
		f.Sort = SortScore
	case SortScore, SortReviews, SortRating, SortRecent:
	default:
		verr.add("sort", CodeInvalidSort)
	}
	if f.MinRating < 0 || f.MinRating > 5 {
		verr.add("minRating", CodeInvalidNumber)
	}
	if f.MinReviews < 0 {
		verr.add("minReviews", CodeInvalidNumber)
	}
	if f.MinScore < 0 || f.MinScore > 100 {
		verr.add("minScore", CodeInvalidNumber)
	}
	if utf8.RuneCountInString(f.Search) > 100 {
		verr.add("q", CodeTooLong)
	}
	if f.Limit <= 0 {
		f.Limit = 50
	}
	if f.Limit > 100 {
		verr.add("limit", CodeInvalidNumber)
	}
	if f.Offset < 0 {
		verr.add("offset", CodeInvalidNumber)
	}
	return f, verr.orNil()
}

// Card is a prospect with its notes.
type Card struct {
	Prospect domain.Prospect
	Notes    []Note
	// Refreshed reports whether opening it asked Google again for the details (D8).
	Refreshed bool
}

// Get opens the card of a prospect (PLATFORM_ADMIN, audited: it shows the phone). Details older
// than a day are asked again to Google when the budget allows; a failure keeps the stored ones.
func (s *Service) Get(ctx context.Context, p identity.Principal, id uuid.UUID) (Card, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return Card{}, err
	}
	var card Card
	err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		card.Prospect, err = tx.Prospect(ctx, id)
		return err
	})
	if err != nil {
		return Card{}, err
	}
	now := s.clock.Now()
	if pr := card.Prospect; s.cfg.Configured && (pr.DetailsAt == nil || now.Sub(*pr.DetailsAt) > refreshAfter) {
		if updated, ok := s.refresh(ctx, pr, now); ok {
			card.Prospect, card.Refreshed = updated, true
		}
	}
	err = s.store.WithinTx(ctx, func(tx Tx) (err error) {
		if card.Notes, err = tx.Notes(ctx, id); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.New(ctx, now, AuditProspectViewed, audit.Success).Actor(p.UserID).
			Resource("prospect", id.String()))
	})
	return card, err
}

// refresh asks Google for the details of one prospect within the budget.
func (s *Service) refresh(ctx context.Context, pr domain.Prospect, now time.Time) (domain.Prospect, bool) {
	month := monthOf(now)
	var calls int
	if err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		calls, err = tx.DetailCalls(ctx, month)
		return err
	}); err != nil || domain.DetailsAllowed(calls, s.cfg.BudgetMicros) < 1 {
		return pr, false
	}
	known, err := s.known(ctx)
	if err != nil {
		return pr, false
	}
	d, err := s.places.Details(ctx, pr.PlaceID)
	billed := err == nil || errors.Is(err, ErrPlaceNotFound)
	switch {
	case errors.Is(err, ErrPlaceNotFound):
		d = domain.Details{Name: pr.Details.Name, GoogleStatus: domain.GoogleClosedPermanently}
	case err != nil:
		return pr, false
	}
	pr.Apply(d, known.match(d, pr.City), now)
	if err := s.store.WithinTx(ctx, func(tx Tx) error {
		if billed {
			if err := tx.AddDetailCalls(ctx, month, 1); err != nil {
				return err
			}
		}
		return tx.SaveDetails(ctx, pr)
	}); err != nil {
		return pr, false
	}
	return pr, true
}

// UpdateInput changes what the administrator tracks of a prospect; nil fields stay.
type UpdateInput struct {
	Status *string
	AIUse  *string
}

// Update changes the status or the AI mark of a prospect (PLATFORM_ADMIN, audited).
func (s *Service) Update(ctx context.Context, p identity.Principal, id uuid.UUID, in UpdateInput) (domain.Prospect, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return domain.Prospect{}, err
	}
	var verr ValidationError
	var status domain.Status
	var ai domain.AIUse
	if in.Status != nil {
		var err error
		if status, err = domain.ParseStatus(*in.Status); err != nil {
			verr.add("status", CodeInvalidStatus)
		}
	}
	if in.AIUse != nil {
		var err error
		if ai, err = domain.ParseAIUse(*in.AIUse); err != nil {
			verr.add("aiUse", CodeInvalidAIUse)
		}
	}
	if err := verr.orNil(); err != nil {
		return domain.Prospect{}, err
	}
	var out domain.Prospect
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		pr, err := tx.ProspectForUpdate(ctx, id)
		if err != nil {
			return err
		}
		prevStatus, prevAI := pr.Status, pr.AIUse
		if in.Status != nil {
			pr.Status = status
		}
		if in.AIUse != nil {
			pr.AIUse = ai
		}
		out = pr
		if pr.Status == prevStatus && pr.AIUse == prevAI {
			return nil
		}
		now := s.clock.Now()
		pr.UpdatedAt, pr.UpdatedBy = now, &p.UserID
		if err := tx.UpdateTracking(ctx, pr); err != nil {
			return err
		}
		out = pr
		return tx.AppendAudit(ctx, audit.New(ctx, now, AuditProspectChange, audit.Success).Actor(p.UserID).
			Resource("prospect", id.String()).
			Meta("status", string(pr.Status)).Meta("previous_status", string(prevStatus)).
			Meta("ai_use", string(pr.AIUse)))
	})
	return out, err
}

// AddNote writes a note on a prospect (PLATFORM_ADMIN, audited without the text).
func (s *Service) AddNote(ctx context.Context, p identity.Principal, id uuid.UUID, body string) (Note, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return Note{}, err
	}
	body = strings.TrimSpace(body)
	var verr ValidationError
	switch {
	case body == "":
		verr.add("body", CodeRequired)
	case utf8.RuneCountInString(body) > MaxNoteLength:
		verr.add("body", CodeTooLong)
	}
	if err := verr.orNil(); err != nil {
		return Note{}, err
	}
	now := s.clock.Now()
	n := Note{ID: uuid.Must(uuid.NewV7()), ProspectID: id, Body: body, AuthorID: &p.UserID, CreatedAt: now}
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		if _, err := tx.Prospect(ctx, id); err != nil {
			return err
		}
		if err := tx.InsertNote(ctx, n); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.New(ctx, now, AuditNoteAdded, audit.Success).Actor(p.UserID).
			Resource("prospect", id.String()))
	})
	return n, err
}

// Sweeps lists the last sweeps (PLATFORM_ADMIN).
func (s *Service) Sweeps(ctx context.Context, p identity.Principal) ([]domain.Sweep, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return nil, err
	}
	var out []domain.Sweep
	err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		out, err = tx.ListSweeps(ctx, 20)
		return err
	})
	return out, err
}

// StartSweep starts a sweep from the Admin (PLATFORM_ADMIN, audited): ErrNotConfigured without a
// key, ErrSweepRunning when one is running.
func (s *Service) StartSweep(ctx context.Context, p identity.Principal) (domain.Sweep, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return domain.Sweep{}, err
	}
	return s.start(ctx, domain.TriggerManual, &p.UserID)
}

func (s *Service) start(ctx context.Context, trigger domain.SweepTrigger, by *uuid.UUID) (domain.Sweep, error) {
	if !s.cfg.Configured {
		return domain.Sweep{}, ErrNotConfigured
	}
	now := s.clock.Now()
	sw := domain.Sweep{
		ID: uuid.Must(uuid.NewV7()), Trigger: trigger, Status: domain.SweepRunning,
		Cities: s.cfg.Cities, StartedAt: now, StartedBy: by,
	}
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		if _, err := tx.FailStaleSweeps(ctx, now.Add(-staleSweep), now); err != nil {
			return err
		}
		if err := tx.InsertSweep(ctx, sw); err != nil {
			return err
		}
		if err := tx.EnqueueSweep(ctx, sw.ID); err != nil {
			return err
		}
		e := audit.New(ctx, now, AuditSweepStarted, audit.Success).Resource("prospect_sweep", sw.ID.String()).
			Meta("trigger", string(trigger)).Meta("cities", strings.Join(sw.Cities, ","))
		if by != nil {
			e.Actor(*by)
		}
		return tx.AppendAudit(ctx, e)
	})
	return sw, err
}

// --- helpers -----------------------------------------------------------------------------------

func monthOf(t time.Time) time.Time {
	t = t.UTC()
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// knownSet is the Booka businesses indexed for matching.
type knownSet struct {
	phones map[string]bool
	names  map[string]bool // normalized name + "|" + normalized city
}

func (s *Service) known(ctx context.Context) (knownSet, error) {
	k := knownSet{phones: map[string]bool{}, names: map[string]bool{}}
	if s.booka == nil {
		return k, nil
	}
	list, err := s.booka.KnownBusinesses(ctx)
	if err != nil {
		return k, err
	}
	for _, b := range list {
		if b.Phone != "" {
			k.phones[b.Phone] = true
		}
		if n := domain.NormalizeName(b.Name); n != "" {
			k.names[n+"|"+domain.NormalizeName(b.City)] = true
		}
	}
	return k, nil
}

// match reports whether a place is a Booka business: the same phone, or the same name in the
// same city.
func (k knownSet) match(d domain.Details, cityKey string) bool {
	if d.Phone != "" && k.phones[d.Phone] {
		return true
	}
	c, err := domain.CityByKey(cityKey)
	if err != nil {
		return false
	}
	n := domain.NormalizeName(d.Name)
	return n != "" && k.names[n+"|"+domain.NormalizeName(c.Name)]
}
