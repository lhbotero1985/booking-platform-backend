package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	businesses "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
)

// AssistantCustomerAppointments bounds what the WhatsApp assistant reads of a customer.
const AssistantCustomerAppointments = 5

// AssistantCustomer is what the WhatsApp assistant knows of the customer who writes (BOT2,
// decision 14): the record of the business with that mobile and its next and last appointments.
type AssistantCustomer struct {
	// ID is the business's customer record (FID-6: its loyalty card).
	ID   uuid.UUID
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
		out.ID, out.Name = c.ID, c.FullName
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

// AssistantBookingInput is a proposal of the WhatsApp assistant that the customer accepted with
// its button (BOT3). Phone is the WhatsApp number (E.164); Name is used only when the business
// has no customer with that mobile yet.
type AssistantBookingInput struct {
	BusinessID, ServiceID, ProfessionalID uuid.UUID
	Phone, Name                           string
	Start                                 time.Time
	// UseLoyaltyReward books the service for free with a reward of the customer (FID-6).
	UseLoyaltyReward bool
}

// BookForAssistant creates a PENDING_CONFIRMATION appointment for the customer of a WhatsApp
// number, with the rules of a booking from the app (ADR-0039 §4): public business, bookable
// service and professional, a start offered by the engine under the agenda's lock (ADR-0004) and
// the cap of active appointments, counted by mobile. The business's customer with that mobile is
// used, or created (CreatedVia ASSISTANT). The history records the CUSTOMER actor without a user.
// Internal: no principal; the caller proved the customer pressed the button of the proposal sent
// to that number. Runs inside the caller's transaction when ctx carries one. Errors: ErrNotFound,
// domain.ErrOutsideBookingWindow, ErrSlotUnavailable, ErrTooManyActiveAppointments,
// ErrInvalidCustomer, ErrCustomerPhoneTaken (a concurrent record), ErrBusy and, with a reward,
// ErrLoyaltyRewardUnavailable or ErrLoyaltyServiceNotEligible.
func (s *Service) BookForAssistant(ctx context.Context, in AssistantBookingInput) (domain.Appointment, error) {
	phone, err := domain.ParsePhone(in.Phone)
	if err != nil {
		return domain.Appointment{}, ErrInvalidCustomer
	}
	pol, err := s.d.Businesses.PublicBookingPolicyOf(ctx, in.BusinessID)
	if errors.Is(err, businesses.ErrBusinessNotFound) {
		return domain.Appointment{}, ErrNotFound
	}
	if err != nil {
		return domain.Appointment{}, err
	}
	loc, err := location(pol)
	if err != nil {
		return domain.Appointment{}, err
	}
	limit, err := s.onlineCap(ctx, pol.BusinessID)
	if err != nil {
		return domain.Appointment{}, err
	}
	var out domain.Appointment
	err = s.d.Store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		if err := tx.SetBookingTimeouts(ctx); err != nil {
			return err
		}
		now := s.d.Clock.Now()
		if err := tx.LockPhoneBookings(ctx, pol.BusinessID, phone); err != nil {
			return err
		}
		active, err := tx.ActiveFutureAppointmentsOfPhone(ctx, pol.BusinessID, phone, now)
		if err != nil {
			return err
		}
		if active >= MaxActiveAppointmentsPerBusiness {
			return ErrTooManyActiveAppointments
		}
		if err := checkOnlineCap(ctx, tx, pol.BusinessID, limit, loc, now); err != nil {
			return err
		}
		if err := s.d.Professionals.LockAgenda(ctx, pol.BusinessID, in.ProfessionalID); err != nil {
			return mapNotFound(err)
		}
		date := domain.LocalDateOf(in.Start, loc)
		svc, err := s.bookableService(ctx, pol.BusinessID, in.ServiceID, in.ProfessionalID, date)
		if err != nil {
			return err
		}
		slots, err := s.slots(ctx, tx, pol, loc, svc.DurationMinutes, in.ProfessionalID, date)
		if err != nil {
			return err
		}
		if !offered(slots, in.Start) {
			return ErrSlotUnavailable
		}
		customer, err := assistantCustomer(ctx, tx, pol.BusinessID, phone, in.Name, now)
		if err != nil {
			return err
		}
		a, err := domain.NewAssistantAppointment(uuid.Must(uuid.NewV7()), pol.BusinessID, in.ProfessionalID,
			snapshotFor(domain.ServiceSnapshot{ServiceID: in.ServiceID, Name: svc.Name, DurationMinutes: svc.DurationMinutes, PriceMinor: svc.PriceMinor, Currency: svc.Currency,
				ListPriceMinor: svc.ListPriceMinor, DiscountPercent: svc.DiscountPercent}, in.UseLoyaltyReward),
			domain.Customer{CustomerID: customer.ID, UserID: customer.UserID, Name: customer.FullName, Phone: customer.Phone},
			in.Start, time.Duration(pol.BufferMinutes)*time.Minute, now)
		if err != nil {
			return err
		}
		if err := tx.InsertAppointment(ctx, a); err != nil {
			return err
		}
		if err := s.reserveReward(ctx, a); err != nil {
			return err
		}
		if err := s.record(ctx, tx, a, createdEvent(a, uuid.Nil, domain.ActorCustomer, now)); err != nil {
			return err
		}
		out = a
		return nil
	})
	return out, err
}

// CustomerForAssistantNumber returns the id of the business's customer with that mobile, creating
// it with name (CreatedVia ASSISTANT) when there is none (LE-5: the waitlist from the assistant).
// Internal: no principal, as BookForAssistant. Runs inside the caller's transaction when ctx
// carries one. Errors: ErrNotFound (no such public business), ErrInvalidCustomer,
// ErrCustomerPhoneTaken (a concurrent record).
func (s *Service) CustomerForAssistantNumber(ctx context.Context, businessID uuid.UUID, phone, name string) (uuid.UUID, error) {
	p, err := domain.ParsePhone(phone)
	if err != nil {
		return uuid.Nil, ErrInvalidCustomer
	}
	if _, err := s.d.Businesses.PublicBookingPolicyOf(ctx, businessID); errors.Is(err, businesses.ErrBusinessNotFound) {
		return uuid.Nil, ErrNotFound
	} else if err != nil {
		return uuid.Nil, err
	}
	var id uuid.UUID
	err = s.d.Store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		if err := tx.LockPhoneBookings(ctx, businessID, p); err != nil {
			return err
		}
		c, err := assistantCustomer(ctx, tx, businessID, p, name, s.d.Clock.Now())
		id = c.ID
		return err
	})
	return id, err
}

// ErrInvalidCustomer means the assistant's customer has no valid mobile or, being new, no valid
// name.
var ErrInvalidCustomer = errors.New("scheduling: invalid customer for the assistant")

// assistantCustomer returns the business's customer with that mobile, creating it with name.
func assistantCustomer(ctx context.Context, tx Tx, businessID uuid.UUID, phone, name string, now time.Time) (domain.BusinessCustomer, error) {
	c, err := tx.CustomerByPhone(ctx, businessID, phone)
	if !errors.Is(err, ErrCustomerNotFound) {
		return c, err
	}
	full, err := domain.ParseCustomerName(name)
	if err != nil {
		return domain.BusinessCustomer{}, ErrInvalidCustomer
	}
	c = domain.BusinessCustomer{
		ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, FullName: full, Phone: phone,
		CreatedVia: domain.ViaAssistant, CreatedAt: now, UpdatedAt: now,
	}
	return c, tx.InsertCustomer(ctx, c)
}
