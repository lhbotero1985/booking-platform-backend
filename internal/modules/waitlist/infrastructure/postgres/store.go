// Package postgres implements the waitlist application.Store (sqlc + pgx).
package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/riverqueue/river"
	"github.com/riverqueue/river/rivertype"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/infrastructure/worker"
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

// NewStore builds the store; jobs queues the searches (nil: none, for the account purge).
func NewStore(pool *pgxpool.Pool, jobs JobInserter) *Store { return &Store{pool: pool, jobs: jobs} }

// WithinTx implements application.Store, joining the transaction ctx carries (the appointment's,
// for its events).
func (s *Store) WithinTx(ctx context.Context, fn func(ctx context.Context, tx application.Tx) error) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(db.ContextWithTx(ctx, tx), &txStore{tx: tx, q: sqlcgen.New(tx), jobs: s.jobs})
	})
}

// AnonymizeAccount removes a deleted account from the waitlist (ADR-0029), inside the caller's
// transaction (ctx carries it).
func (s *Store) AnonymizeAccount(ctx context.Context, userID uuid.UUID) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		if err := q.DeleteOffersOfAccount(ctx, &userID); err != nil {
			return err
		}
		if err := q.DeleteEntriesOfAccount(ctx, &userID); err != nil {
			return err
		}
		return q.UnlinkEntriesOfAccount(ctx, &userID)
	})
}

type txStore struct {
	tx   pgx.Tx
	q    *sqlcgen.Queries
	jobs JobInserter
}

func ptr(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

func val(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.Nil
	}
	return *id
}

func date(t time.Time) pgtype.Date { return pgtype.Date{Time: t, Valid: true} }

func toEntry(r sqlcgen.WaitlistEntry) domain.Entry {
	e := domain.Entry{
		ID: r.ID, BusinessID: r.BusinessID, UserID: val(r.UserID), CustomerID: val(r.CustomerID), ServiceID: r.ServiceID,
		ProfessionalID: val(r.ProfessionalID), Date: r.LocalDate.Time.UTC(), Window: domain.Window(r.TimeWindow),
		From: r.WindowStartAt.UTC(), To: r.WindowEndAt.UTC(), Status: domain.Status(r.Status), Source: domain.Source(r.Source),
		CreatedBy: val(r.CreatedBy), AppointmentID: val(r.AppointmentID), CreatedAt: r.CreatedAt.UTC(), UpdatedAt: r.UpdatedAt.UTC(),
	}
	if r.ClosedAt != nil {
		t := r.ClosedAt.UTC()
		e.ClosedAt = &t
	}
	return e
}

func toEntries(rows []sqlcgen.WaitlistEntry) []domain.Entry {
	out := make([]domain.Entry, len(rows))
	for i, r := range rows {
		out[i] = toEntry(r)
	}
	return out
}

func toOffer(r sqlcgen.WaitlistOffer) domain.Offer {
	return domain.Offer{
		ID: r.ID, BusinessID: r.BusinessID, EntryID: r.EntryID, ProfessionalID: r.ProfessionalID,
		Start: r.StartAt.UTC(), CreatedAt: r.CreatedAt.UTC(),
	}
}

func (t *txStore) InsertEntry(ctx context.Context, e domain.Entry) error {
	return t.q.InsertEntry(ctx, sqlcgen.InsertEntryParams{
		ID: e.ID, BusinessID: e.BusinessID, UserID: ptr(e.UserID), CustomerID: ptr(e.CustomerID), ServiceID: e.ServiceID,
		ProfessionalID: ptr(e.ProfessionalID), LocalDate: date(e.Date), TimeWindow: string(e.Window),
		WindowStartAt: e.From, WindowEndAt: e.To, Status: string(e.Status), Source: string(e.Source),
		CreatedBy: ptr(e.CreatedBy), CreatedAt: e.CreatedAt, UpdatedAt: e.UpdatedAt,
	})
}

func one(r sqlcgen.WaitlistEntry, err error) (domain.Entry, bool, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Entry{}, false, nil
	}
	if err != nil {
		return domain.Entry{}, false, err
	}
	return toEntry(r), true, nil
}

func (t *txStore) Entry(ctx context.Context, businessID, id uuid.UUID) (domain.Entry, bool, error) {
	return one(t.q.EntryForUpdate(ctx, sqlcgen.EntryForUpdateParams{BusinessID: businessID, ID: id}))
}

func (t *txStore) EntryOfUser(ctx context.Context, userID, id uuid.UUID) (domain.Entry, bool, error) {
	return one(t.q.EntryOfUserForUpdate(ctx, sqlcgen.EntryOfUserForUpdateParams{UserID: &userID, ID: id}))
}

func (t *txStore) CloseEntry(ctx context.Context, e domain.Entry) error {
	return t.q.CloseEntry(ctx, sqlcgen.CloseEntryParams{
		Status: string(e.Status), AppointmentID: ptr(e.AppointmentID), ClosedAt: e.ClosedAt, UpdatedAt: e.UpdatedAt,
		BusinessID: e.BusinessID, ID: e.ID,
	})
}

