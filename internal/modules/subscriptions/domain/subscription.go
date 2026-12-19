// Package domain holds the subscription of a business (ADR-0018): the right to use the
// service, separate from the business's moderation status. Pure Go.
package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// TrialDuration is the length of the free demo (decision of 2026-11-24).
const TrialDuration = 7 * 24 * time.Hour

// MaxTrialExtension bounds how far an administrator may push a demo's end.
const MaxTrialExtension = 90 * 24 * time.Hour

// Errors.
var (
	ErrInvalidStatus    = errors.New("subscriptions: invalid status")
	ErrInvalidExtension = errors.New("subscriptions: invalid trial extension")
	ErrNotExtendable    = errors.New("subscriptions: only demos (running or expired) and businesses pending payment can be extended")
	ErrNotTrialing      = errors.New("subscriptions: only a running demo can be ended")
)

// Status of a subscription (matches subscriptions_status_valid).
type Status string

// Statuses. ACTIVE, PAST_DUE and CANCELED are driven by payments (phase 11B); until then an
// administrator may set ACTIVE as a courtesy. PENDING_PAYMENT is a business created after the
// account's demo (ADR-0023): it can be set up but is not visible until paid.
const (
	StatusTrialing       Status = "TRIALING"
	StatusPendingPayment Status = "PENDING_PAYMENT"
	StatusActive         Status = "ACTIVE"
	StatusPastDue        Status = "PAST_DUE"
	StatusExpired        Status = "EXPIRED"
	StatusCanceled       Status = "CANCELED"
)

// ParseStatus validates a stored status.
func ParseStatus(s string) (Status, error) {
	switch st := Status(s); st {
	case StatusTrialing, StatusPendingPayment, StatusActive, StatusPastDue, StatusExpired, StatusCanceled:
		return st, nil
	default:
		return "", ErrInvalidStatus
	}
}

