package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

// MaxFavorites is how many businesses one account may mark (ADR-0031): the list is answered
// whole, without pages.
const MaxFavorites = 100

// ErrFavoriteLimit is returned when the account already has MaxFavorites favorites.
var ErrFavoriteLimit = errors.New("businesses: favorite limit reached")

// FavoriteRow is a stored favorite with its business.
type FavoriteRow struct {
	Business    *domain.Business
	FavoritedAt time.Time
}

// Favorite is a favorite as the account sees it: Available is false while its business cannot be
// booked (paused, suspended, or its demo or paid period ended); it stays in the list.
type Favorite struct {
	FavoriteRow
	Available bool
}

// FavoritesTx is the persistence of the favorites (ADR-0031).
type FavoritesTx interface {
	// LockFavorites serializes the changes of one account's favorites.
	LockFavorites(ctx context.Context, userID uuid.UUID) error
	IsFavorite(ctx context.Context, userID, businessID uuid.UUID) (bool, error)
	CountFavorites(ctx context.Context, userID uuid.UUID) (int, error)
	// InsertFavorite does nothing when it already exists.
	InsertFavorite(ctx context.Context, userID, businessID uuid.UUID, now time.Time) error
	DeleteFavorite(ctx context.Context, userID, businessID uuid.UUID) error
	// Favorites lists up to limit favorites of the account, newest first.
	Favorites(ctx context.Context, userID uuid.UUID, limit int) ([]FavoriteRow, error)
	// CountFavoritesOfBusiness is how many accounts marked the business.
	CountFavoritesOfBusiness(ctx context.Context, businessID uuid.UUID) (int, error)
}

// AddFavorite marks a business customers can see (the public page's rules: ACTIVE and entitled)
// as a favorite of the account. Idempotent; ErrNotFound for any other business,
// ErrFavoriteLimit past MaxFavorites. Not audited (ADR-0031).
func (s *Service) AddFavorite(ctx context.Context, p identity.Principal, businessID uuid.UUID) error {
	if p.UserID == uuid.Nil {
		return ErrUnauthenticated
	}
	var b *domain.Business
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		b, err = tx.BusinessByID(ctx, businessID)
		return err
	})
	if err != nil {
		return err
	}
	if b.Status() != domain.StatusActive {
		return ErrNotFound
	}
	if ok, err := s.entitlements.Entitled(ctx, businessID); err != nil {
		return err
	} else if !ok {
		return ErrNotFound
	}
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		if err := tx.LockFavorites(ctx, p.UserID); err != nil {
			return err
		}
		if done, err := tx.IsFavorite(ctx, p.UserID, businessID); err != nil || done {
			return err
		}
		n, err := tx.CountFavorites(ctx, p.UserID)
		if err != nil {
			return err
		}
		if n >= MaxFavorites {
			return ErrFavoriteLimit
		}
		return tx.InsertFavorite(ctx, p.UserID, businessID, s.clock.Now())
	})
}

// RemoveFavorite unmarks a business; idempotent, whatever the business's state.
func (s *Service) RemoveFavorite(ctx context.Context, p identity.Principal, businessID uuid.UUID) error {
	if p.UserID == uuid.Nil {
		return ErrUnauthenticated
	}
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		return tx.DeleteFavorite(ctx, p.UserID, businessID)
	})
}

// ListFavorites returns the account's favorites, newest first, each one Available while its
// business can be booked.
func (s *Service) ListFavorites(ctx context.Context, p identity.Principal) ([]Favorite, error) {
	if p.UserID == uuid.Nil {
		return nil, ErrUnauthenticated
	}
	var rows []FavoriteRow
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		rows, err = tx.Favorites(ctx, p.UserID, MaxFavorites)
		return err
	})
	if err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.Business.ID()
	}
	entitled, err := s.entitlements.EntitledAmong(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make([]Favorite, len(rows))
	for i, r := range rows {
		out[i] = Favorite{FavoriteRow: r, Available: r.Business.Status() == domain.StatusActive && entitled[r.Business.ID()]}
	}
	return out, nil
}
