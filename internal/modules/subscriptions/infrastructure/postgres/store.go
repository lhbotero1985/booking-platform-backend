// Package postgres implements the subscriptions application.Store (sqlc + pgx). WithinTx joins
// the caller's transaction when the context carries one (db.ContextWithTx).
package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
)

// Store implements application.Store.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore builds the store.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

// WithinTx implements application.Store.
func (s *Store) WithinTx(ctx context.Context, fn func(ctx context.Context, tx application.Tx) error) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(db.ContextWithTx(ctx, tx), &txStore{tx: tx, q: sqlcgen.New(tx)})
	})
}

type txStore struct {
	tx pgx.Tx
	q  *sqlcgen.Queries
}

func (t *txStore) InsertSubscription(ctx context.Context, s domain.Subscription) error {
	return t.q.InsertSubscription(ctx, sqlcgen.InsertSubscriptionParams{
		BusinessID: s.BusinessID, Status: string(s.Status), TrialEndsAt: s.TrialEndsAt, ExpiredAt: s.ExpiredAt,
		PlanKey: planKey(s.PlanKey), TrialOwnerID: s.TrialOwnerID, CreatedAt: s.CreatedAt,
	})
}

func (t *txStore) SubscriptionByBusiness(ctx context.Context, businessID uuid.UUID, forUpdate bool) (domain.Subscription, error) {
	var r sqlcgen.SubscriptionByBusinessRow
	var err error
	if forUpdate {
		var u sqlcgen.SubscriptionByBusinessForUpdateRow
		u, err = t.q.SubscriptionByBusinessForUpdate(ctx, businessID)
		r = sqlcgen.SubscriptionByBusinessRow(u)
	} else {
		r, err = t.q.SubscriptionByBusiness(ctx, businessID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Subscription{}, application.ErrNotFound
	}
	if err != nil {
		return domain.Subscription{}, err
	}
	return toDomain(r)
}

func (t *txStore) SubscriptionsOf(ctx context.Context, businessIDs []uuid.UUID) ([]domain.Subscription, error) {
	rows, err := t.q.SubscriptionsOf(ctx, businessIDs)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Subscription, 0, len(rows))
	for _, r := range rows {
		sub, err := toDomain(sqlcgen.SubscriptionByBusinessRow(r))
		if err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, nil
}

func toDomain(r sqlcgen.SubscriptionByBusinessRow) (domain.Subscription, error) {
	st, err := domain.ParseStatus(r.Status)
	if err != nil {
		return domain.Subscription{}, fmt.Errorf("subscription %s: %w", r.BusinessID, err)
	}
	sub := domain.Subscription{
		BusinessID: r.BusinessID, Status: st, TrialEndsAt: r.TrialEndsAt, ExpiredAt: r.ExpiredAt,
		TrialOwnerID: r.TrialOwnerID, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.PlanKey != nil {
		sub.PlanKey = *r.PlanKey
	}
	return sub, nil
}

func planKey(k string) *string {
	if k == "" {
		return nil
	}
	return &k
}

func (t *txStore) UpdateSubscription(ctx context.Context, s domain.Subscription) error {
	return t.q.UpdateSubscription(ctx, sqlcgen.UpdateSubscriptionParams{
		BusinessID: s.BusinessID, Status: string(s.Status), TrialEndsAt: s.TrialEndsAt, ExpiredAt: s.ExpiredAt,
		PlanKey: planKey(s.PlanKey), UpdatedAt: s.UpdatedAt,
	})
}

func (t *txStore) LockOwnerTrial(ctx context.Context, ownerID uuid.UUID) error {
	return t.q.LockOwnerTrial(ctx, ownerID)
}

func (t *txStore) OwnerHadTrial(ctx context.Context, ownerID uuid.UUID) (bool, error) {
	return t.q.OwnerHadTrial(ctx, &ownerID)
}

func (t *txStore) Plans(ctx context.Context, onlyActive bool) ([]domain.Plan, error) {
	rows, err := t.q.ListPlans(ctx, onlyActive)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Plan, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPlan(r))
	}
	return out, nil
}

func (t *txStore) PlanByKey(ctx context.Context, key string, forUpdate bool) (domain.Plan, error) {
	var r sqlcgen.Plan
	var err error
	if forUpdate {
		r, err = t.q.PlanByKeyForUpdate(ctx, key)
	} else {
		r, err = t.q.PlanByKey(ctx, key)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Plan{}, application.ErrPlanNotFound
	}
	if err != nil {
		return domain.Plan{}, err
	}
	return toPlan(r), nil
}

func (t *txStore) UpdatePlan(ctx context.Context, p domain.Plan) error {
	var limit *int32
	if p.MaxProfessionals != nil {
		n := int32(*p.MaxProfessionals) //nolint:gosec // bounded by domain.MaxPlanProfessionals
		limit = &n
	}
	err := t.q.UpdatePlan(ctx, sqlcgen.UpdatePlanParams{
		Key: p.Key, Name: p.Name, MaxProfessionals: limit, MonthlyPriceMinor: p.MonthlyPrice,
		AnnualPriceMinor: p.AnnualPrice, SortOrder: int32(p.SortOrder), Active: p.Active, UpdatedAt: p.UpdatedAt, //nolint:gosec // 0..1000
	})
	if db.IsUniqueViolation(err) {
		return application.ErrPlanNameTaken
	}
	return err
}

func toPlan(r sqlcgen.Plan) domain.Plan {
	p := domain.Plan{
		Key: r.Key, Name: r.Name, MonthlyPrice: r.MonthlyPriceMinor, AnnualPrice: r.AnnualPriceMinor,
		Currency: r.Currency, SortOrder: int(r.SortOrder), Active: r.Active, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.MaxProfessionals != nil {
		n := int(*r.MaxProfessionals)
		p.MaxProfessionals = &n
	}
	return p
}

func (t *txStore) ExpireDueTrials(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error) {
	return t.q.ExpireDueTrials(ctx, sqlcgen.ExpireDueTrialsParams{Now: now, MaxRows: int32(limit)}) //nolint:gosec // small constant
}

func (t *txStore) AppendAudit(ctx context.Context, e *audit.Entry) error {
	return audit.Append(ctx, t.tx, e)
}
