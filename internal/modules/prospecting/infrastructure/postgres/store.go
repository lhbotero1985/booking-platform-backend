// Package postgres implements the prospecting application.Store on PostgreSQL (sqlc + pgx).
package postgres

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/infrastructure/worker"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
)

// JobInserter inserts River jobs inside a transaction.
type JobInserter interface {
	InsertTx(ctx context.Context, tx pgx.Tx, args river.JobArgs, opts *river.InsertOpts) (*rivertype.JobInsertResult, error)
}

// Store implements application.Store.
type Store struct {
	pool *pgxpool.Pool
	jobs JobInserter
}

// NewStore builds the store; jobs may be nil where no sweep is enqueued.
func NewStore(pool *pgxpool.Pool, jobs JobInserter) *Store { return &Store{pool: pool, jobs: jobs} }

// WithinTx implements application.Store.
func (s *Store) WithinTx(ctx context.Context, fn func(tx application.Tx) error) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(&txStore{tx: tx, q: sqlcgen.New(tx), jobs: s.jobs})
	})
}

type txStore struct {
	tx   pgx.Tx
	q    *sqlcgen.Queries
	jobs JobInserter
}

var _ application.Tx = (*txStore)(nil)

// --- sweeps --------------------------------------------------------------------------------------

func (t *txStore) InsertSweep(ctx context.Context, s domain.Sweep) error {
	err := t.q.InsertSweep(ctx, sqlcgen.InsertSweepParams{
		ID: s.ID, Trigger: string(s.Trigger), Status: string(s.Status), Cities: s.Cities, StartedAt: s.StartedAt, StartedBy: s.StartedBy,
	})
	if db.IsUniqueViolation(err) {
		return application.ErrSweepRunning
	}
	return err
}

func (t *txStore) UpdateSweep(ctx context.Context, s domain.Sweep) error {
	return t.q.UpdateSweep(ctx, sqlcgen.UpdateSweepParams{
		ID: s.ID, Status: string(s.Status), FinishedAt: s.FinishedAt, SearchCalls: i32(s.SearchCalls),
		DetailCalls: i32(s.DetailCalls), Found: i32(s.Found), NewPlaces: i32(s.NewPlaces), Detailed: i32(s.Detailed),
		Pending: i32(s.Pending), CostMicros: s.CostMicros, Error: s.Error,
	})
}

func (t *txStore) Sweep(ctx context.Context, id uuid.UUID) (domain.Sweep, error) {
	r, err := t.q.Sweep(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Sweep{}, application.ErrNotFound
	}
	return toSweep(r), err
}

func (t *txStore) ListSweeps(ctx context.Context, limit int) ([]domain.Sweep, error) {
	rows, err := t.q.ListSweeps(ctx, i32(limit))
	out := make([]domain.Sweep, 0, len(rows))
	for _, r := range rows {
		out = append(out, toSweep(r))
	}
	return out, err
}

func (t *txStore) LastSweep(ctx context.Context) (*domain.Sweep, error) {
	rows, err := t.q.ListSweeps(ctx, 1)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	s := toSweep(rows[0])
	return &s, nil
}

func (t *txStore) SweepStartedSince(ctx context.Context, since time.Time) (bool, error) {
	return t.q.SweepStartedSince(ctx, since)
}

func (t *txStore) FailStaleSweeps(ctx context.Context, before, now time.Time) (int, error) {
	n, err := t.q.FailStaleSweeps(ctx, sqlcgen.FailStaleSweepsParams{Now: &now, Before: before})
	return int(n), err
}

func (t *txStore) EnqueueSweep(ctx context.Context, sweepID uuid.UUID) error {
	if t.jobs == nil {
		return errors.New("prospecting: no job inserter")
	}
	_, err := t.jobs.InsertTx(ctx, t.tx, worker.SweepArgs{SweepID: sweepID}, nil)
	return err
}

func toSweep(r sqlcgen.ProspectSweep) domain.Sweep {
	return domain.Sweep{
		ID: r.ID, Trigger: domain.SweepTrigger(r.Trigger), Status: domain.SweepStatus(r.Status), Cities: r.Cities,
		StartedAt: r.StartedAt.UTC(), FinishedAt: utcPtr(r.FinishedAt), StartedBy: r.StartedBy,
		SearchCalls: int(r.SearchCalls), DetailCalls: int(r.DetailCalls), Found: int(r.Found), NewPlaces: int(r.NewPlaces),
		Detailed: int(r.Detailed), Pending: int(r.Pending), CostMicros: r.CostMicros, Error: r.Error,
	}
}

// --- prospects -------------------------------------------------------------------------------------

