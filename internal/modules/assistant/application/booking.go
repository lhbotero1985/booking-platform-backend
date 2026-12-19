package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Booking carries out the proposals the customer accepted with a button (BOT3, ADR-0039 §4),
// with the rules of a customer booking from the app. Called inside the assistant's transaction
// (Tx.Savepoint): the change and the proposal's use commit together. internal/app implements it
// with the scheduling module. No authorization: the server proved the customer of the number
// pressed the button.
type Booking interface {
	// Book creates a PENDING_CONFIRMATION appointment for the number's customer.
	Book(ctx context.Context, r BookingRequest) (uuid.UUID, error)
	// Cancel and Reschedule change an appointment of the number's customer (ErrNotFound when it
	// is not one of theirs).
	Cancel(ctx context.Context, businessID, appointmentID uuid.UUID, phone string) error
	Reschedule(ctx context.Context, businessID, appointmentID uuid.UUID, phone string, start time.Time) error
}

// BookingRequest is an accepted booking proposal.
type BookingRequest struct {
	BusinessID, ServiceID, ProfessionalID uuid.UUID
	Phone, Name                           string
	Start                                 time.Time
	// UseLoyaltyReward books the free service of a loyalty reward (FID-6).
	UseLoyaltyReward bool
}

// Errors of Booking the customer is told about; any other error is technical.
var (
	ErrSlotTaken           = errors.New("assistant: the time is no longer available")
	ErrTooManyAppointments = errors.New("assistant: too many active appointments")
	ErrNotBookable         = errors.New("assistant: service, professional or date not bookable")
	ErrCutoffPassed        = errors.New("assistant: too late to change the appointment")
	ErrRescheduleLimit     = errors.New("assistant: reschedule limit reached")
	ErrNotChangeable       = errors.New("assistant: the appointment no longer allows the change")
	ErrInvalidName         = errors.New("assistant: invalid customer name")
	// ErrRewardUnavailable: the customer has no loyalty reward left for that service (FID-6).
	ErrRewardUnavailable = errors.New("assistant: loyalty reward unavailable")
)

// Waitlist puts the number's customer on the waitlist of a full day when they accept the
// proposal with a button (LE-5, ADR-0044). Called inside the assistant's transaction
// (Tx.Savepoint), as Booking. internal/app implements it with the scheduling and waitlist
// modules; nil when the business's assistant does not offer the waitlist.
type Waitlist interface {
	Join(ctx context.Context, r WaitlistRequest) error
}

// WaitlistRequest is an accepted waitlist proposal. Date is local (AAAA-MM-DD); Window is
// MORNING, AFTERNOON, EVENING or ALL_DAY.
type WaitlistRequest struct {
	BusinessID, ServiceID, ProfessionalID uuid.UUID // ProfessionalID: uuid.Nil for anyone
	Phone, Name, Date, Window             string
}

// Errors of Waitlist the customer is told about (besides ErrNotBookable and ErrInvalidName).
var (
	// ErrWaitlistSlotsAvailable: a free time now fits the request; book it instead.
	ErrWaitlistSlotsAvailable = errors.New("assistant: free times fit the waitlist request")
	// ErrWaitlistLimit: the customer already has the maximum of active entries in the business.
	ErrWaitlistLimit = errors.New("assistant: waitlist entry limit reached")
	// ErrWaitlistDuplicate: the customer is already waiting for that service and date.
	ErrWaitlistDuplicate = errors.New("assistant: already on the waitlist")
)
