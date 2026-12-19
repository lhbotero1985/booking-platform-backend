package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	loyaltyapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
)

// AssistantLoyalty is what the model of the WhatsApp assistant reads of the loyalty program
// (FID-6): the business's rule and the card of the customer who writes. Read-only; the free
// service is booked by scheduling, which reserves the reward.
type AssistantLoyalty struct {
	Loyalty *loyaltyapp.Service
}

var _ application.Loyalty = AssistantLoyalty{}

// Program implements application.Loyalty.
func (l AssistantLoyalty) Program(ctx context.Context, businessID uuid.UUID) (application.LoyaltyProgram, bool, error) {
	p, ok, err := l.Loyalty.ProgramOf(ctx, businessID)
	if err != nil || !ok {
		return application.LoyaltyProgram{}, false, err
	}
	return application.LoyaltyProgram{
		StampsRequired: p.StampsRequired, EarnServiceIDs: p.EarnServiceIDs, RewardServiceIDs: p.RewardServiceIDs, Active: p.Active,
	}, true, nil
}

// Card implements application.Loyalty.
func (l AssistantLoyalty) Card(ctx context.Context, businessID, customerID uuid.UUID) (application.LoyaltyCard, error) {
	c, err := l.Loyalty.CardOf(ctx, businessID, customerID)
	if err != nil {
		return application.LoyaltyCard{}, err
	}
	return application.LoyaltyCard{
		Stamps: c.Stamps, TotalStamps: c.TotalStamps, Available: c.Available, Reserved: c.Reserved, Redeemed: c.Redeemed,
	}, nil
}