func (t *txStore) UpsertSeen(ctx context.Context, id uuid.UUID, placeID, city, category string, now time.Time) (bool, error) {
	return t.q.UpsertSeen(ctx, sqlcgen.UpsertSeenParams{ID: id, PlaceID: placeID, City: city, Category: category, Now: now})
}

func (t *txStore) PendingDetails(ctx context.Context, limit int) ([]domain.Prospect, error) {
	rows, err := t.q.PendingDetails(ctx, i32(limit))
	out := make([]domain.Prospect, 0, len(rows))
	for _, r := range rows {
		out = append(out, toProspect(r))
	}
	return out, err
}

func (t *txStore) CountPendingDetails(ctx context.Context) (int, error) {
	n, err := t.q.CountPendingDetails(ctx)
	return int(n), err
}

func (t *txStore) SaveDetails(ctx context.Context, p domain.Prospect) error {
	d := p.Details
	var phone *string
	if d.Phone != "" {
		phone = &d.Phone
	}
	var lat, lng *float64
	if d.Lat != 0 || d.Lng != 0 {
		lat, lng = &d.Lat, &d.Lng
	}
	reasons := p.Reasons
	if reasons == nil {
		reasons = []string{}
	}
	return t.q.SaveDetails(ctx, sqlcgen.SaveDetailsParams{
		ID: p.ID, Name: clip(d.Name, 300), Address: clip(d.Address, 500), Phone: phone, Website: clip(d.Website, 1000),
		WebsiteKind: string(p.WebsiteKind), RatingX10: i16(int(math.Round(min(max(d.Rating, 0), 5) * 10))),
		RatingsCount: i32(max(d.RatingsCount, 0)), HasHours: d.HasHours, GoogleStatus: clip(d.GoogleStatus, 50),
		MapsUrl: clip(d.MapsURL, 1000), PrimaryType: clip(d.PrimaryType, 100), Lat: lat, Lng: lng, InBooka: p.InBooka,
		Score: i16(p.Score), ScoreReasons: reasons, DetailsAt: p.DetailsAt,
	})
}

func (t *txStore) ListProspects(ctx context.Context, f application.Filter) ([]domain.Prospect, int, error) {
	rows, err := t.q.ListProspects(ctx, sqlcgen.ListProspectsParams{
		City: strPtr(f.City), Category: strPtr(f.Category), Status: strPtr(string(f.Status)),
		NoWebsite: f.NoWebsite, WithPhone: f.WithPhone, MinRatingX10: i16(int(math.Round(f.MinRating * 10))),
		MinReviews: i32(f.MinReviews), MinScore: i16(f.MinScore), Search: strPtr(f.Search), Sort: f.Sort,
		Lim: i32(f.Limit), Off: i32(f.Offset),
	})
	if err != nil {
		return nil, 0, err
	}
	out := make([]domain.Prospect, 0, len(rows))
	total := 0
	for _, r := range rows {
		total = int(r.Total)
		out = append(out, toProspect(sqlcgen.Prospect{
			ID: r.ID, PlaceID: r.PlaceID, City: r.City, Category: r.Category, Name: r.Name, Address: r.Address,
			Phone: r.Phone, Website: r.Website, WebsiteKind: r.WebsiteKind, RatingX10: r.RatingX10,
			RatingsCount: r.RatingsCount, HasHours: r.HasHours, GoogleStatus: r.GoogleStatus, MapsUrl: r.MapsUrl,
			PrimaryType: r.PrimaryType, Lat: r.Lat, Lng: r.Lng, InBooka: r.InBooka, Score: r.Score,
			ScoreReasons: r.ScoreReasons, Status: r.Status, AiUse: r.AiUse, FirstSeenAt: r.FirstSeenAt,
			LastSeenAt: r.LastSeenAt, DetailsAt: r.DetailsAt, UpdatedAt: r.UpdatedAt, UpdatedBy: r.UpdatedBy,
		}))
	}
	if len(rows) == 0 && f.Offset > 0 {
		// Past the last page the window function has no row to count on: count with the first page.
		f.Offset, f.Limit = 0, 1
		_, n, err := t.ListProspects(ctx, f)
		return out, n, err
	}
	return out, total, nil
}

func (t *txStore) Prospect(ctx context.Context, id uuid.UUID) (domain.Prospect, error) {
	r, err := t.q.Prospect(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Prospect{}, application.ErrNotFound
	}
	return toProspect(r), err
}

func (t *txStore) ProspectForUpdate(ctx context.Context, id uuid.UUID) (domain.Prospect, error) {
	r, err := t.q.ProspectForUpdate(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Prospect{}, application.ErrNotFound
	}
	return toProspect(r), err
}