func (t *txStore) ActiveOfCustomer(ctx context.Context, businessID, userID, customerID uuid.UUID) ([]domain.Entry, error) {
	rows, err := t.q.ActiveOfCustomer(ctx, sqlcgen.ActiveOfCustomerParams{BusinessID: businessID, UserID: ptr(userID), CustomerID: ptr(customerID)})
	return toEntries(rows), err
}

func (t *txStore) EntriesOfUser(ctx context.Context, userID uuid.UUID, limit int) ([]domain.Entry, error) {
	rows, err := t.q.EntriesOfUser(ctx, sqlcgen.EntriesOfUserParams{UserID: &userID, MaxRows: int32(limit)}) //nolint:gosec // small constant
	return toEntries(rows), err
}

func (t *txStore) DayEntries(ctx context.Context, businessID uuid.UUID, day time.Time) ([]domain.Entry, error) {
	rows, err := t.q.DayEntries(ctx, sqlcgen.DayEntriesParams{BusinessID: businessID, LocalDate: date(day)})
	return toEntries(rows), err
}

func (t *txStore) ActiveEntries(ctx context.Context, businessID uuid.UUID) ([]domain.Entry, error) {
	rows, err := t.q.ActiveEntries(ctx, businessID)
	return toEntries(rows), err
}

func (t *txStore) OffersOf(ctx context.Context, businessID uuid.UUID, entryIDs []uuid.UUID) ([]domain.Offer, error) {
	rows, err := t.q.OffersOf(ctx, sqlcgen.OffersOfParams{BusinessID: businessID, EntryIds: entryIDs})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Offer, len(rows))
	for i, r := range rows {
		out[i] = toOffer(r)
	}
	return out, nil
}

func (t *txStore) InsertOffer(ctx context.Context, o domain.Offer) (bool, error) {
	n, err := t.q.InsertOffer(ctx, sqlcgen.InsertOfferParams{
		ID: o.ID, BusinessID: o.BusinessID, EntryID: o.EntryID, ProfessionalID: o.ProfessionalID, StartAt: o.Start, CreatedAt: o.CreatedAt,
	})
	return n == 1, err
}

func (t *txStore) Offer(ctx context.Context, businessID, id uuid.UUID) (domain.Offer, domain.Entry, bool, error) {
	r, err := t.q.OfferWithEntry(ctx, sqlcgen.OfferWithEntryParams{BusinessID: businessID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Offer{}, domain.Entry{}, false, nil
	}
	if err != nil {
		return domain.Offer{}, domain.Entry{}, false, err
	}
	return toOffer(r.WaitlistOffer), toEntry(r.WaitlistEntry), true, nil
}

func (t *txStore) BookedBy(ctx context.Context, businessID, userID, customerID, serviceID uuid.UUID, start time.Time) ([]domain.Entry, error) {
	rows, err := t.q.BookedBy(ctx, sqlcgen.BookedByParams{
		BusinessID: businessID, ServiceID: serviceID, StartAt: start, UserID: ptr(userID), CustomerID: ptr(customerID),
	})
	return toEntries(rows), err
}

func (t *txStore) ExpireOver(ctx context.Context, now time.Time) (int, error) {
	n, err := t.q.ExpireOver(ctx, &now)
	return int(n), err
}

func (t *txStore) PurgeClosed(ctx context.Context, before time.Time) (int, error) {
	n, err := t.q.PurgeClosed(ctx, &before)
	return int(n), err
}

func (t *txStore) LockBusiness(ctx context.Context, businessID uuid.UUID) error {
	return t.q.LockBusiness(ctx, businessID.String())
}

func (t *txStore) EnqueueMatch(ctx context.Context, businessID uuid.UUID, at time.Time) error {
	if t.jobs == nil {
		return errors.New("waitlist: no job inserter")
	}
	args := worker.MatchArgs{BusinessID: businessID}
	opts := &river.InsertOpts{}
	if !at.IsZero() {
		args.Rerun, args.At = true, at.UTC().Truncate(time.Minute)
		opts.ScheduledAt = at
	}
	_, err := t.jobs.InsertTx(ctx, t.tx, args, opts)
	return err
}

func (t *txStore) Metrics(ctx context.Context, businessID uuid.UUID) (application.Metrics, error) {
	r, err := t.q.WaitlistMetrics(ctx, businessID)
	return application.Metrics{
		Entries: int(r.Entries), Active: int(r.Active), Notified: int(r.Notified), Booked: int(r.Booked),
		BookedAfterNotice: int(r.BookedAfterNotice), Expired: int(r.Expired), Canceled: int(r.Canceled),
	}, err
}

func (t *txStore) AppendAudit(ctx context.Context, e *audit.Entry) error {
	return audit.Append(ctx, t.tx, e)
}
