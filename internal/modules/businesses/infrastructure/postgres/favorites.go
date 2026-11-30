package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/infrastructure/sqlcgen"
)

// Favorites of an account (ADR-0031).

func (t *txStore) LockFavorites(ctx context.Context, userID uuid.UUID) error {
	return t.q.LockFavoritesOf(ctx, userID)
}

func (t *txStore) IsFavorite(ctx context.Context, userID, businessID uuid.UUID) (bool, error) {
	return t.q.IsFavorite(ctx, sqlcgen.IsFavoriteParams{UserID: userID, BusinessID: businessID})
}

func (t *txStore) CountFavorites(ctx context.Context, userID uuid.UUID) (int, error) {
	n, err := t.q.CountFavoritesOf(ctx, userID)
	return int(n), err
}

func (t *txStore) InsertFavorite(ctx context.Context, userID, businessID uuid.UUID, now time.Time) error {
	return t.q.InsertFavorite(ctx, sqlcgen.InsertFavoriteParams{UserID: userID, BusinessID: businessID, CreatedAt: now})
}

func (t *txStore) DeleteFavorite(ctx context.Context, userID, businessID uuid.UUID) error {
	return t.q.DeleteFavorite(ctx, sqlcgen.DeleteFavoriteParams{UserID: userID, BusinessID: businessID})
}

func (t *txStore) Favorites(ctx context.Context, userID uuid.UUID, limit int) ([]application.FavoriteRow, error) {
	rows, err := t.q.FavoritesOf(ctx, sqlcgen.FavoritesOfParams{UserID: userID, MaxRows: int32(limit)}) //nolint:gosec // bounded by the caller
	if err != nil {
		return nil, err
	}
	out := make([]application.FavoriteRow, 0, len(rows))
	for _, r := range rows {
		b, err := toDomain(sqlcgen.BusinessByIDRow{
			ID: r.ID, Name: r.Name, Slug: r.Slug, Status: r.Status, ContactPhone: r.ContactPhone, Description: r.Description,
			CountryCode: r.CountryCode, DivisionID: r.DivisionID, CityID: r.CityID, AddressLine: r.AddressLine,
			Latitude: r.Latitude, Longitude: r.Longitude, TimeZone: r.TimeZone, Currency: r.Currency,
			SlotIntervalMinutes: r.SlotIntervalMinutes, BufferMinutes: r.BufferMinutes, MinLeadMinutes: r.MinLeadMinutes,
			MaxAdvanceDays: r.MaxAdvanceDays, CancellationCutoffHours: r.CancellationCutoffHours,
			RescheduleCutoffHours: r.RescheduleCutoffHours, RequireCustomerConfirmation: r.RequireCustomerConfirmation,
			RemindersEnabled: r.RemindersEnabled, ReminderHoursBefore: r.ReminderHoursBefore,
			MaxCustomerReschedules: r.MaxCustomerReschedules, LogoKey: r.LogoKey, CoverKey: r.CoverKey,
			TypeKeys: r.TypeKeys, TypeNames: r.TypeNames, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, application.FavoriteRow{Business: b, FavoritedAt: r.FavoritedAt})
	}
	return out, nil
}

func (t *txStore) CountFavoritesOfBusiness(ctx context.Context, businessID uuid.UUID) (int, error) {
	n, err := t.q.CountFavoritesOfBusiness(ctx, businessID)
	return int(n), err
}
