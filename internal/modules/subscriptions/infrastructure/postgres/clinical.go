package postgres

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/sqlcgen"
)

// The Booka Clínica product (C1.5, ADR-0034).

func (t *txStore) ClinicalProduct(ctx context.Context, businessID uuid.UUID, forUpdate bool) (domain.ClinicalProduct, error) {
	var (
		r   sqlcgen.ClinicalProduct
		err error
	)
	if forUpdate {
		r, err = t.q.ClinicalProductForUpdate(ctx, businessID)
	} else {
		r, err = t.q.ClinicalProduct(ctx, businessID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ClinicalProduct{}, application.ErrNotFound
	}
	if err != nil {
		return domain.ClinicalProduct{}, err
	}
	return domain.ClinicalProduct{
		BusinessID: r.BusinessID, Since: r.Since.UTC(), EndsAt: r.EndsAt.UTC(), CreatedAt: r.CreatedAt.UTC(),
		UpdatedAt: r.UpdatedAt.UTC(), UpdatedBy: r.UpdatedBy,
	}, nil
}

func (t *txStore) SaveClinicalProduct(ctx context.Context, c domain.ClinicalProduct) error {
	return t.q.SaveClinicalProduct(ctx, sqlcgen.SaveClinicalProductParams{
		BusinessID: c.BusinessID, Since: c.Since, EndsAt: c.EndsAt, UpdatedAt: c.UpdatedAt, UpdatedBy: c.UpdatedBy,
	})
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
