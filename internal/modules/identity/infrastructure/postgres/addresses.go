package postgres

// Addresses of an account (ADR-0030).

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
)

// WithinAddressTx implements application.AddressStore.
func (s *Store) WithinAddressTx(ctx context.Context, fn func(tx application.AddressTx) error) error {
	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return fn(&txStore{tx: tx, q: sqlcgen.New(tx), jobs: s.jobs})
	})
}

func (t *txStore) Addresses(ctx context.Context, userID uuid.UUID) ([]domain.Address, error) {
	rows, err := t.q.ListAddresses(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Address, 0, len(rows))
	for _, r := range rows {
		out = append(out, toAddress(sqlcgen.AddressByIDRow(r)))
	}
	return out, nil
}

func (t *txStore) AddressByID(ctx context.Context, userID, id uuid.UUID) (domain.Address, error) {
	r, err := t.q.AddressByID(ctx, sqlcgen.AddressByIDParams{UserID: userID, ID: id})
	if err != nil {
		return domain.Address{}, notFound(err)
	}
	return toAddress(r), nil
}

func (t *txStore) InsertAddress(ctx context.Context, a domain.Address) error {
	return kindTaken(t.q.InsertAddress(ctx, sqlcgen.InsertAddressParams{
		ID: a.ID, UserID: a.UserID, Kind: string(a.Kind), Label: a.Label, AddressLine: a.Line, Details: a.Details,
		Latitude: a.Latitude, Longitude: a.Longitude, PlaceID: optional(a.PlaceID), IsDefault: a.IsDefault, CreatedAt: a.CreatedAt,
	}))
}

func (t *txStore) UpdateAddress(ctx context.Context, a domain.Address) error {
	n, err := t.q.UpdateAddress(ctx, sqlcgen.UpdateAddressParams{
		UserID: a.UserID, ID: a.ID, Kind: string(a.Kind), Label: a.Label, AddressLine: a.Line, Details: a.Details,
		Latitude: a.Latitude, Longitude: a.Longitude, PlaceID: optional(a.PlaceID), UpdatedAt: a.UpdatedAt,
	})
	if err != nil {
		return kindTaken(err)
	}
	if n == 0 {
		return application.ErrNotFound
	}
	return nil
}

func (t *txStore) DeleteAddress(ctx context.Context, userID, id uuid.UUID) error {
	n, err := t.q.DeleteAddress(ctx, sqlcgen.DeleteAddressParams{UserID: userID, ID: id})
	if err != nil {
		return err
	}
	if n == 0 {
		return application.ErrNotFound
	}
	return nil
}

func (t *txStore) SetDefaultAddress(ctx context.Context, userID, id uuid.UUID, now time.Time) error {
	if err := t.q.ClearDefaultAddress(ctx, sqlcgen.ClearDefaultAddressParams{UserID: userID, UpdatedAt: now}); err != nil {
		return err
	}
	n, err := t.q.SetDefaultAddress(ctx, sqlcgen.SetDefaultAddressParams{UserID: userID, ID: id, UpdatedAt: now})
	if err != nil {
		return err
	}
	if n == 0 {
		return application.ErrNotFound
	}
	return nil
}

// kindTaken maps the one-HOME / one-WORK indexes to application.ErrAddressKindTaken.
func kindTaken(err error) error {
	if db.IsUniqueViolation(err) {
		switch db.ConstraintName(err) {
		case "customer_addresses_one_home", "customer_addresses_one_work":
			return application.ErrAddressKindTaken
		}
	}
	return err
}

func toAddress(r sqlcgen.AddressByIDRow) domain.Address {
	a := domain.Address{
		ID: r.ID, UserID: r.UserID, Kind: domain.AddressKind(r.Kind), Label: r.Label, Line: r.AddressLine,
		Details: r.Details, Latitude: r.Latitude, Longitude: r.Longitude, IsDefault: r.IsDefault,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
	if r.PlaceID != nil {
		a.PlaceID = *r.PlaceID
	}
	return a
}

var _ application.AddressStore = (*Store)(nil)
