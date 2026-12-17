package application

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
)

// AssistantCustomerAppointments bounds what the WhatsApp assistant reads of a customer.
const AssistantCustomerAppointments = 5

// AssistantCustomer is what the WhatsApp assistant knows of the customer who writes (BOT2,
// decision 14): the record of the business with that mobile and its next and last appointments.
type AssistantCustomer struct {
	Name string
	// Upcoming: start >= now, soonest first; Recent: the last ones before now, newest first.
	Upcoming, Recent []AgendaItem
}

// CustomerForAssistant returns the customer of the business whose mobile is phone (E.164) with
// up to AssistantCustomerAppointments upcoming and past appointments, ErrCustomerNotFound when
// the business has none. Internal: no principal (the WhatsApp number identifies the customer,
// decision 13); it never reads another business.
func (s *Service) CustomerForAssistant(ctx context.Context, businessID uuid.UUID, phone string) (AssistantCustomer, error) {
	roster, err := s.d.Professionals.Roster(ctx, businessID)
	if err != nil {
		return AssistantCustomer{}, err
	}
	names := map[uuid.UUID]string{}
	for _, r := range roster {
		names[r.ID] = r.DisplayName
	}
	now := s.d.Clock.Now()
	var out AssistantCustomer
	var upcoming, recent []domain.Appointment
	err = s.d.Store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		c, err := tx.CustomerByPhone(ctx, businessID, phone)
		if err != nil {
			return err
		}
		out.Name = c.FullName
		if upcoming, err = tx.BusinessCustomerAppointments(ctx, businessID, c.ID, nil, now, true, nil, AssistantCustomerAppointments); err != nil {
			return err
		}
		recent, err = tx.BusinessCustomerAppointments(ctx, businessID, c.ID, nil, now, false, nil, AssistantCustomerAppointments)
		return err
	})
	if errors.Is(err, ErrCustomerNotFound) {
		return AssistantCustomer{}, ErrCustomerNotFound
	}
	if err != nil {
		return AssistantCustomer{}, err
	}
	item := func(a domain.Appointment) AgendaItem {
		return AgendaItem{Appointment: a, ProfessionalName: names[a.ProfessionalID]}
	}
	for _, a := range upcoming {
		out.Upcoming = append(out.Upcoming, item(a))
	}
	for _, a := range recent {
		out.Recent = append(out.Recent, item(a))
	}
	return out, nil
}
