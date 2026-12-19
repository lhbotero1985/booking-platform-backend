package app

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	businesses "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/contract"
	catapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/application"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	scheddomain "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
)

// AssistantKnowledgeBusinesses is what the assistant's model reads of the businesses.
type AssistantKnowledgeBusinesses interface {
	businesses.PublicBooking
	businesses.Currencies
}

// AssistantKnowledge is what the model of the WhatsApp assistant may read (BOT2): the public
// profile, catalog and availability of the business (the same a customer sees on its page) and
// the customer who writes, by the number of the conversation. Read-only.
type AssistantKnowledge struct {
	Businesses AssistantKnowledgeBusinesses
	Offer      *catapp.Service
	Scheduling *schedapp.Service
}

var _ application.Knowledge = AssistantKnowledge{}

func (k AssistantKnowledge) summary(ctx context.Context, businessID uuid.UUID) (businesses.BusinessSummary, error) {
	sums, err := k.Businesses.BusinessSummaries(ctx, []uuid.UUID{businessID})
	if err != nil {
		return businesses.BusinessSummary{}, err
	}
	s, ok := sums[businessID]
	if !ok {
		return s, application.ErrNotFound
	}
	return s, nil
}

// Profile implements application.Knowledge.
func (k AssistantKnowledge) Profile(ctx context.Context, businessID uuid.UUID) (application.BusinessProfile, error) {
	s, err := k.summary(ctx, businessID)
	if err != nil {
		return application.BusinessProfile{}, err
	}
	pol, err := k.Businesses.PublicBookingPolicyOf(ctx, businessID)
	if errors.Is(err, businesses.ErrBusinessNotFound) {
		return application.BusinessProfile{}, application.ErrNotFound
	}
	if err != nil {
		return application.BusinessProfile{}, err
	}
	loc, err := time.LoadLocation(pol.TimeZone)
	if err != nil {
		return application.BusinessProfile{}, err
	}
	cur, err := k.Businesses.CurrencyOf(ctx, businessID)
	if err != nil {
		return application.BusinessProfile{}, err
	}
	return application.BusinessProfile{
		Name: s.Name, Slug: s.Slug, Address: s.AddressLine, Phone: s.ContactPhone, Currency: cur, Location: loc,
		MinLeadMinutes: pol.MinLeadMinutes, MaxAdvanceDays: pol.MaxAdvanceDays,
		CancellationCutoffHours: pol.CancellationCutoffHours, RescheduleCutoffHours: pol.RescheduleCutoffHours,
	}, nil
}

// Catalog implements application.Knowledge: the public catalog (bookable services and
// professionals, with today's price).
func (k AssistantKnowledge) Catalog(ctx context.Context, businessID uuid.UUID) (application.Catalog, error) {
	s, err := k.summary(ctx, businessID)
	if err != nil {
		return application.Catalog{}, err
	}
	pc, err := k.Offer.PublicCatalog(ctx, s.Slug)
	if errors.Is(err, catapp.ErrNotFound) {
		return application.Catalog{}, application.ErrNotFound
	}
	if err != nil {
		return application.Catalog{}, err
	}
	if pc.BusinessID != businessID {
		return application.Catalog{}, application.ErrNotFound // never another business's offer
	}
	cats := map[uuid.UUID]string{}
	for _, c := range pc.Categories {
		cats[c.ID] = c.Name
	}
	var out application.Catalog
	for _, sv := range pc.Services {
		out.Services = append(out.Services, application.CatalogService{
			ID: sv.ID, Name: sv.Name, Category: cats[sv.CategoryID], Description: sv.Description,
			DurationMinutes: sv.DurationMinutes, PriceMinor: sv.Today.PriceMinor, ListPriceMinor: sv.Today.ListPriceMinor,
			DiscountPercent: sv.Today.DiscountPercent, DiscountName: sv.Today.DiscountName, Currency: sv.Currency,
			ProfessionalIDs: sv.ProfessionalIDs,
		})
	}
	for _, p := range pc.Professionals {
		out.Professionals = append(out.Professionals, application.CatalogProfessional{ID: p.ID, Name: p.DisplayName})
	}
	return out, nil
}

// DaySlots implements application.Knowledge: the free starts of a day (YYYY-MM-DD, the
// business's calendar) for a service with a professional, as the public page computes them.
func (k AssistantKnowledge) DaySlots(ctx context.Context, businessID, serviceID, professionalID uuid.UUID, date string) ([]time.Time, error) {
	d, ok := scheddomain.ParseLocalDate(date)
	if !ok {
		return nil, application.ErrNotFound
	}
	s, err := k.summary(ctx, businessID)
	if err != nil {
		return nil, err
	}
	av, err := k.Scheduling.PublicAvailability(ctx, s.Slug, serviceID, professionalID, d)
	switch {
	case errors.Is(err, scheddomain.ErrOutsideBookingWindow):
		return nil, application.ErrOutsideWindow
	case errors.Is(err, schedapp.ErrNotFound):
		return nil, application.ErrNotFound
	case err != nil:
		return nil, err
	}
	out := make([]time.Time, 0, len(av.Slots))
	for _, sl := range av.Slots {
		out = append(out, sl.Start)
	}
	return out, nil
}

// Customer implements application.Knowledge.
func (k AssistantKnowledge) Customer(ctx context.Context, businessID uuid.UUID, phone string) (application.Customer, error) {
	c, err := k.Scheduling.CustomerForAssistant(ctx, businessID, phone)
	if errors.Is(err, schedapp.ErrCustomerNotFound) {
		return application.Customer{}, application.ErrNotFound
	}
	if err != nil {
		return application.Customer{}, err
	}
	visits := func(items []schedapp.AgendaItem) []application.Visit {
		out := make([]application.Visit, 0, len(items))
		for _, a := range items {
			out = append(out, application.Visit{
				ID: a.ID, ServiceID: a.Service.ServiceID, ProfessionalID: a.ProfessionalID,
				Start: a.Start, Service: a.Service.Name, Professional: a.ProfessionalName, Status: string(a.Status),
			})
		}
		return out
	}
	return application.Customer{ID: c.ID, Name: c.Name, Upcoming: visits(c.Upcoming), Recent: visits(c.Recent)}, nil
}
