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
}

// AppointmentEventRecorded implements scheduling.EventListener: a completed appointment adds a
// stamp. Runs inside the appointment's transaction (ctx carries it).
func (s *Service) AppointmentEventRecorded(ctx context.Context, e scheduling.AppointmentEvent) error {
	if e.Type != scheduling.EventCompleted || e.CustomerID == uuid.Nil {
		return nil
	}
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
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
		return tx.InsertRewards(ctx, e.BusinessID, e.CustomerID, n, now)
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

var _ scheduling.EventListener = (*Service)(nil)
