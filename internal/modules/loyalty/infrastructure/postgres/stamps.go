package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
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

func (t *txStore) CardSummaries(ctx context.Context, customerIDs []uuid.UUID) ([]application.CardSummary, error) {
	rows, err := t.q.CardSummaries(ctx, customerIDs)
	if err != nil {
		return nil, err
	}
	out := make([]application.CardSummary, len(rows))
	for i, r := range rows {
		out[i] = application.CardSummary{
			BusinessID: r.BusinessID, CustomerID: r.CustomerID, Stamps: int(r.Stamps), TotalStamps: int(r.TotalStamps),
			Available: int(r.Available), Reserved: int(r.Reserved), Redeemed: int(r.Redeemed),
		}
	}
	return out, nil
}

func (t *txStore) StampHistory(ctx context.Context, businessID, customerID uuid.UUID, limit int) ([]application.Movement, error) {
	rows, err := t.q.StampHistory(ctx, sqlcgen.StampHistoryParams{BusinessID: businessID, CustomerID: customerID, MaxRows: int32(limit)}) //nolint:gosec // small constant
	if err != nil {
		return nil, err
	}
	out := make([]application.Movement, len(rows))
	for i, r := range rows {
		m := application.Movement{ID: r.ID, Delta: int(r.Delta), At: r.CreatedAt}
		if r.Reason != nil {
			m.Reason = *r.Reason
		}
		if r.AppointmentID != nil {
			m.AppointmentID = *r.AppointmentID
		}
		if r.CreatedBy != nil {
			m.By = *r.CreatedBy
		}
		out[i] = m
	}
	return out, nil
}

func (t *txStore) InsertManualStamp(ctx context.Context, businessID, customerID uuid.UUID, delta int, reason string, by uuid.UUID, now time.Time) error {
	return t.q.InsertManualStamp(ctx, sqlcgen.InsertManualStampParams{
		ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, CustomerID: customerID, Delta: int16(delta), //nolint:gosec // ±1
		Reason: &reason, CreatedBy: &by, CreatedAt: now,
	})
}

func (t *txStore) LoyaltyMetrics(ctx context.Context, businessID uuid.UUID) (application.Metrics, error) {
	r, err := t.q.LoyaltyMetrics(ctx, businessID)
	if err != nil {
		return application.Metrics{}, err
	}
	return application.Metrics{
		RewardsEarned: int(r.RewardsEarned), RewardsAvailable: int(r.RewardsAvailable), RewardsReserved: int(r.RewardsReserved),
		RewardsRedeemed: int(r.RewardsRedeemed), AppointmentStamps: int(r.AppointmentStamps),
		CustomersWithStamps: int(r.CustomersWithStamps), ReturningCustomers: int(r.ReturningCustomers),
	}, nil
}
