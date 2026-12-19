package application

// The owner's figures of the loyalty program (FID-7, ADR-0043): totals since the program exists.

import (
	"context"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

// MetricsTx reads the figures.
type MetricsTx interface {
	LoyaltyMetrics(ctx context.Context, businessID uuid.UUID) (Metrics, error)
}

// Metrics are the loyalty figures of a business. Rewards by status add up to RewardsEarned.
// ReturningCustomers came back after their first stamp: two or more stamps from appointments, or
// a free service already used.
type Metrics struct {
	RewardsEarned, RewardsAvailable, RewardsReserved, RewardsRedeemed int
	AppointmentStamps                                                 int
	CustomersWithStamps, ReturningCustomers                           int
}

// Metrics returns the loyalty figures of the business to its OWNER.
func (s *Service) Metrics(ctx context.Context, p identity.Principal, businessID uuid.UUID) (Metrics, error) {
	if _, err := s.identity.RequireBusinessRole(ctx, p, businessID, identity.RolesOwner...); err != nil {
		return Metrics{}, err
	}
	var out Metrics
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		out, err = tx.LoyaltyMetrics(ctx, businessID)
		return err
	})
	return out, err
}