// Subscription is the billing state of one business.
type Subscription struct {
	BusinessID  uuid.UUID
	Status      Status
	TrialEndsAt *time.Time
	ExpiredAt   *time.Time
	// PlanKey is the plan of the business ("" while it has none: demo or pending payment).
	PlanKey string
	// TrialOwnerID is the account that got its one demo with this business (nil otherwise).
	TrialOwnerID *uuid.UUID
	// OwnerID is the account that created the business (self-service or by the administrator);
	// only written when the subscription is opened.
	OwnerID *uuid.UUID
	// Inactivity of Booka Gratis (phase PG, PG-B6): the last time a member entered Booka, the
	// notice sent after 6 months without it and the archive after 12 (read-only here: written by
	// their own statements). An archived business is not entitled.
	LastMemberAccessAt *time.Time
	InactivityNoticeAt *time.Time
	ArchivedAt         *time.Time
	// The paid period (ADR-0024): "" and nil without one. PeriodAmount is its full price (the base
	// of the proration of a change); Credit the balance in favor of the business.
	Period       Period
	PeriodStart  *time.Time
	PeriodEnd    *time.Time
	PeriodAmount int64
	Credit       int64
	// PaymentToken is the gateway's token of the card for the automatic renewal; never logged nor
	// shown. PaymentMethodLabel is how the owner sees it ("VISA •••• 4242").
	PaymentToken       string
	PaymentMethodLabel string
	// Renewal (ADR-0025): failed charges of the current renewal and when to charge next (also a
	// lease while a charge is in flight); when the notices were sent.
	RenewalFailures  int
	NextChargeAt     *time.Time
	TrialNoticeAt    *time.Time
	DeletionNoticeAt *time.Time
	// CancelAtPeriodEnd: the owner canceled the renewal; the plan ends at PeriodEnd (ADR-0026).
	CancelAtPeriodEnd bool
	// ClinicalRetained: the business ever had Booka Clínica, so the retention never deletes it
	// (C1.5). Not stored here: the application sets it from the clinical products where it decides
	// a deletion.
	ClinicalRetained bool
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// NewTrial starts the 7-day demo at now: the one demo of the account ownerID.
func NewTrial(businessID, ownerID uuid.UUID, now time.Time) Subscription {
	end := now.Add(TrialDuration)
	return Subscription{BusinessID: businessID, Status: StatusTrialing, TrialEndsAt: &end, TrialOwnerID: &ownerID, OwnerID: &ownerID, CreatedAt: now, UpdatedAt: now}
}

// FreePlanKey is Booka Gratis (phase PG, ADR-0042): where a business goes when its demo or its
// paid plan ends, and where the second business of an account starts. ACTIVE without a paid
// period: it is never charged nor renewed.
const FreePlanKey = "gratis"

// MetricFree is the status the history of the metrics records for a business on Booka Gratis
// (ACTIVE on the free plan is not a paying business).
const MetricFree = "FREE"

// NewFree is the subscription of a business that starts on Booka Gratis (the second business of
// an account, PG-B3).
func NewFree(businessID, ownerID uuid.UUID, now time.Time) Subscription {
	return Subscription{BusinessID: businessID, Status: StatusActive, PlanKey: FreePlanKey, OwnerID: &ownerID, CreatedAt: now, UpdatedAt: now}
}

// OnFree tells whether the business is on Booka Gratis.
func (s Subscription) OnFree() bool { return s.Status == StatusActive && s.PlanKey == FreePlanKey }

// MetricStatus is the status of the history of the metrics: MetricFree on Booka Gratis.
func (s Subscription) MetricStatus() string { return MetricStatusOf(s.Status, s.PlanKey) }

// MetricStatusOf is MetricStatus of a stored status and plan.
func MetricStatusOf(st Status, planKey string) string {
	if st == StatusActive && planKey == FreePlanKey {
		return MetricFree
	}
	return string(st)
}

// DowngradeToFree moves the business to Booka Gratis at `at` instead of expiring it (PG-B3): it
// keeps its data and stays visible. The paid period, the retries and the notices are cleared;
// the balance in favor and the card stay for a later purchase.
func (s *Subscription) DowngradeToFree(at time.Time) {
	s.Status, s.PlanKey, s.ExpiredAt, s.TrialEndsAt = StatusActive, FreePlanKey, nil, nil
	s.Period, s.PeriodStart, s.PeriodEnd, s.PeriodAmount = "", nil, nil, 0
	s.RenewalFailures, s.NextChargeAt, s.CancelAtPeriodEnd = 0, nil, false
	s.TrialNoticeAt, s.DeletionNoticeAt, s.UpdatedAt = nil, nil, at
}

// NewPendingPayment is the subscription of a business whose owner already had a demo: it is not
// visible until paid. Phase PG: no longer created (the second business starts on Booka Gratis);
// kept for the rows created before.
func NewPendingPayment(businessID, ownerID uuid.UUID, now time.Time) Subscription {
	return Subscription{BusinessID: businessID, Status: StatusPendingPayment, OwnerID: &ownerID, CreatedAt: now, UpdatedAt: now}
}

// Entitled reports whether the business may be visible and take bookings at now. A demo whose
// end has passed is not entitled even before the hourly job marks it EXPIRED.
func (s Subscription) Entitled(now time.Time) bool {
	if s.ArchivedAt != nil { // phase PG: archived for inactivity
		return false
	}
	switch s.Status {
	case StatusActive, StatusPastDue:
		return true
	case StatusTrialing:
		return s.TrialEndsAt != nil && now.Before(*s.TrialEndsAt)
	default:
		return false
	}
}

// ExtendTrial moves the end of a running or expired demo to until (> now, ≤ now + 90 days); an
// expired demo is reopened, and a business pending payment or on Booka Gratis gets a demo
// (administrator).
func (s *Subscription) ExtendTrial(until, now time.Time) error {
	free := s.OnFree()
	if s.Status != StatusTrialing && s.Status != StatusExpired && s.Status != StatusPendingPayment && !free {
		return ErrNotExtendable
	}
	if !until.After(now) || until.After(now.Add(MaxTrialExtension)) {
		return ErrInvalidExtension
	}
	if free {
		s.PlanKey = "" // the demo includes everything
	}
	s.Status, s.TrialEndsAt, s.ExpiredAt, s.UpdatedAt = StatusTrialing, &until, nil, now
	s.TrialNoticeAt, s.DeletionNoticeAt, s.CancelAtPeriodEnd = nil, nil, false
	return nil
}

// EndTrial ends a running demo at now (administrator: support, and QA's read-only tests of Booka
// Clinical, PC-C16). The business stops being entitled at once; the hourly job marks it EXPIRED
// with its notice, as any ended demo. ExtendTrial reopens it.
func (s *Subscription) EndTrial(now time.Time) error {
	if s.Status != StatusTrialing || s.TrialEndsAt == nil || !now.Before(*s.TrialEndsAt) {
		return ErrNotTrialing
	}
	s.TrialEndsAt, s.UpdatedAt = &now, now
	return nil
}

// ActivateCourtesy marks the subscription ACTIVE without payment (administrator, until payments
// exist). Idempotent; reports whether it changed.
func (s *Subscription) ActivateCourtesy(now time.Time) bool {
	if s.Status == StatusActive {
		return false
	}
	s.Status, s.ExpiredAt, s.UpdatedAt = StatusActive, nil, now
	s.RenewalFailures, s.NextChargeAt, s.DeletionNoticeAt, s.CancelAtPeriodEnd = 0, nil, nil, false
	return true
}

// SetPlan changes the plan (the caller checked that the active professionals fit in it).
// Reports whether it changed.
func (s *Subscription) SetPlan(key string, now time.Time) bool {
	if s.PlanKey == key {
		return false
	}
	s.PlanKey, s.UpdatedAt = key, now
	return true
}

// Inactivity of Booka Gratis (phase PG, PG-B6, decision D10).
const (
	// InactivityNoticeMonths without a member entering Booka bring the notice to the owners.
	InactivityNoticeMonths = 6
	// ArchiveMonths without a member entering Booka archive the business, ArchiveNoticeLead after
	// the notice at least.
	ArchiveMonths     = 12
	ArchiveNoticeLead = 30 * 24 * time.Hour
)

// InactivityCutoffs returns, for a run at now, the last member access that brings the notice,
// the one that archives, and the latest notice an archive needs.
func InactivityCutoffs(now time.Time) (notice, archive, noticedBefore time.Time) {
	return now.AddDate(0, -InactivityNoticeMonths, 0), now.AddDate(0, -ArchiveMonths, 0), now.Add(-ArchiveNoticeLead)
}

// ArchiveDate is when a business whose last member access was lastAccess, noticed at noticedAt,
// will be archived if nobody enters.
func ArchiveDate(lastAccess, noticedAt time.Time) time.Time {
	at := lastAccess.AddDate(0, ArchiveMonths, 0)
	if earliest := noticedAt.Add(ArchiveNoticeLead); at.Before(earliest) {
		return earliest
	}
	return at
}
