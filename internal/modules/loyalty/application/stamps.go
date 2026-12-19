package application

// Stamps (FID-2, ADR-0043): every appointment the staff completes adds a stamp to its customer's
// card, in the same transaction as the change (scheduling's event listener), when the program is
// active and the service earns. Reaching the required stamps creates a reward and the card starts
// again. Neither stamps nor rewards expire (D3).

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/domain"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
)

// StampsTx is the persistence of the cards, stamps and rewards (always scoped by business).
type StampsTx interface {
	// LockCard returns the customer's card, created empty if missing, locked until the end of the
	// transaction.
	LockCard(ctx context.Context, businessID, customerID uuid.UUID, now time.Time) (domain.Card, error)
	SaveCard(ctx context.Context, c domain.Card) error
	// InsertAppointmentStamp adds the stamp of a completed appointment; false when that
	// appointment already added one.
	InsertAppointmentStamp(ctx context.Context, businessID, customerID, appointmentID uuid.UUID, now time.Time) (bool, error)
	// InsertRewards creates n AVAILABLE rewards for the customer.
	InsertRewards(ctx context.Context, businessID, customerID uuid.UUID, n int, now time.Time) error
	// CardsReaching lists the customers whose card in progress has at least required stamps.
	CardsReaching(ctx context.Context, businessID uuid.UUID, required int) ([]uuid.UUID, error)
	// ReserveReward gives the customer's oldest AVAILABLE reward to the appointment (RESERVED);
	// false when there is none.
	ReserveReward(ctx context.Context, businessID, customerID, appointmentID uuid.UUID, now time.Time) (bool, error)
	// RedeemReward spends the reward RESERVED for the appointment; false when it has none.
	RedeemReward(ctx context.Context, businessID, appointmentID uuid.UUID, now time.Time) (bool, error)
	// ReleaseReward returns the reward RESERVED for the appointment (AVAILABLE again), if any.
	ReleaseReward(ctx context.Context, businessID, appointmentID uuid.UUID, now time.Time) error
}

// AppointmentEventRecorded implements scheduling.EventListener. Runs inside the appointment's
// transaction (ctx carries it): a completed appointment spends its reserved reward (a free
// appointment earns no stamp) or adds a stamp; a canceled one or a no-show returns its reward
// (D4).
func (s *Service) AppointmentEventRecorded(ctx context.Context, e scheduling.AppointmentEvent) error {
	switch e.Type {
	case scheduling.EventCancelled, scheduling.EventNoShow:
		return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
			return tx.ReleaseReward(ctx, e.BusinessID, e.AppointmentID, s.clock.Now())
		})
	case scheduling.EventCompleted:
	default:
		return nil
	}
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		if redeemed, err := tx.RedeemReward(ctx, e.BusinessID, e.AppointmentID, s.clock.Now()); err != nil || redeemed {
			return err
		}
		if e.CustomerID == uuid.Nil {
			return nil
		}
		prog, ok, err := tx.ProgramByBusiness(ctx, e.BusinessID)
		if err != nil || !ok || !prog.Earns(e.ServiceID) {
			return err
		}
		now := s.clock.Now()
		card, err := tx.LockCard(ctx, e.BusinessID, e.CustomerID, now)
		if err != nil {
			return err
		}
		added, err := tx.InsertAppointmentStamp(ctx, e.BusinessID, e.CustomerID, e.AppointmentID, now)
		if err != nil || !added {
			return err
		}
		n := card.AddStamp(prog.StampsRequired, now)
		if err := tx.SaveCard(ctx, card); err != nil {
			return err
		}
		if n == 0 {
			return nil
		}
		if err := tx.InsertRewards(ctx, e.BusinessID, e.CustomerID, n, now); err != nil || s.rewards == nil {
			return err
		}
		return s.rewards.LoyaltyRewardEarned(ctx, e)
	})
}

// settleCards turns into rewards the cards that reach the program's required stamps (after the
// OWNER lowers it), inside the caller's transaction.
func settleCards(ctx context.Context, tx Tx, prog domain.Program, now time.Time) error {
	customers, err := tx.CardsReaching(ctx, prog.BusinessID, prog.StampsRequired)
	if err != nil {
		return err
	}
	for _, id := range customers {
		card, err := tx.LockCard(ctx, prog.BusinessID, id, now)
		if err != nil {
			return err
		}
		n := card.Settle(prog.StampsRequired, now)
		if n == 0 {
			continue
		}
		if err := tx.SaveCard(ctx, card); err != nil {
			return err
		}
		if err := tx.InsertRewards(ctx, prog.BusinessID, id, n, now); err != nil {
			return err
		}
	}
	return nil
}

// ReserveReward implements scheduling.LoyaltyRewards (FID-3): the free appointment just booked
// takes the customer's oldest available reward, inside the booking's transaction. Errors:
// scheduling.ErrLoyaltyServiceNotEligible (no program or the service is not given for free),
// scheduling.ErrLoyaltyRewardUnavailable. A paused program still honors its rewards.
func (s *Service) ReserveReward(ctx context.Context, businessID, customerID, serviceID, appointmentID uuid.UUID) error {
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		prog, ok, err := tx.ProgramByBusiness(ctx, businessID)
		if err != nil {
			return err
		}
		if !ok || !prog.Rewards(serviceID) {
			return scheduling.ErrLoyaltyServiceNotEligible
		}
		now := s.clock.Now()
		// The card's lock serializes two bookings of the same customer: one reward, one booking.
		if _, err := tx.LockCard(ctx, businessID, customerID, now); err != nil {
			return err
		}
		reserved, err := tx.ReserveReward(ctx, businessID, customerID, appointmentID, now)
		if err != nil {
			return err
		}
		if !reserved {
			return scheduling.ErrLoyaltyRewardUnavailable
		}
		return nil
	})
}

var (
	_ scheduling.EventListener  = (*Service)(nil)
	_ scheduling.LoyaltyRewards = (*Service)(nil)
)
