package contract

import (
	"context"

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
}

// MaxCustomersOfAccount bounds CustomersOfAccount.
const MaxCustomersOfAccount = 200
