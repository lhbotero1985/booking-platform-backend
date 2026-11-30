package application

// The owner's pause of a business (ADR-0029, task T1): its future appointments are canceled by
// the business, one by one through the usual cancellation (the appointment event and the message
// to its customer), and its staff cannot book nor move appointments until it is reactivated.

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
)

// ErrBusinessInactive means the owner paused the business; reactivate it first.
var ErrBusinessInactive = errors.New("scheduling: the business is inactive")

// PauseReason is the reason of the cancellations of a paused business (shown to the customers).
const PauseReason = "El negocio pausó sus reservas temporalmente"

// pauseHorizon bounds how far ahead the cancellation looks (beyond any booking window).
const pauseHorizon = 400 * 24 * time.Hour

// CancelFutureAppointments cancels the appointments of the business that have not started yet
// (the scheduling side of the pause, called by the businesses module after it paused the
// business; no authorization here: the caller checked the OWNER and its password). actorUserID
// is the OWNER, the author of the cancellations. It returns how many it canceled; repeating it
// finds nothing left.
func (s *Service) CancelFutureAppointments(ctx context.Context, businessID, actorUserID uuid.UUID) (int, error) {
	now := s.d.Clock.Now()
	who := actor{p: identity.Principal{UserID: actorUserID}, role: domain.ActorBusiness, businessID: businessID, staffRole: identity.RoleOwner}
	canceled := 0
	var after *Cursor
	for {
		var rows []domain.Appointment
		err := s.d.Store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
			rows, err = tx.AgendaAppointments(ctx, businessID, nil, now, now.Add(pauseHorizon), after, MaxPageSize)
			return err
		})
		if err != nil {
			return canceled, err
		}
		for _, a := range rows {
			if !a.Status.Occupies() || !a.Start.After(now) {
				continue
			}
			got, err := s.change(ctx, who, a.ID, ActionCancel, PauseReason)
			switch {
			case errors.Is(err, domain.ErrInvalidTransition), errors.Is(err, domain.ErrAlreadyStarted):
				continue // changed meanwhile (canceled or started): nothing to do
			case err != nil:
				return canceled, err
			case got.Status == domain.StatusCancelled:
				canceled++
			}
		}
		if len(rows) < MaxPageSize {
			return canceled, nil
		}
		last := rows[len(rows)-1]
		after = &Cursor{Start: last.Start, ID: last.ID}
	}
}

// AccountReason is the reason of the cancellations of a customer that deactivated its account.
const AccountReason = "El cliente desactivó su cuenta"

// CancelCustomerFutureAppointments cancels, as the customer and without the businesses'
// cut-offs, the appointments of an account that have not started (ADR-0029: the account
// deactivates itself; each business is told as usual). No authorization: the identity module
// checked the account's password. It returns how many it canceled; repeating it finds nothing.
func (s *Service) CancelCustomerFutureAppointments(ctx context.Context, userID uuid.UUID) (int, error) {
	now := s.d.Clock.Now()
	who := actor{p: identity.Principal{UserID: userID}, role: domain.ActorCustomer, noCutoff: true}
	canceled := 0
	var after *Cursor
	for {
		var rows []domain.Appointment
		err := s.d.Store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
			rows, err = tx.CustomerAppointments(ctx, userID, now, true, after, MaxPageSize)
			return err
		})
		if err != nil {
			return canceled, err
		}
		for _, a := range rows {
			if !a.Status.Occupies() || !a.Start.After(now) {
				continue
			}
			got, err := s.change(ctx, who, a.ID, ActionCancel, AccountReason)
			switch {
			case errors.Is(err, domain.ErrInvalidTransition), errors.Is(err, domain.ErrAlreadyStarted):
				continue
			case err != nil:
				return canceled, err
			case got.Status == domain.StatusCancelled:
				canceled++
			}
		}
		if len(rows) < MaxPageSize {
			return canceled, nil
		}
		last := rows[len(rows)-1]
		after = &Cursor{Start: last.Start, ID: last.ID}
	}
}
