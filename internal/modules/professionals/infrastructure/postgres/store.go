// Package postgres implements the professionals application.Store (sqlc + pgx).
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
)

// Store implements application.Store.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore builds the store.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// WithinTx implements application.Store (fn gets a context carrying the transaction).
func (s *Store) WithinTx(ctx context.Context, fn func(ctx context.Context, tx application.Tx) error) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(db.ContextWithTx(ctx, tx), &txStore{tx: tx, q: sqlcgen.New(tx)})
	})
}

type txStore struct {
	tx pgx.Tx
	q  *sqlcgen.Queries
}

func (t *txStore) InsertProfessional(ctx context.Context, p domain.Professional) error {
	err := t.q.InsertProfessional(ctx, sqlcgen.InsertProfessionalParams{
		ID: p.ID, BusinessID: p.BusinessID, UserID: p.UserID, DisplayName: p.DisplayName, Bio: p.Bio,
		Status: string(p.Status), SortOrder: int32(p.SortOrder), CreatedAt: p.CreatedAt, //nolint:gosec // validated range
	})
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "professionals_business_user_unique" {
		return application.ErrAlreadyExists
	}
	return err
}

func (t *txStore) UpdateProfessional(ctx context.Context, p domain.Professional) error {
	return t.q.UpdateProfessional(ctx, sqlcgen.UpdateProfessionalParams{
		BusinessID: p.BusinessID, ID: p.ID, DisplayName: p.DisplayName, Bio: p.Bio, Status: string(p.Status),
		SortOrder: int32(p.SortOrder), UpdatedAt: p.UpdatedAt, //nolint:gosec // validated range
	})
}

func (t *txStore) ProfessionalByID(ctx context.Context, businessID, id uuid.UUID) (domain.Professional, error) {
	r, err := t.q.ProfessionalByID(ctx, sqlcgen.ProfessionalByIDParams{BusinessID: businessID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Professional{}, application.ErrNotFound
	}
	if err != nil {
		return domain.Professional{}, err
	}
	return toDomain(r)
}

func (t *txStore) ListProfessionals(ctx context.Context, businessID uuid.UUID) ([]domain.Professional, error) {
	rows, err := t.q.ListProfessionals(ctx, businessID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Professional, 0, len(rows))
	for _, r := range rows {
		p, err := toDomain(r)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (t *txStore) AppendAudit(ctx context.Context, e *audit.Entry) error {
	return audit.Append(ctx, t.tx, e)
}

func toDomain(r sqlcgen.Professional) (domain.Professional, error) {
	st, err := domain.ParseStatus(r.Status)
	if err != nil {
		return domain.Professional{}, fmt.Errorf("professional %s: %w", r.ID, err)
	}
	return domain.Professional{
		ID: r.ID, BusinessID: r.BusinessID, UserID: r.UserID, DisplayName: r.DisplayName, Bio: r.Bio,
		Status: st, SortOrder: int(r.SortOrder), CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt, PhotoKey: deref(r.PhotoKey),
	}, nil
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// DeactivateProfilesOf implements application.Tx (ADR-0029).
func (t *txStore) DeactivateProfilesOf(ctx context.Context, userID uuid.UUID, now time.Time) (map[uuid.UUID]uuid.UUID, error) {
	rows, err := t.q.DeactivateProfessionalsOfUser(ctx, sqlcgen.DeactivateProfessionalsOfUserParams{UserID: userID, UpdatedAt: now})
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]uuid.UUID, len(rows))
	for _, r := range rows {
		out[r.ID] = r.BusinessID
	}
	return out, nil
}

// DeactivateProfessionalsBeyond implements application.Tx (phase PG).
func (t *txStore) DeactivateProfessionalsBeyond(ctx context.Context, businessID, ownerID uuid.UUID, keep int, now time.Time) ([]uuid.UUID, error) {
	return t.q.DeactivateProfessionalsBeyond(ctx, sqlcgen.DeactivateProfessionalsBeyondParams{
		UpdatedAt: now, BusinessID: businessID, OwnerID: ownerID, Keep: int32(keep), //nolint:gosec // a plan's small limit
	})
}

// SetPhoto implements application.Tx ("" removes it).
func (t *txStore) SetPhoto(ctx context.Context, businessID, id uuid.UUID, key string, now time.Time) error {
	var k *string
	if key != "" {
		k = &key
	}
	return t.q.SetProfessionalPhoto(ctx, sqlcgen.SetProfessionalPhotoParams{PhotoKey: k, UpdatedAt: now, BusinessID: businessID, ID: id})
}

func (t *txStore) CountActiveProfessionals(ctx context.Context, businessID uuid.UUID) (int, error) {
	n, err := t.q.CountActiveProfessionals(ctx, businessID)
	return int(n), err
}

func (t *txStore) ActiveProfessionalsIn(ctx context.Context, businessIDs []uuid.UUID) ([]domain.Professional, error) {
	rows, err := t.q.ActiveProfessionalsIn(ctx, businessIDs)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Professional, 0, len(rows))
	for _, r := range rows {
		p, err := toDomain(r)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (t *txStore) ScheduledProfessionalsIn(ctx context.Context, businessIDs []uuid.UUID) ([]uuid.UUID, error) {
	return t.q.ScheduledProfessionalsIn(ctx, businessIDs)
}

// AnonymizeAccount turns the profiles of a deleted account into "Profesional anterior" (inactive,
// without photo, presentation, portfolio nor schedule), in the transaction ctx carries
// (ADR-0029, T3). It returns the keys of the images to delete after the commit.
func (s *Store) AnonymizeAccount(ctx context.Context, userID uuid.UUID, now time.Time) ([]string, error) {
	var keys []string
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		q := sqlcgen.New(tx)
		var err error
		if keys, err = q.ImageKeysOfAccount(ctx, userID); err != nil {
			return err
		}
		if err := q.DeletePortfolioOfAccount(ctx, userID); err != nil {
			return err
		}
		if err := q.DeleteBreaksOfAccount(ctx, userID); err != nil {
			return err
		}
		if err := q.DeleteWorkingHoursOfAccount(ctx, userID); err != nil {
			return err
		}
		return q.AnonymizeProfessionalsOfAccount(ctx, sqlcgen.AnonymizeProfessionalsOfAccountParams{UserID: userID, UpdatedAt: now})
	})
	return keys, err
}
