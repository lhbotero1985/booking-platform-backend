package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	businesses "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/contract"
	catapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/application"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
	scheddomain "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/application"
	waitlist "github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// NewWaitlistService wires the waitlist use cases (ADR-0044) with identity (authorization and the
// customers' profiles), scheduling (the customers of each business) and the public availability
// (the same engine as the business's page). jobs queues the matching runs.
func NewWaitlistService(pool *pgxpool.Pool, jobs postgres.JobInserter, identity application.Identity,
	customers scheduling.CustomerDirectory, avail application.Availability,
) *application.Service {
	return application.NewService(application.Deps{
		Store: postgres.NewStore(pool, jobs), Identity: identity, Customers: customers, Availability: avail, Clock: clock.System{},
	})
}

// LinkWaitlist makes every change of an appointment close the entries it books and look for
// waiting customers when it frees a time (LE-2), in the change's transaction. Call on every
// scheduling service that changes appointments, before serving.
func LinkWaitlist(sched interface {
	AddEventListener(scheduling.EventListener)
}, w scheduling.EventListener,
) {
	sched.AddEventListener(w)
}

// LinkWaitlistNotices makes every offer of the waitlist tell the customer by WhatsApp and email
// (LE-3), and lets the notifications check the offer when they send it. Wiring only.
func LinkWaitlistNotices(w interface {
	SetOfferListener(waitlist.OfferListener)
	waitlist.Offers
}, notices interface {
	waitlist.OfferListener
	SetWaitlist(waitlist.Offers)
},
) {
	w.SetOfferListener(notices)
	notices.SetWaitlist(w)
}

// WaitlistAvailability is the public availability the waitlist reads: the business's public
// booking policy and catalog and the free starts of its page.
type WaitlistAvailability struct {
	Businesses businesses.PublicBooking
	Offer      *catapp.Service
	Scheduling *schedapp.Service
}

var _ application.Availability = WaitlistAvailability{}

// PublicBusiness implements application.Availability.
func (a WaitlistAvailability) PublicBusiness(ctx context.Context, businessID uuid.UUID) (application.Business, error) {
	sums, err := a.Businesses.BusinessSummaries(ctx, []uuid.UUID{businessID})
	if err != nil {
		return application.Business{}, err
	}
	s, ok := sums[businessID]
	if !ok {
		return application.Business{}, application.ErrNotFound
	}
	pol, err := a.Businesses.PublicBookingPolicyOf(ctx, businessID)
	if errors.Is(err, businesses.ErrBusinessNotFound) {
		return application.Business{}, application.ErrNotFound
	}
	if err != nil {
		return application.Business{}, err
	}
	loc, err := time.LoadLocation(pol.TimeZone)
	if err != nil {
		return application.Business{}, err
	}
	return application.Business{ID: businessID, Name: s.Name, Slug: s.Slug, Location: loc, MaxAdvanceDays: pol.MaxAdvanceDays}, nil
}

// Offering implements application.Availability: the bookable services and professionals of the
// public catalog.
func (a WaitlistAvailability) Offering(ctx context.Context, b application.Business) (application.Offering, error) {
	out := application.Offering{Services: map[uuid.UUID]application.OfferedService{}, Professionals: map[uuid.UUID]string{}}
	pc, err := a.Offer.PublicCatalog(ctx, b.Slug)
	if errors.Is(err, catapp.ErrNotFound) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	if pc.BusinessID != b.ID {
		return out, nil // never another business's offer
	}
	for _, s := range pc.Services {
		out.Services[s.ID] = application.OfferedService{Name: s.Name, ProfessionalIDs: s.ProfessionalIDs}
	}
	for _, p := range pc.Professionals {
		out.Professionals[p.ID] = p.DisplayName
	}
	return out, nil
}

// FreeStarts implements application.Availability: none outside the business's horizon.
func (a WaitlistAvailability) FreeStarts(ctx context.Context, b application.Business, serviceID, professionalID uuid.UUID, date time.Time) ([]time.Time, error) {
	d := scheddomain.LocalDate{Year: date.Year(), Month: date.Month(), Day: date.Day()}
	av, err := a.Scheduling.PublicAvailability(ctx, b.Slug, serviceID, professionalID, d)
	switch {
	case errors.Is(err, scheddomain.ErrOutsideBookingWindow), errors.Is(err, schedapp.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	}
	out := make([]time.Time, 0, len(av.Slots))
	for _, s := range av.Slots {
		out = append(out, s.Start)
	}
	return out, nil
}
