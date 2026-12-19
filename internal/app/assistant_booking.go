package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	schedcontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
	scheddomain "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
)

// AssistantBooking carries out the proposals a customer accepted with a button in the WhatsApp
// assistant (BOT3) with the scheduling module, inside the assistant's transaction (ctx carries
// it). Scheduling's errors become the assistant's.
type AssistantBooking struct {
	Scheduling *schedapp.Service
}

var _ application.Booking = AssistantBooking{}

// Book implements application.Booking.
func (b AssistantBooking) Book(ctx context.Context, r application.BookingRequest) (uuid.UUID, error) {
	a, err := b.Scheduling.BookForAssistant(ctx, schedapp.AssistantBookingInput{
		BusinessID: r.BusinessID, ServiceID: r.ServiceID, ProfessionalID: r.ProfessionalID, Phone: r.Phone, Name: r.Name, Start: r.Start,
		UseLoyaltyReward: r.UseLoyaltyReward,
	})
	switch {
	case err == nil:
		return a.ID, nil
	case errors.Is(err, schedapp.ErrSlotUnavailable):
		return uuid.Nil, errors.Join(application.ErrSlotTaken, err)
	case errors.Is(err, schedapp.ErrTooManyActiveAppointments):
		return uuid.Nil, errors.Join(application.ErrTooManyAppointments, err)
	case errors.Is(err, schedapp.ErrNotFound), errors.Is(err, scheddomain.ErrOutsideBookingWindow),
		errors.Is(err, schedapp.ErrPlanAppointmentLimit):
		return uuid.Nil, errors.Join(application.ErrNotBookable, err)
	case errors.Is(err, schedapp.ErrLoyaltyRewardUnavailable), errors.Is(err, schedapp.ErrLoyaltyServiceNotEligible):
		return uuid.Nil, errors.Join(application.ErrRewardUnavailable, err)
	case errors.Is(err, schedapp.ErrInvalidCustomer):
		return uuid.Nil, errors.Join(application.ErrInvalidName, err)
	case errors.Is(err, schedapp.ErrBusy), errors.Is(err, schedapp.ErrCustomerPhoneTaken):
		// A busy agenda, or the number's customer record created at the same time: retry.
		return uuid.Nil, errors.Join(application.ErrBusy, err)
	}
	return uuid.Nil, err
}

// Cancel implements application.Booking with the customer's cut-off.
func (b AssistantBooking) Cancel(ctx context.Context, businessID, appointmentID uuid.UUID, phone string) error {
	if err := b.owned(ctx, businessID, appointmentID, phone); err != nil {
		return err
	}
	return changeError(b.Scheduling.CancelAsCustomer(ctx, businessID, appointmentID))
}

// Reschedule implements application.Booking with the customer's cut-off and limit of moves.
func (b AssistantBooking) Reschedule(ctx context.Context, businessID, appointmentID uuid.UUID, phone string, start time.Time) error {
	if err := b.owned(ctx, businessID, appointmentID, phone); err != nil {
		return err
	}
	return changeError(b.Scheduling.RescheduleAsCustomer(ctx, businessID, appointmentID, start))
}

// owned checks the appointment is an upcoming one of the number's customer in the business.
func (b AssistantBooking) owned(ctx context.Context, businessID, appointmentID uuid.UUID, phone string) error {
	c, err := b.Scheduling.CustomerForAssistant(ctx, businessID, phone)
	if errors.Is(err, schedapp.ErrCustomerNotFound) {
		return application.ErrNotFound
	}
	if err != nil {
		return err
	}
	for _, a := range c.Upcoming {
		if a.ID == appointmentID {
			return nil
		}
	}
	return application.ErrNotFound
}

func changeError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, schedcontract.ErrSlotUnavailable):
		return errors.Join(application.ErrSlotTaken, err)
	case errors.Is(err, schedcontract.ErrCutoffPassed):
		return errors.Join(application.ErrCutoffPassed, err)
	case errors.Is(err, schedcontract.ErrRescheduleLimit):
		return errors.Join(application.ErrRescheduleLimit, err)
	case errors.Is(err, schedcontract.ErrNotActive):
		return errors.Join(application.ErrNotChangeable, err)
	case errors.Is(err, schedcontract.ErrAppointmentNotFound):
		return errors.Join(application.ErrNotFound, err)
	case errors.Is(err, schedapp.ErrBusy):
		return errors.Join(application.ErrBusy, err)
	}
	return err
}
