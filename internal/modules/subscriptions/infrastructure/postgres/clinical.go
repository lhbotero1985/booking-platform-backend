package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/sqlcgen"
)

// The Booka Clínica product (C1.5, ADR-0034).

func (t *txStore) ClinicalProduct(ctx context.Context, businessID uuid.UUID, forUpdate bool) (domain.ClinicalProduct, error) {
	var (
		r   sqlcgen.ClinicalProductRow
		err error
	)
	if forUpdate {
		var u sqlcgen.ClinicalProductForUpdateRow
		u, err = t.q.ClinicalProductForUpdate(ctx, businessID)
		r = sqlcgen.ClinicalProductRow(u)
	} else {
		r, err = t.q.ClinicalProduct(ctx, businessID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ClinicalProduct{}, application.ErrNotFound
	}
	if err != nil {
		return domain.ClinicalProduct{}, err
	}
	c := domain.ClinicalProduct{
		BusinessID: r.BusinessID, Since: r.Since.UTC(), Included: r.Included, CreatedAt: r.CreatedAt.UTC(),
		UpdatedAt: r.UpdatedAt.UTC(), UpdatedBy: r.UpdatedBy,
	}
	if r.EndsAt != nil {
		e := r.EndsAt.UTC()
		c.EndsAt = &e
	}
	return c, nil
}

func (t *txStore) SaveClinicalProduct(ctx context.Context, c domain.ClinicalProduct) error {
	return t.q.SaveClinicalProduct(ctx, sqlcgen.SaveClinicalProductParams{
		BusinessID: c.BusinessID, Since: c.Since, EndsAt: c.EndsAt, Included: c.Included, UpdatedAt: c.UpdatedAt, UpdatedBy: c.UpdatedBy,
	})
}

func (t *txStore) MarkClinicalIncluded(ctx context.Context, businessID uuid.UUID, now time.Time) (bool, error) {
	n, err := t.q.MarkClinicalIncluded(ctx, sqlcgen.MarkClinicalIncludedParams{BusinessID: businessID, Now: now})
	return n > 0, err
}

func (t *txStore) ClinicalBusinessesAmong(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := t.q.ClinicalBusinessesAmong(ctx, ids)
	for _, id := range rows {
		out[id] = true
	}
	return out, err
}
