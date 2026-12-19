// Package postgres implements the loyalty application.Store (sqlc + pgx).
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
)

// Kinds of loyalty_program_services.
const (
	kindEarn   = "EARN"
	kindReward = "REWARD"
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

func (t *txStore) ProgramByBusiness(ctx context.Context, businessID uuid.UUID) (domain.Program, bool, error) {
	r, err := t.q.ProgramByBusiness(ctx, businessID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Program{}, false, nil
	}
	if err != nil {
		return domain.Program{}, false, err
	}
	p := domain.Program{
		BusinessID: r.BusinessID, StampsRequired: int(r.StampsRequired), Active: r.Active, ActivatedAt: r.ActivatedAt,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	rows, err := t.q.ProgramServices(ctx, businessID)
	if err != nil {
		return domain.Program{}, false, err
	}
	var earn, reward []uuid.UUID
	for _, s := range rows {
		switch s.Kind {
		case kindEarn:
			earn = append(earn, s.ServiceID)
		case kindReward:
			reward = append(reward, s.ServiceID)
		default:
			return domain.Program{}, false, fmt.Errorf("loyalty program %s: unknown kind %q", businessID, s.Kind)
		}
	}
	// A list emptied by deleted services stays a list (no service), never "every service".
	if !r.EarnAll {
		p.EarnServiceIDs = nonNil(earn)
	}
	if !r.RewardAll {
		p.RewardServiceIDs = nonNil(reward)
	}
	return p, true, nil
}

func (t *txStore) SaveProgram(ctx context.Context, p domain.Program) error {
	err := t.q.UpsertProgram(ctx, sqlcgen.UpsertProgramParams{
		BusinessID: p.BusinessID, StampsRequired: int16(p.StampsRequired), //nolint:gosec // validated range 2–50
		EarnAll: p.EarnServiceIDs == nil, RewardAll: p.RewardServiceIDs == nil, Active: p.Active, ActivatedAt: p.ActivatedAt,
		CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt,
	})
	if err != nil {
		return err
	}
	if err := t.q.DeleteProgramServices(ctx, p.BusinessID); err != nil {
		return err
	}
	for kind, ids := range map[string][]uuid.UUID{kindEarn: p.EarnServiceIDs, kindReward: p.RewardServiceIDs} {
		if len(ids) == 0 {
			continue
		}
		if err := t.q.InsertProgramServices(ctx, sqlcgen.InsertProgramServicesParams{BusinessID: p.BusinessID, Kind: kind, ServiceIds: ids}); err != nil {
			return err
		}
	}
	return nil
}

func (t *txStore) AppendAudit(ctx context.Context, e *audit.Entry) error {
	return audit.Append(ctx, t.tx, e)
}

func nonNil(ids []uuid.UUID) []uuid.UUID {
	if ids == nil {
		return []uuid.UUID{}
	}
	return ids
}
