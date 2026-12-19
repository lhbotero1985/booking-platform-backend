// Package contract is what other modules see of the loyalty module (ADR-0043).
package contract

import (
	"context"

	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
)

// RewardListener hears of the rewards a completed appointment earns (FID-5: the notifications
// module tells the customer). It is called inside the appointment's transaction: an error rolls
// the change back. Rewards from a manual adjustment or from lowering the required stamps are not
// told.
type RewardListener interface {
	LoyaltyRewardEarned(ctx context.Context, e scheduling.AppointmentEvent) error
}
