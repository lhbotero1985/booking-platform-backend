package domain

// Appointment aggregate (T6.3, booking-lifecycle.md). Transitions arrive with T6.6.

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Status of an appointment (matches the appointments_status_valid CHECK).
type Status string

// Appointment states (booking-lifecycle.md §1).
const (
	StatusPendingConfirmation Status = "PENDING_CONFIRMATION"
	StatusConfirmed           Status = "CONFIRMED"
	StatusInProgress          Status = "IN_PROGRESS"
	StatusCompleted           Status = "COMPLETED"
	StatusCancelled           Status = "CANCELLED" //nolint:misspell // stored value, same spelling as the API and the database
	StatusNoShow              Status = "NO_SHOW"
)

// Occupies reports whether the status blocks the professional's agenda.
func (s Status) Occupies() bool {
	return s == StatusPendingConfirmation || s == StatusConfirmed || s == StatusInProgress
}

// EventType of an appointment_events row.
type EventType string

// Event types (matches the appointment_events_type_valid CHECK).
const (
	EventCreated EventType = "CREATED"
)

// CreatedVia says where an appointment or a customer record came from (BOT3, ADR-0039 §4).
type CreatedVia string

// Origins (match the created_via CHECKs).
const (
	ViaApp       CreatedVia = "APP"       // the customer's account
	ViaStaff     CreatedVia = "STAFF"     // the business's portal
	ViaAssistant CreatedVia = "ASSISTANT" // a proposal of the WhatsApp assistant accepted with a button
)

// ErrInvalidAppointment signals a programming error building an appointment.
var ErrInvalidAppointment = errors.New("scheduling: invalid appointment")

// ServiceSnapshot is the service as it was when booked: later catalog changes do not alter the
// appointment (booking-lifecycle.md §5.2).
type ServiceSnapshot struct {
	ServiceID       uuid.UUID
	Name            string
	DurationMinutes int
	PriceMinor      int64 // what the customer pays
	Currency        string
	// ListPriceMinor is the price before the discount and DiscountPercent its percentage (0
	// without one; ADR-0032). A zero ListPriceMinor means PriceMinor (no discount).
	ListPriceMinor  int64
	DiscountPercent int
	// LoyaltyReward marks the free service of a loyalty reward (FID-3): PriceMinor 0 and
	// ListPriceMinor the service's price.
	LoyaltyReward bool
}

// Free returns the snapshot as the free service of a loyalty reward (FID-3, ADR-0043): it costs
// nothing and keeps the price before any discount.
func (s ServiceSnapshot) Free() ServiceSnapshot {
	s.ListPriceMinor, s.PriceMinor, s.DiscountPercent, s.LoyaltyReward = s.ListPrice(), 0, 0, true
	return s
}

// ListPrice is the price before the discount.
func (s ServiceSnapshot) ListPrice() int64 {
	if s.ListPriceMinor == 0 {
		return s.PriceMinor
	}
	return s.ListPriceMinor
}

// Customer of an appointment, as it was when booked. CustomerID is the business's customer
// record (T6.4; uuid.Nil if none); UserID is uuid.Nil for a customer without an account.
type Customer struct {
	CustomerID uuid.UUID
	UserID     uuid.UUID
	Name       string
	Phone      string // E.164
}

// Appointment is a booking of a service with a professional.
type Appointment struct {
	ID             uuid.UUID
	BusinessID     uuid.UUID
	ProfessionalID uuid.UUID
	Service        ServiceSnapshot
	Customer       Customer
	Start, End     time.Time // UTC, [Start, End): the service
	Buffer         time.Duration
	Status         Status
	Version        int
	// CustomerReschedules counts the times the customer moved it (T7.8: the business's limit).
	CustomerReschedules int
	CancelledAt         time.Time // zero unless the status is the canceled one
	CancelReason        string
	CancelledBy         ActorRole
	// CreatedBy is the account that created it; uuid.Nil only when CreatedVia is ViaAssistant.
	CreatedBy  uuid.UUID
	CreatedVia CreatedVia
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// OccupiedUntil is the end of the service plus the preparation time.
func (a Appointment) OccupiedUntil() time.Time { return a.End.Add(a.Buffer) }

// NewAppointment books a slot already validated by the availability engine. It starts
// PENDING_CONFIRMATION (booking-lifecycle.md §2). via is ViaApp or ViaStaff, with the account
// that creates it.
func NewAppointment(id, businessID, professionalID uuid.UUID, svc ServiceSnapshot, c Customer, start time.Time,
	buffer time.Duration, createdBy uuid.UUID, via CreatedVia, now time.Time,
) (Appointment, error) {
	if createdBy == uuid.Nil || (via != ViaApp && via != ViaStaff) {
		return Appointment{}, ErrInvalidAppointment
	}
	return newAppointment(id, businessID, professionalID, svc, c, start, buffer, createdBy, via, now)
}

// NewAssistantAppointment books a slot for a customer who accepted a proposal of the WhatsApp
// assistant (BOT3): no account creates it.
func NewAssistantAppointment(id, businessID, professionalID uuid.UUID, svc ServiceSnapshot, c Customer, start time.Time,
	buffer time.Duration, now time.Time,
) (Appointment, error) {
	return newAppointment(id, businessID, professionalID, svc, c, start, buffer, uuid.Nil, ViaAssistant, now)
}

func newAppointment(id, businessID, professionalID uuid.UUID, svc ServiceSnapshot, c Customer, start time.Time,
	buffer time.Duration, createdBy uuid.UUID, via CreatedVia, now time.Time,
) (Appointment, error) {
	if id == uuid.Nil || businessID == uuid.Nil || professionalID == uuid.Nil || svc.ServiceID == uuid.Nil ||
		svc.DurationMinutes <= 0 || buffer < 0 || c.Name == "" || c.Phone == "" {
		return Appointment{}, ErrInvalidAppointment
	}
	start = start.UTC()
	return Appointment{
		ID: id, BusinessID: businessID, ProfessionalID: professionalID, Service: svc, Customer: c,
		Start: start, End: start.Add(time.Duration(svc.DurationMinutes) * time.Minute), Buffer: buffer,
		Status: StatusPendingConfirmation, Version: 1, CreatedBy: createdBy, CreatedVia: via, CreatedAt: now.UTC(), UpdatedAt: now.UTC(),
	}, nil
}
