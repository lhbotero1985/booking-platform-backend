package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Knowledge reads what the model may say about a business (BOT2, read only, no authorization:
// the server fixes the business and the customer's number, never the model). internal/app
// implements it with the businesses, catalog, professionals and scheduling modules.
type Knowledge interface {
	// Profile is the business's public data and booking rules; ErrNotFound when it is not public.
	Profile(ctx context.Context, businessID uuid.UUID) (BusinessProfile, error)
	// Catalog lists the bookable services (today's prices) and professionals.
	Catalog(ctx context.Context, businessID uuid.UUID) (Catalog, error)
	// DaySlots are the free starts (UTC) of a professional for a service on a local date
	// (YYYY-MM-DD); ErrNotFound when it does not do the service, ErrOutsideWindow when the date
	// is outside the booking window.
	DaySlots(ctx context.Context, businessID, serviceID, professionalID uuid.UUID, date string) ([]time.Time, error)
	// Customer is the customer of the business with this number; ErrNotFound for a new one.
	Customer(ctx context.Context, businessID uuid.UUID, phone string) (Customer, error)
}

// ErrOutsideWindow means a date the business does not take bookings for yet (or anymore).
var ErrOutsideWindow = errors.New("assistant: date outside the booking window")

// BusinessProfile is the business as the model sees it.
type BusinessProfile struct {
	Name, Slug, Address, Phone, Currency string
	Location                             *time.Location
	MinLeadMinutes, MaxAdvanceDays       int
	CancellationCutoffHours              int
	RescheduleCutoffHours                int
}

// Catalog is what the business offers.
type Catalog struct {
	Services      []CatalogService
	Professionals []CatalogProfessional
}

// CatalogService is a bookable service with today's price (minor units).
type CatalogService struct {
	ID                         uuid.UUID
	Name, Category             string
	Description                string
	DurationMinutes            int
	PriceMinor, ListPriceMinor int64
	DiscountPercent            int
	DiscountName, Currency     string
	ProfessionalIDs            []uuid.UUID
}

// CatalogProfessional is a bookable professional.
type CatalogProfessional struct {
	ID   uuid.UUID
	Name string
}

// Customer is a known customer of the business.
type Customer struct {
	Name             string
	Upcoming, Recent []Visit
}

// Visit is an appointment of the customer.
type Visit struct {
	ID, ServiceID, ProfessionalID uuid.UUID
	Start                         time.Time
	Service, Professional, Status string
}
