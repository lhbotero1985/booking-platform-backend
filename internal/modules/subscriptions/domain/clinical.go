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
// that ever had it keeps its clinical records (P54). It holds two independent grants:
//   - EndsAt: the administrator's manual activation, ACTIVE until then (nil: none);
//   - Included: Booka Clinical came with the subscription by the business's type (CL3, ADR-0035),
//     ACTIVE while the subscription is entitled. It is set at the first real use, so a demo that
//     never used it is not retained.
type ClinicalProduct struct {
	BusinessID uuid.UUID
	Since      time.Time
	EndsAt     *time.Time
	Included   bool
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
	return ClinicalProduct{BusinessID: businessID, Since: now, EndsAt: &endsAt, CreatedAt: now, UpdatedAt: now, UpdatedBy: &by}, nil
}

// Status of the product at now; entitled: the subscription gives the right to the plan (it
// matters only for an included product).
func (c ClinicalProduct) Status(now time.Time, entitled bool) ClinicalStatus {
	if c.EndsAt != nil && now.Before(*c.EndsAt) || c.Included && entitled {
		return ClinicalActive
	}
	return ClinicalReadOnly
}

// ClinicalStatusOf is the status of Booka Clinical of a business at now (CL3): c is its row (nil
// none), byType tells whether its types bring Booka Clinical and entitled whether its
// subscription gives the right to the plan. ok is false when the business has no Booka Clinical
// at all (no row, no clinical type).
func ClinicalStatusOf(c *ClinicalProduct, byType, entitled bool, now time.Time) (status ClinicalStatus, ok bool) {
	switch {
	case c != nil:
		row := *c
		row.Included = row.Included || byType
		return row.Status(now, entitled), true
	case byType:
		if entitled {
			return ClinicalActive, true
		}
		return ClinicalReadOnly, true
	}
	return "", false
}

// SetEnd moves the manual end: later renews or reopens it, now or any past instant ends it at once
// (an instant before it started is stored as its start: a client sending whole seconds may end it
// in the second it was turned on). Reports whether it changed. It does not touch Included.
func (c *ClinicalProduct) SetEnd(endsAt, now time.Time, by uuid.UUID) (bool, error) {
	if endsAt.After(now.Add(MaxClinicalTerm)) {
		return false, ErrInvalidClinicalEnd
	}
	if endsAt.Before(c.Since) {
		endsAt = c.Since
	}
	if c.EndsAt != nil && endsAt.Equal(*c.EndsAt) {
		return false, nil
	}
	c.EndsAt, c.UpdatedAt, c.UpdatedBy = &endsAt, now, &by
	return true, nil
}
