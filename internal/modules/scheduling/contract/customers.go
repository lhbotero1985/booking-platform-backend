package contract

import (
	"context"
	"errors"

	"github.com/google/uuid"
)

// CustomerRecord is the record of a customer in a business.
type CustomerRecord struct{ BusinessID, CustomerID uuid.UUID }

// CustomerDirectory finds the customers of the businesses for other modules (the loyalty cards,
// FID-4). No authorization: the caller checks it.
type CustomerDirectory interface {
	// CustomersOfAccount lists the records linked to the account, in every business (at most
	// MaxCustomersOfAccount).
	CustomersOfAccount(ctx context.Context, userID uuid.UUID) ([]CustomerRecord, error)
	// CustomerExists tells whether the customer is a customer of the business.
	CustomerExists(ctx context.Context, businessID, customerID uuid.UUID) (bool, error)
	// CustomerContact returns the contact of a customer of the business (the waitlist's notices,
	// ADR-0044); ErrCustomerNotFound when absent.
	CustomerContact(ctx context.Context, businessID, customerID uuid.UUID) (CustomerContact, error)
}

// ErrCustomerNotFound means the customer is not a customer of the business.
var ErrCustomerNotFound = errors.New("scheduling: customer not found")

// CustomerContact is what the business knows to reach a customer.
type CustomerContact struct {
	UserID uuid.UUID // the linked account, uuid.Nil without one
	Name   string
	Phone  string // E.164
	Email  string // "" if unknown
}

// MaxCustomersOfAccount bounds CustomersOfAccount.
const MaxCustomersOfAccount = 200
