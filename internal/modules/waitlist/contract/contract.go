// Package contract is what other modules may use of the waitlist (ADR-0044).
package contract

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// ErrOfferNotFound means there is no such offer in the business.
var ErrOfferNotFound = errors.New("waitlist: offer not found")

// OfferMade is a free time just offered to a customer of the waitlist (LE-2), inside the
// transaction that recorded it.
type OfferMade struct {
	OfferID, BusinessID, EntryID uuid.UUID
	ProfessionalID               uuid.UUID
	Start                        time.Time // UTC
	// Phone is the customer's WhatsApp number (E.164; "" without one).
	Phone string
	// Location is the zone of the business (the hours without WhatsApp, D5).
	Location *time.Location
	At       time.Time
}

// OfferListener is told of each offer, in its transaction (ctx carries it): the notifications
// queue the notices (LE-3). An error aborts the offer.
type OfferListener interface {
	WaitlistOfferMade(ctx context.Context, o OfferMade) error
}

// OfferState is an offer when its notice is about to be sent (LE-3), with what the notice says.
type OfferState struct {
	// Valid: the entry is still waiting, the time has not passed and it is still free.
	Valid                     bool
	BusinessID, EntryID       uuid.UUID
	UserID, CustomerID        uuid.UUID
	ServiceID, ProfessionalID uuid.UUID
	Start                     time.Time // UTC
	Date                      time.Time // local day of the entry (UTC midnight)

	// Filled only when Valid.
	CustomerName, CustomerEmail   string
	BusinessName, BusinessSlug    string
	ServiceName, ProfessionalName string
	Location                      *time.Location
}

// Offers reads the offers for their notices. ErrOfferNotFound when absent (deleted with its
// entry or business).
type Offers interface {
	OfferState(ctx context.Context, businessID, offerID uuid.UUID) (OfferState, error)
}
