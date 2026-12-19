package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/infrastructure/sqlcgen"
)

func (t *txStore) LockCard(ctx context.Context, businessID, customerID uuid.UUID, now time.Time) (domain.Card, error) {
	if err := t.q.EnsureCard(ctx, sqlcgen.EnsureCardParams{BusinessID: businessID, CustomerID: customerID, CreatedAt: now}); err != nil {
		return domain.Card{}, err
	}
	r, err := t.q.LockCard(ctx, sqlcgen.LockCardParams{BusinessID: businessID, CustomerID: customerID})
	if err != nil {
		return domain.Card{}, err
	}
	return domain.Card{
		BusinessID: r.BusinessID, CustomerID: r.CustomerID, Stamps: int(r.Stamps), TotalStamps: int(r.TotalStamps),
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}, nil
}

func (t *txStore) SaveCard(ctx context.Context, c domain.Card) error {
	return t.q.UpdateCard(ctx, sqlcgen.UpdateCardParams{
		BusinessID: c.BusinessID, CustomerID: c.CustomerID,
		Stamps: int32(c.Stamps), TotalStamps: int32(c.TotalStamps), //nolint:gosec // counts of one customer's services
		UpdatedAt: c.UpdatedAt,
	})
}

func (t *txStore) InsertAppointmentStamp(ctx context.Context, businessID, customerID, appointmentID uuid.UUID, now time.Time) (bool, error) {
	n, err := t.q.InsertAppointmentStamp(ctx, sqlcgen.InsertAppointmentStampParams{
		ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, CustomerID: customerID, AppointmentID: &appointmentID, CreatedAt: now,
	})
	return n == 1, err
}

func (t *txStore) InsertRewards(ctx context.Context, businessID, customerID uuid.UUID, n int, now time.Time) error {
	for range n {
		if err := t.q.InsertReward(ctx, sqlcgen.InsertRewardParams{ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, CustomerID: customerID, EarnedAt: now}); err != nil {
			return err
		}
	}
	return nil
}

func (t *txStore) CardsReaching(ctx context.Context, businessID uuid.UUID, required int) ([]uuid.UUID, error) {
	return t.q.CardsReaching(ctx, sqlcgen.CardsReachingParams{BusinessID: businessID, Required: int32(required)}) //nolint:gosec // 2–50
}

func (t *txStore) ReserveReward(ctx context.Context, businessID, customerID, appointmentID uuid.UUID, now time.Time) (bool, error) {
	n, err := t.q.ReserveReward(ctx, sqlcgen.ReserveRewardParams{BusinessID: businessID, CustomerID: customerID, AppointmentID: appointmentID, Now: now})
	return n == 1, err
}

func (t *txStore) RedeemReward(ctx context.Context, businessID, appointmentID uuid.UUID, now time.Time) (bool, error) {
	n, err := t.q.RedeemReward(ctx, sqlcgen.RedeemRewardParams{BusinessID: businessID, AppointmentID: appointmentID, Now: now})
	return n == 1, err
}

func (t *txStore) ReleaseReward(ctx context.Context, businessID, appointmentID uuid.UUID, now time.Time) error {
	_, err := t.q.ReleaseReward(ctx, sqlcgen.ReleaseRewardParams{BusinessID: businessID, AppointmentID: appointmentID, Now: now})
	return err
}
