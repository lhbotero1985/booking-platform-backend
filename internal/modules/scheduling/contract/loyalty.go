package contract

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// Errors of LoyaltyRewards.ReserveReward (FID-3, ADR-0043).
var (
	// ErrLoyaltyRewardUnavailable: the customer has no reward available in the business.
	ErrLoyaltyRewardUnavailable = errors.New("scheduling: no loyalty reward available")
	// ErrLoyaltyServiceNotEligible: the business's program does not give that service for free.
	ErrLoyaltyServiceNotEligible = errors.New("scheduling: the service cannot be booked with a loyalty reward")
)

// LoyaltyRewards reserves a reward of the loyalty program for the free appointment just booked
// (FID-3), inside the booking's transaction (ctx carries it): if it fails, the booking rolls back.
// The reward is spent when the appointment is completed and returned when it is canceled or
// marked as no-show (the EventListener of the loyalty module).
type LoyaltyRewards interface {
	ReserveReward(ctx context.Context, businessID, customerID, serviceID, appointmentID uuid.UUID) error
}
