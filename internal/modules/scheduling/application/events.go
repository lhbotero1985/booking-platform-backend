package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
)

// AddEventListener tells l of every recorded change of an appointment, inside its transaction
// (T7.1: the notifications module queues its messages there; FID-2: the loyalty module adds the
// stamps). Listeners are told in the order they were added. Call before serving.
func (s *Service) AddEventListener(l contract.EventListener) { s.events = append(s.events, l) }

// SetEventListener replaces every listener with l (tests that swap the listener).
func (s *Service) SetEventListener(l contract.EventListener) { s.events = []contract.EventListener{l} }

// record stores the event of a change and tells the listener, in the caller's transaction.
func (s *Service) record(ctx context.Context, tx Tx, a domain.Appointment, e domain.Event) error {
	if err := tx.InsertAppointmentEvent(ctx, a.BusinessID, a.ID, e); err != nil {
		return err
	}
	ev := contract.AppointmentEvent{
		ID: e.ID, BusinessID: a.BusinessID, AppointmentID: a.ID, Type: string(e.Type), ActorRole: string(e.ActorRole), Status: string(e.Status),
		ProfessionalID: e.ProfessionalID, Start: e.Start, CustomerPhone: a.Customer.Phone,
		CustomerHasAccount: a.Customer.UserID != uuid.Nil, At: e.At,
		CustomerID: a.Customer.CustomerID, ServiceID: a.Service.ServiceID, CustomerUserID: a.Customer.UserID,
	}
	for _, l := range s.events {
		if err := l.AppointmentEventRecorded(ctx, ev); err != nil {
			return err
		}
	}
	return nil
}

// AppointmentState implements contract.Appointments.
func (s *Service) AppointmentState(ctx context.Context, businessID, id uuid.UUID) (contract.AppointmentState, error) {
	var out contract.AppointmentState
	err := s.d.Store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		a, err := tx.AppointmentByID(ctx, id)
		if err != nil {
			return err
		}
		if a.BusinessID != businessID {
			return ErrAppointmentNotFound
		}
		out = contract.AppointmentState{
			ID: a.ID, BusinessID: a.BusinessID, ProfessionalID: a.ProfessionalID, Status: string(a.Status), Start: a.Start, Version: a.Version,
			CustomerName: a.Customer.Name, ServiceName: a.Service.Name, CancelReason: a.CancelReason, CustomerUserID: a.Customer.UserID,
			ServiceID: a.Service.ServiceID, CustomerReschedules: a.CustomerReschedules,
		}
		if a.Customer.CustomerID == uuid.Nil {
			return nil
		}
		c, err := tx.CustomerByID(ctx, a.BusinessID, a.Customer.CustomerID)
		if errors.Is(err, ErrCustomerNotFound) {
			return nil
		}
		out.CustomerEmail = c.Email
		return err
	})
	if err != nil {
		return out, contractError(err)
	}
	return out, s.describeState(ctx, &out)
}

// describeState adds the names of the business and the professional and the business's zone.
func (s *Service) describeState(ctx context.Context, st *contract.AppointmentState) error {
	if s.d.Businesses != nil {
		sums, err := s.d.Businesses.BusinessSummaries(ctx, []uuid.UUID{st.BusinessID})
		if err != nil {
			return err
		}
		b := sums[st.BusinessID]
		st.BusinessName, st.TimeZone, st.BusinessSlug = b.Name, b.TimeZone, b.Slug
		st.BusinessAddress, st.BusinessPhone, st.BusinessLatitude, st.BusinessLongitude = b.AddressLine, b.ContactPhone, b.Latitude, b.Longitude
	}
	if s.d.Professionals != nil {
		roster, err := s.d.Professionals.Roster(ctx, st.BusinessID)
		if err != nil {
			return err
		}
		for _, r := range roster {
			if r.ID == st.ProfessionalID {
				st.ProfessionalName = r.DisplayName
			}
		}
	}
	return nil
}

// AuthorizeAppointmentView implements contract.Appointments with the rule of History.
func (s *Service) AuthorizeAppointmentView(ctx context.Context, p identity.Principal, businessID, id uuid.UUID) error {
	_, err := s.History(ctx, p, businessID, id)
	return contractError(err)
}

func contractError(err error) error {
	if errors.Is(err, ErrAppointmentNotFound) {
		return errors.Join(contract.ErrAppointmentNotFound, err)
	}
	return err
}

// ConfirmAsCustomer implements contract.CustomerReplies.
func (s *Service) ConfirmAsCustomer(ctx context.Context, businessID, id uuid.UUID) error {
	_, err := s.change(ctx, actor{role: domain.ActorCustomer, businessID: businessID, onBehalf: true}, id, ActionConfirm, "")
	return replyError(err)
}

// CancelAsCustomer implements contract.CustomerReplies (with the customer's cut-off).
func (s *Service) CancelAsCustomer(ctx context.Context, businessID, id uuid.UUID) error {
	_, err := s.change(ctx, actor{role: domain.ActorCustomer, businessID: businessID, onBehalf: true}, id, ActionCancel, "")
	return replyError(err)
}

// RescheduleAsCustomer implements contract.CustomerReplies (T7.7).
func (s *Service) RescheduleAsCustomer(ctx context.Context, businessID, id uuid.UUID, start time.Time) error {
	_, err := s.move(ctx, actor{role: domain.ActorCustomer, businessID: businessID, onBehalf: true}, id, start, uuid.Nil)
	switch {
	case errors.Is(err, ErrSlotUnavailable), errors.Is(err, ErrAppointmentChanged):
		return errors.Join(contract.ErrSlotUnavailable, err)
	case errors.Is(err, ErrNotFound):
		return errors.Join(contract.ErrAppointmentNotFound, err)
	}
	return replyError(err)
}

func replyError(err error) error {
	switch {
	case errors.Is(err, domain.ErrCutoffPassed):
		return errors.Join(contract.ErrCutoffPassed, err)
	case errors.Is(err, domain.ErrRescheduleLimit):
		return errors.Join(contract.ErrRescheduleLimit, err)
	case errors.Is(err, domain.ErrInvalidTransition), errors.Is(err, domain.ErrAlreadyStarted):
		return errors.Join(contract.ErrNotActive, err)
	}
	return contractError(err)
}
