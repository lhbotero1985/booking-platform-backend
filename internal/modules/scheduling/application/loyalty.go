package application

// The free service of a loyalty reward (FID-3, ADR-0043): a booking may ask for it; the
// appointment costs 0 and the loyalty module reserves the reward in the same transaction.

import (
	"context"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
)

// Errors of a booking that asks for its loyalty reward.
var (
	ErrLoyaltyRewardUnavailable  = contract.ErrLoyaltyRewardUnavailable
	ErrLoyaltyServiceNotEligible = contract.ErrLoyaltyServiceNotEligible
)

// SetLoyaltyRewards enables booking with a loyalty reward. Call once, before serving.
func (s *Service) SetLoyaltyRewards(r contract.LoyaltyRewards) { s.rewards = r }

// snapshotFor is the service of a new appointment: free when it uses a loyalty reward.
func snapshotFor(svc domain.ServiceSnapshot, useReward bool) domain.ServiceSnapshot {
	if useReward {
		return svc.Free()
	}
	return svc
}

// reserveReward reserves the reward of a free appointment already inserted (same transaction).
func (s *Service) reserveReward(ctx context.Context, a domain.Appointment) error {
	if !a.Service.LoyaltyReward {
		return nil
	}
	if s.rewards == nil || a.Customer.CustomerID == uuid.Nil {
		return ErrLoyaltyRewardUnavailable
	}
	return s.rewards.ReserveReward(ctx, a.BusinessID, a.Customer.CustomerID, a.Service.ServiceID, a.ID)
}
