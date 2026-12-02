package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Booka Clínica (C1.5, ADR-0034) is a product of its own, separate from the plan: the clinical
// backend serves a business while its product is ACTIVE and read-only afterwards. Until its price
// is defined (P55) the platform administrator turns it on until a date.

// MaxClinicalTerm bounds how far ahead the administrator may set the end of the product.
const MaxClinicalTerm = 366 * 24 * time.Hour

// ClinicalStatus is the state of the product the clinical backend enforces.
type ClinicalStatus string

// Statuses. READ_ONLY: the product ended; the records are kept and can be read, never deleted.
const (
	ClinicalActive   ClinicalStatus = "ACTIVE"
	ClinicalReadOnly ClinicalStatus = "READ_ONLY"
)

// ErrInvalidClinicalEnd means the end is not after now (a new product) or is beyond
// MaxClinicalTerm.
var ErrInvalidClinicalEnd = errors.New("subscriptions: invalid end of Booka Clínica")

// ClinicalProduct is the Booka Clínica product of one business. It is never deleted: a business
// that ever had it keeps its clinical records (P54).
type ClinicalProduct struct {
	BusinessID uuid.UUID
	Since      time.Time
	EndsAt     time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
	UpdatedBy  *uuid.UUID
}

// NewClinicalProduct turns the product on from now until endsAt (after now, within
// MaxClinicalTerm).
func NewClinicalProduct(businessID uuid.UUID, endsAt, now time.Time, by uuid.UUID) (ClinicalProduct, error) {
	if !endsAt.After(now) || endsAt.After(now.Add(MaxClinicalTerm)) {
		return ClinicalProduct{}, ErrInvalidClinicalEnd
	}
	return ClinicalProduct{BusinessID: businessID, Since: now, EndsAt: endsAt, CreatedAt: now, UpdatedAt: now, UpdatedBy: &by}, nil
}

// Status of the product at now.
func (c ClinicalProduct) Status(now time.Time) ClinicalStatus {
	if now.Before(c.EndsAt) {
		return ClinicalActive
	}
	return ClinicalReadOnly
}

// SetEnd moves the end: later renews or reopens it, now or any past instant ends it at once (an
// instant before it started is stored as its start: a client sending whole seconds may end it in
// the second it was turned on). Reports whether it changed.
func (c *ClinicalProduct) SetEnd(endsAt, now time.Time, by uuid.UUID) (bool, error) {
	if endsAt.After(now.Add(MaxClinicalTerm)) {
		return false, ErrInvalidClinicalEnd
	}
	if endsAt.Before(c.Since) {
		endsAt = c.Since
	}
	if endsAt.Equal(c.EndsAt) {
		return false, nil
	}
	c.EndsAt, c.UpdatedAt, c.UpdatedBy = endsAt, now, &by
	return true, nil
}
