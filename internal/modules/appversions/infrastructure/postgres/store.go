// Package postgres implements the app versions application.Store on PostgreSQL (sqlc + pgx).
package postgres

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
)

// Store implements application.Store.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore builds the store.
func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// WithinTx implements application.Store.
func (s *Store) WithinTx(ctx context.Context, fn func(tx application.Tx) error) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(&txStore{tx: tx, q: sqlcgen.New(tx)})
	})
}

type txStore struct {
	tx pgx.Tx
	q  *sqlcgen.Queries
}

func (t *txStore) ListPolicies(ctx context.Context) ([]domain.Policy, error) {
	rows, err := t.q.ListAppVersions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Policy, 0, len(rows))
	for _, r := range rows {
		p, err := toPolicy(r)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

func (t *txStore) PolicyForUpdate(ctx context.Context, app domain.App, platform domain.Platform) (domain.Policy, error) {
	r, err := t.q.AppVersionForUpdate(ctx, sqlcgen.AppVersionForUpdateParams{App: string(app), Platform: string(platform)})
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Policy{}, application.ErrNotFound
	}
	if err != nil {
		return domain.Policy{}, err
	}
	return toPolicy(r)
}

func (t *txStore) SavePolicy(ctx context.Context, p domain.Policy) error {
	return t.q.UpsertAppVersion(ctx, sqlcgen.UpsertAppVersionParams{
		App: string(p.App), Platform: string(p.Platform), MinVersion: p.Min.String(),
		LatestVersion: p.Latest.String(), StoreUrl: p.StoreURL, UpdatedAt: p.UpdatedAt, UpdatedBy: p.UpdatedBy,
	})
}

func (t *txStore) AppendAudit(ctx context.Context, e *audit.Entry) error {
	return audit.Append(ctx, t.tx, e)
}

// toPolicy converts a row; the CHECK constraints guarantee valid values, so an error means the
// table was edited by hand.
func toPolicy(r sqlcgen.AppVersion) (domain.Policy, error) {
	app, err := domain.ParseApp(r.App)
	if err != nil {
		return domain.Policy{}, fmt.Errorf("app_versions row %s/%s: %w", r.App, r.Platform, err)
	}
	platform, err := domain.ParsePlatform(r.Platform)
	if err != nil {
		return domain.Policy{}, fmt.Errorf("app_versions row %s/%s: %w", r.App, r.Platform, err)
	}
	minimum, err := domain.ParseVersion(r.MinVersion)
	if err != nil {
		return domain.Policy{}, fmt.Errorf("app_versions row %s/%s min: %w", r.App, r.Platform, err)
	}
	latest, err := domain.ParseVersion(r.LatestVersion)
	if err != nil {
		return domain.Policy{}, fmt.Errorf("app_versions row %s/%s latest: %w", r.App, r.Platform, err)
	}
	return domain.Policy{
		App: app, Platform: platform, Min: minimum, Latest: latest, StoreURL: r.StoreUrl,
		UpdatedAt: r.UpdatedAt.UTC(), UpdatedBy: r.UpdatedBy,
	}, nil
}
