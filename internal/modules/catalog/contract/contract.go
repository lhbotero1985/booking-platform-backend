// Package contract is the public API of the catalog module for other modules (T5.7).
package contract

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Offerings tells which businesses customers can actually book: at least one ACTIVE service
// performed by at least one bookable professional. No authorization (public data).
type Offerings interface {
	BookableAmong(ctx context.Context, businessIDs []uuid.UUID) (map[uuid.UUID]bool, error)
}

// Readiness tells which businesses finished their setup (task M3): at least one ACTIVE service
// performed by a bookable professional who has working hours. No authorization.
type Readiness interface {
	ReadyAmong(ctx context.Context, businessIDs []uuid.UUID) (map[uuid.UUID]bool, error)
}

// ErrNotBookable means the service is not ACTIVE in the business, the professional does not perform
// it, or the professional is not bookable.
var ErrNotBookable = errors.New("catalog: service not bookable with that professional")

// Price is the price of a service for an appointment on a given local day (ADR-0032): its list
// price, the percentage of the discount that applies (0 without one, then DiscountName is "" and
// DiscountEndsOn zero) and what the customer pays.
type Price struct {
	ListPriceMinor  int64
	DiscountPercent int
	PriceMinor      int64
	DiscountName    string
	DiscountEndsOn  time.Time // civil date (midnight UTC)
}

// BookableService is what a booking copies from the catalog (snapshot, T6.3), with the price of
// the appointment's day (ADR-0032).
type BookableService struct {
	Name            string
	DurationMinutes int
	Currency        string
	Price
}

// Booking tells whether customers can book a service with a professional, and its current
// name, duration and price on day, the appointment's local calendar day as midnight UTC (T6.2,
// T6.3, ADR-0032). No authorization (public data).
type Booking interface {
	BookableService(ctx context.Context, businessID, serviceID, professionalID uuid.UUID, day time.Time) (BookableService, error)
}

// Discounts tells which businesses have a bookable service on discount on their local day
// (ADR-0032: "Con descuento" on the business card). No authorization (public data).
type Discounts interface {
	DiscountedAmong(ctx context.Context, today map[uuid.UUID]time.Time) (map[uuid.UUID]bool, error)
}

// Services tells which of the ids are services of the business (any status). Used by the loyalty
// program (ADR-0043) to validate its lists of services. No authorization (the caller checks it).
type Services interface {
	ExistingServices(ctx context.Context, businessID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error)
	// ActiveServiceNames lists the ACTIVE services of the business among ids (nil: all of them),
	// in the catalog's order: what a loyalty card shows its customer (FID-4).
	ActiveServiceNames(ctx context.Context, businessID uuid.UUID, ids []uuid.UUID) ([]ServiceName, error)
}

// ServiceName is a service and its name.
type ServiceName struct {
	ID   uuid.UUID
	Name string
}
