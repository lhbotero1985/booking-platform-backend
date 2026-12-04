package postgres

// Business types (2026-11-28).

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
)

// typeRefs pairs the keys and names the queries return (same order, active types only).
func typeRefs(keys, names []string) []domain.TypeRef {
	out := make([]domain.TypeRef, 0, len(keys))
	for i, k := range keys {
		if i < len(names) {
			out = append(out, domain.TypeRef{Key: k, Name: names[i]})
		}
	}
	return out
}

func toType(r sqlcgen.BusinessType) domain.BusinessType {
	t := domain.BusinessType{Key: r.Key, Name: r.Name, SortOrder: int(r.SortOrder), Active: r.Active, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt}
	if r.Clinical != nil {
		t.Clinical = *r.Clinical
	}
	if r.ClinicalProfession != nil {
		t.ClinicalProfession = *r.ClinicalProfession
	}
	return t
}

func orNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ClinicalProfile implements application.Tx (CL3): the clinical kind and suggested profession of
// a business by its types ("" when none).
func (t *txStore) ClinicalProfile(ctx context.Context, id uuid.UUID) (string, string, error) {
	rows, err := t.q.BusinessClinicalProfile(ctx, id)
	if err != nil || len(rows) == 0 {
		return "", "", err
	}
	return rows[0].Clinical, rows[0].ClinicalProfession, nil
}

func toTypes(rows []sqlcgen.BusinessType, err error) ([]domain.BusinessType, error) {
	if err != nil {
		return nil, err
	}
	out := make([]domain.BusinessType, 0, len(rows))
	for _, r := range rows {
		out = append(out, toType(r))
	}
	return out, nil
}

// SetTypes implements application.Tx.
func (t *txStore) SetTypes(ctx context.Context, id uuid.UUID, keys []string, now time.Time) error {
	if keys == nil {
		keys = []string{}
	}
	return t.q.SetBusinessTypes(ctx, sqlcgen.SetBusinessTypesParams{ID: id, TypeKeys: keys, UpdatedAt: now})
}

// BusinessTypes implements application.Tx.
func (t *txStore) BusinessTypes(ctx context.Context, onlyActive bool) ([]domain.BusinessType, error) {
	return toTypes(t.q.ListBusinessTypes(ctx, onlyActive))
}

// BusinessTypesByKeys implements application.Tx.
func (t *txStore) BusinessTypesByKeys(ctx context.Context, keys []string) ([]domain.BusinessType, error) {
	return toTypes(t.q.BusinessTypesByKeys(ctx, keys))
}

// InsertBusinessType implements application.Tx: ErrTypeExists for a taken key or name.
func (t *txStore) InsertBusinessType(ctx context.Context, bt domain.BusinessType) error {
	err := t.q.InsertBusinessType(ctx, sqlcgen.InsertBusinessTypeParams{
		Key: bt.Key, Name: bt.Name, SortOrder: int32(bt.SortOrder), Active: bt.Active, //nolint:gosec // 0-1000, validated
		Clinical: orNull(bt.Clinical), ClinicalProfession: orNull(bt.ClinicalProfession),
		CreatedAt: bt.CreatedAt, UpdatedAt: bt.UpdatedAt,
	})
	if db.IsUniqueViolation(err) {
		return application.ErrTypeExists
	}
	return err
}

// LockBusinessType implements application.Tx.
func (t *txStore) LockBusinessType(ctx context.Context, key string) (domain.BusinessType, error) {
	r, err := t.q.LockBusinessType(ctx, key)
	if err != nil {
		return domain.BusinessType{}, notFound(err)
	}
	return toType(r), nil
}

// UpdateBusinessType implements application.Tx: ErrTypeExists for a taken name.
func (t *txStore) UpdateBusinessType(ctx context.Context, bt domain.BusinessType) error {
	err := t.q.UpdateBusinessType(ctx, sqlcgen.UpdateBusinessTypeParams{
		Key: bt.Key, Name: bt.Name, SortOrder: int32(bt.SortOrder), Active: bt.Active, UpdatedAt: bt.UpdatedAt, //nolint:gosec // 0-1000, validated
		Clinical: orNull(bt.Clinical), ClinicalProfession: orNull(bt.ClinicalProfession),
	})
	if db.IsUniqueViolation(err) {
		return application.ErrTypeExists
	}
	return err
}