func (t *txStore) UpdateTracking(ctx context.Context, p domain.Prospect) error {
	return t.q.UpdateTracking(ctx, sqlcgen.UpdateTrackingParams{
		ID: p.ID, Status: string(p.Status), AiUse: string(p.AIUse), UpdatedAt: p.UpdatedAt, UpdatedBy: p.UpdatedBy,
	})
}

func (t *txStore) InsertNote(ctx context.Context, n application.Note) error {
	return t.q.InsertNote(ctx, sqlcgen.InsertNoteParams{
		ID: n.ID, ProspectID: n.ProspectID, Body: n.Body, AuthorID: n.AuthorID, CreatedAt: n.CreatedAt,
	})
}

func (t *txStore) Notes(ctx context.Context, prospectID uuid.UUID) ([]application.Note, error) {
	rows, err := t.q.Notes(ctx, prospectID)
	out := make([]application.Note, 0, len(rows))
	for _, r := range rows {
		out = append(out, application.Note{ID: r.ID, ProspectID: r.ProspectID, Body: r.Body, AuthorID: r.AuthorID, CreatedAt: r.CreatedAt.UTC()})
	}
	return out, err
}

func (t *txStore) Totals(ctx context.Context) (application.Totals, error) {
	r, err := t.q.Totals(ctx)
	if err != nil {
		return application.Totals{}, err
	}
	out := application.Totals{
		Total: int(r.Total), Pending: int(r.Pending), InBooka: int(r.InBooka), Closed: int(r.Closed),
		NoWebsite: int(r.NoWebsite), WithPhone: int(r.WithPhone), ScoreAtLeast80: int(r.Score80),
	}
	byStatus, err := t.q.CountByStatus(ctx)
	if err != nil {
		return out, err
	}
	for _, c := range byStatus {
		out.ByStatus = append(out.ByStatus, application.Count{Key: c.Key, Count: int(c.N)})
	}
	byCategory, err := t.q.CountByCategory(ctx)
	if err != nil {
		return out, err
	}
	for _, c := range byCategory {
		out.ByCategory = append(out.ByCategory, application.Count{Key: c.Key, Count: int(c.N)})
	}
	byCity, err := t.q.CountByCity(ctx)
	if err != nil {
		return out, err
	}
	for _, c := range byCity {
		out.ByCity = append(out.ByCity, application.Count{Key: c.Key, Count: int(c.N)})
	}
	return out, nil
}

// --- usage -------------------------------------------------------------------------------------------

func (t *txStore) AddDetailCalls(ctx context.Context, month time.Time, n int) error {
	return t.q.AddDetailCalls(ctx, sqlcgen.AddDetailCallsParams{Month: pgDate(month), N: i32(n)})
}

func (t *txStore) DetailCalls(ctx context.Context, month time.Time) (int, error) {
	n, err := t.q.DetailCalls(ctx, pgDate(month))
	return int(n), err
}

func (t *txStore) AppendAudit(ctx context.Context, e *audit.Entry) error {
	return audit.Append(ctx, t.tx, e)
}

// --- helpers -----------------------------------------------------------------------------------------

func toProspect(r sqlcgen.Prospect) domain.Prospect {
	d := domain.Details{
		Name: r.Name, Address: r.Address, Website: r.Website, Rating: float64(r.RatingX10) / 10,
		RatingsCount: int(r.RatingsCount), HasHours: r.HasHours, GoogleStatus: r.GoogleStatus, MapsURL: r.MapsUrl,
		PrimaryType: r.PrimaryType,
	}
	if r.Phone != nil {
		d.Phone = *r.Phone
	}
	if r.Lat != nil && r.Lng != nil {
		d.Lat, d.Lng = *r.Lat, *r.Lng
	}
	return domain.Prospect{
		ID: r.ID, PlaceID: r.PlaceID, City: r.City, Category: r.Category, Details: d,
		WebsiteKind: domain.WebsiteKind(r.WebsiteKind), InBooka: r.InBooka, Score: int(r.Score), Reasons: r.ScoreReasons,
		Status: domain.Status(r.Status), AIUse: domain.AIUse(r.AiUse), FirstSeenAt: r.FirstSeenAt.UTC(),
		LastSeenAt: r.LastSeenAt.UTC(), DetailsAt: utcPtr(r.DetailsAt), UpdatedAt: r.UpdatedAt.UTC(), UpdatedBy: r.UpdatedBy,
	}
}

func pgDate(t time.Time) pgtype.Date {
	return pgtype.Date{Time: time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), Valid: true}
}

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func i16(n int) int16 {
	return int16(min(max(n, math.MinInt16), math.MaxInt16)) //nolint:gosec // clamped above
}

func i32(n int) int32 {
	return int32(min(max(n, math.MinInt32), math.MaxInt32)) //nolint:gosec // clamped above
}

// clip cuts a Google text to the column's sensible size (runes).
func clip(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}
