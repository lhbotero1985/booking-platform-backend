package app

import (
	"context"
	"errors"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	waitapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/application"
)

// AssistantWaitlist puts the customer of a WhatsApp number on the waitlist when they accept the
// assistant's proposal with the button (LE-5, ADR-0044): it finds or creates the business's
// customer of the number (scheduling) and joins the waitlist with source ASSISTANT, inside the
// assistant's transaction (ctx carries it). The waitlist's errors become the assistant's.
type AssistantWaitlist struct {
	Scheduling *schedapp.Service
	Waitlist   *waitapp.Service
}

var _ application.Waitlist = AssistantWaitlist{}

// Join implements application.Waitlist.
func (w AssistantWaitlist) Join(ctx context.Context, r application.WaitlistRequest) error {
	customer, err := w.Scheduling.CustomerForAssistantNumber(ctx, r.BusinessID, r.Phone, r.Name)
	switch {
	case errors.Is(err, schedapp.ErrInvalidCustomer):
		return errors.Join(application.ErrInvalidName, err)
	case errors.Is(err, schedapp.ErrNotFound):
		return errors.Join(application.ErrNotBookable, err)
	case errors.Is(err, schedapp.ErrCustomerPhoneTaken), errors.Is(err, schedapp.ErrBusy):
		return errors.Join(application.ErrBusy, err)
	case err != nil:
		return err
	}
	_, err = w.Waitlist.JoinForAssistant(ctx, waitapp.JoinInput{BusinessID: r.BusinessID, ServiceID: r.ServiceID,
		ProfessionalID: r.ProfessionalID, Date: r.Date, Window: r.Window, CustomerID: customer})
	var slots *waitapp.SlotsAvailableError
	var invalid *waitapp.ValidationError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &slots):
		return errors.Join(application.ErrWaitlistSlotsAvailable, err)
	case errors.Is(err, waitapp.ErrLimit):
		return errors.Join(application.ErrWaitlistLimit, err)
	case errors.Is(err, waitapp.ErrDuplicate):
		return errors.Join(application.ErrWaitlistDuplicate, err)
	case errors.Is(err, waitapp.ErrNotFound), errors.As(err, &invalid):
		return errors.Join(application.ErrNotBookable, err)
	}
	return err
}
