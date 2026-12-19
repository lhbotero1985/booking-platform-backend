// Package contract is the only part of the subscriptions module other modules may import
// (ADR-0002, ADR-0018).
package contract

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// Trials opens the subscription of a new business: the 7-day demo if ownerID never had one (one
// demo per account, ADR-0023), otherwise PENDING_PAYMENT (not visible until paid); trial tells
// which. Called with a context carrying the caller's transaction (db.ContextWithTx) it is atomic
// with the business creation.
//
// CheckNewBusiness, before a self-service creation in the same transaction: paid businesses have
// no limit, but an account cannot create another one while one of its businesses is
// PENDING_PAYMENT (ErrUnpaidBusinessPending; decision of the user, 2026-11-28).
type Trials interface {
	StartSubscription(ctx context.Context, businessID, ownerID uuid.UUID) (trial bool, err error)
	CheckNewBusiness(ctx context.Context, ownerID uuid.UUID) error
}

// ErrUnpaidBusinessPending means the account has a business waiting for its first payment; it must pay
// it before creating another one.
var ErrUnpaidBusinessPending = errors.New("subscriptions: pay the pending business first")

// Limit is how many ACTIVE professionals a business may have under its plan.
type Limit struct {
	Max       int
	Unlimited bool
}

// Allows tells whether a business with active professionals may have one more.
func (l Limit) Allows(active int) bool { return l.Unlimited || active < l.Max }

// ProfessionalLimits bounds the ACTIVE professionals of a business by its plan (ADR-0023).
// LockProfessionalLimit locks the business's subscription in the caller's transaction (ctx), so
// adding or activating professionals and changing the plan are serialized; a business without a
// subscription is unlimited.
type ProfessionalLimits interface {
	LockProfessionalLimit(ctx context.Context, businessID uuid.UUID) (Limit, error)
}

// Entitlements answers whether a business may be visible and take bookings (demo running or
// paid). Used by search (T4.6) and bookings (Phase 6).
type Entitlements interface {
	Entitled(ctx context.Context, businessID uuid.UUID) (bool, error)
	// EntitledAmong returns the subset of ids that are entitled now (one query for a page of
	// search results).
	EntitledAmong(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error)
}

// Features is what the plan of a business includes (phase PG, docs/plan/free-plan.md).
type Features struct {
	// MonthlyAppointments bounds the online appointments of a month (nil: unlimited).
	MonthlyAppointments *int
	// WhatsAppMessages caps the WhatsApp notices of a month (0: emails only; emails always go).
	WhatsAppMessages int
	// AssistantMessages caps the customer messages the assistant answers in a month (0: no
	// assistant); a voice note counts one per started 30 seconds.
	AssistantMessages int
	// PoweredByBooka shows "Hecho con Booka" on the public page.
	PoweredByBooka bool
}

// PlanFeatures tells what the plan of a business includes. Without a plan (demo or pending
// payment) or without a subscription, everything is included as in the demo.
type PlanFeatures interface {
	FeaturesOf(ctx context.Context, businessID uuid.UUID) (Features, error)
}

// Summary is what a business's own staff sees of its subscription.
type Summary struct {
	Status      string // TRIALING, PENDING_PAYMENT, ACTIVE, PAST_DUE, EXPIRED, CANCELED ("" if none)
	TrialEndsAt *time.Time
	Entitled    bool
	PlanKey     string // "" without a plan (demo or pending payment)
	PlanName    string
	// MaxProfessionals bounds the ACTIVE professionals (nil: unlimited).
	MaxProfessionals *int
	// The paid period (ADR-0024): BillingPeriod MONTHLY or ANNUAL ("" without one) and its end;
	// Credit is the balance in favor (minor units of Currency, the plan's currency);
	// PaymentMethod how the owner sees the card of the automatic renewal ("" without one).
	BillingPeriod string
	PeriodEnd     *time.Time
	Credit        int64
	Currency      string
	PaymentMethod string
	// CancelAtPeriodEnd: the owner canceled the renewal; the plan ends at PeriodEnd (ADR-0026).
	CancelAtPeriodEnd bool
}

// Summaries returns a business's subscription summary. The caller authorizes the request.
type Summaries interface {
	SummaryOf(ctx context.Context, businessID uuid.UUID) (Summary, error)
}

// ChannelUnknown is the acquisition channel of a business that did not name one (task M3,
// ADR-0028): the businesses module asks how a new business heard about the platform, and the
// platform administrator records the spend per channel, which gives the CAC per channel.
const ChannelUnknown = "UNKNOWN"

// AcquisitionChannels are the channels a business may name and the spend is recorded under.
var AcquisitionChannels = []string{"INSTAGRAM", "FACEBOOK", "TIKTOK", "GOOGLE", "WHATSAPP", "REFERRAL", "EVENT", "OTHER"}

// ValidChannel tells whether c is one of AcquisitionChannels.
func ValidChannel(c string) bool {
	for _, x := range AcquisitionChannels {
		if c == x {
			return true
		}
	}
	return false
}

// Acquisitions records the channel of a new business (one of AcquisitionChannels, or "" for
// ChannelUnknown). Called in the transaction of the creation (ctx), after StartSubscription; the
// record survives the purge of the business.
type Acquisitions interface {
	RecordAcquisition(ctx context.Context, businessID uuid.UUID, channel string) error
}

// Booka Clínica (C1.5, ADR-0034): the status of the product of a business.
const (
	ClinicalActive   = "ACTIVE"    // the clinical backend serves the business normally
	ClinicalReadOnly = "READ_ONLY" // the product ended: its records are kept and only read
)

// ClinicalProducts tells the identity module the status of Booka Clínica of a business when it
// issues a clinical token. ok is false when the business never had the product.
type ClinicalProducts interface {
	ClinicalStatus(ctx context.Context, businessID uuid.UUID) (status string, ok bool, err error)
}

// ClinicalStatuses tells the status of Booka Clínica of a business without touching it (PC-C3):
// for the business selector, where listing a business must not count as its first use.
type ClinicalStatuses interface {
	PeekClinicalStatus(ctx context.Context, businessID uuid.UUID) (status string, ok bool, err error)
}
