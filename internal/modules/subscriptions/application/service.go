// Package application holds the subscriptions use cases (ADR-0018): starting demos, the
// administrator's adjustments and the hourly expiry.
//
// Rules (enforced by depguard): may import domain, the identity and professionals contracts and
// platform packages; no HTTP, database drivers or River.
package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	professionals "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/contract"
	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// Audited actions.
const (
	AuditTrialStarted      = "subscription.trial_started"
	AuditPendingPayment    = "subscription.pending_payment"
	AuditTrialExtended     = "subscription.trial_extended"
	AuditTrialEnded        = "subscription.trial_ended"
	AuditTrialExpired      = "subscription.expired"
	AuditCourtesyActivated = "subscription.courtesy_activated"
)

// ErrNotFound is returned when a business has no subscription (or does not exist).
var ErrNotFound = errors.New("subscriptions: not found")

// expireBatch bounds one expiry transaction; the run loops until no demo is due.
const expireBatch = 500

// MaxExtensionDays bounds an administrator's extension request.
const MaxExtensionDays = 90

// Store runs a unit of work in a transaction (joining the caller's one when ctx carries it).
type Store interface {
	WithinTx(ctx context.Context, fn func(ctx context.Context, tx Tx) error) error
}

// Tx is the persistence available inside a transaction.
type Tx interface {
	InsertSubscription(ctx context.Context, s domain.Subscription) error
	// SubscriptionByBusiness returns ErrNotFound when absent; forUpdate locks the row.
	SubscriptionByBusiness(ctx context.Context, businessID uuid.UUID, forUpdate bool) (domain.Subscription, error)
	UpdateSubscription(ctx context.Context, s domain.Subscription) error
	// SubscriptionsOf returns the subscriptions of the given businesses (missing ones omitted).
	SubscriptionsOf(ctx context.Context, businessIDs []uuid.UUID) ([]domain.Subscription, error)
	// ExpireDueTrials moves up to limit demos ended at now to Booka Gratis and returns their businesses.
	ExpireDueTrials(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error)
	// LegacyEndedSubscriptions returns the businesses still EXPIRED or PENDING_PAYMENT (phase PG).
	LegacyEndedSubscriptions(ctx context.Context) ([]uuid.UUID, error)
	AppendAudit(ctx context.Context, e *audit.Entry) error
	PlansTx
	PaymentsTx
	BillingTx
	MetricsTx
	AcquisitionTx
	ClinicalTx
	InactivityTx
}

// Authorizer is the part of the identity contract these use cases need.
type Authorizer interface {
	RequirePlatformAdmin(ctx context.Context, p contract.Principal) error
	RequireBusinessRole(ctx context.Context, p contract.Principal, businessID uuid.UUID, allowed ...contract.Role) (contract.Role, error)
}

// Service implements the subscriptions use cases.
type Service struct {
	store Store
	authz Authorizer
	clock clock.Clock
	// counter counts the ACTIVE professionals of a business for plan changes (nil: not checked;
	// set by the composition root).
	counter professionals.ActiveCounter
	// gateway collects the payments (nil: payments not available); see SetPayments.
	gateway   PaymentGateway
	returnURL string
	// emails reads the e-mails the gateway needs (nil: none sent); see SetEmails.
	emails Emails
	// purger deletes the businesses whose retention ended (nil: only notices); see SetPurger.
	purger BusinessPurger
	// pauses: the businesses their owner paused are not renewed (ADR-0029); see SetPauses.
	pauses Pauses
	// names reads the names of businesses for the metrics (nil: no names); see SetBusinessNames.
	names BusinessNames
	// profiles tells whether a business's types bring Booka Clinical (CL3; nil: only the manual
	// activation counts); see SetClinicalProfiles.
	profiles ClinicalKinds
	// fitter makes the professionals fit in Booka Gratis (phase PG; nil: untouched); see
	// SetPlanFitter.
	fitter professionals.PlanFitter
}

// SetProfessionalCounter plugs the professionals module (composition root only, before serving).
func (s *Service) SetProfessionalCounter(c professionals.ActiveCounter) { s.counter = c }

// NewService builds the service; a nil clock defaults to the system clock.
func NewService(store Store, authz Authorizer, clk clock.Clock) *Service {
	if clk == nil {
		clk = clock.System{}
	}
	return &Service{store: store, authz: authz, clock: clk}
}

// StartSubscription implements contract.Trials: the 7-day demo if ownerID never had one (one
// demo per account, ADR-0023), otherwise Booka Gratis (phase PG, PG-B3; before, PENDING_PAYMENT). It is not authorized here: only the
// businesses use cases call it, right after creating the business in the same transaction. The
// account's creations are serialized (advisory lock); the unique index on trial_owner_id is
// the safety net.
func (s *Service) StartSubscription(ctx context.Context, businessID, ownerID uuid.UUID) (bool, error) {
	var trial bool
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		if err := tx.LockOwnerTrial(ctx, ownerID); err != nil {
			return err
		}
		had, err := tx.OwnerHadTrial(ctx, ownerID)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		trial = !had
		sub := domain.NewFree(businessID, ownerID, now)
		if trial {
			sub = domain.NewTrial(businessID, ownerID, now)
		}
		if err := tx.InsertSubscription(ctx, sub); err != nil {
			return err
		}
		if !trial {
			return tx.AppendAudit(ctx, audit.New(ctx, now, AuditFreeStarted, audit.Success).
				Business(businessID).Resource("subscription", businessID.String()).Meta("plan", domain.FreePlanKey))
		}
		return tx.AppendAudit(ctx, audit.New(ctx, now, AuditTrialStarted, audit.Success).
			Business(businessID).Resource("subscription", businessID.String()).
			Meta("trial_ends_at", sub.TrialEndsAt.Format(time.RFC3339)))
	})
	return trial, err
}

// CheckNewBusiness implements contract.Trials: paid businesses have no limit, but an account
// pays its pending business before creating another one (decision of the user, 2026-11-28);
// phase PG: the business that started on Booka Gratis (the second one) counts as unpaid. It
// takes the same per-account lock as StartSubscription, so concurrent creations are serialized.
func (s *Service) CheckNewBusiness(ctx context.Context, ownerID uuid.UUID) error {
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		if err := tx.LockOwnerTrial(ctx, ownerID); err != nil {
			return err
		}
		pending, err := tx.OwnerHasPendingPayment(ctx, ownerID)
		if err != nil {
			return err
		}
		if pending {
			return subscriptions.ErrUnpaidBusinessPending
		}
		return nil
	})
}

// Now is the service's clock (the handlers evaluate a subscription at it).
func (s *Service) Now() time.Time { return s.clock.Now() }

// Entitled implements contract.Entitlements.
func (s *Service) Entitled(ctx context.Context, businessID uuid.UUID) (bool, error) {
	var ok bool
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		sub, err := tx.SubscriptionByBusiness(ctx, businessID, false)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		ok = sub.Entitled(s.clock.Now())
		return nil
	})
	return ok, err
}

// EntitledAmong implements contract.Entitlements for a batch of businesses.
func (s *Service) EntitledAmong(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := make(map[uuid.UUID]bool, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		subs, err := tx.SubscriptionsOf(ctx, ids)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		for _, sub := range subs {
			if sub.Entitled(now) {
				out[sub.BusinessID] = true
			}
		}
		return nil
	})
	return out, err
}

// SummaryOf implements contract.Summaries (the caller has authorized the request).
func (s *Service) SummaryOf(ctx context.Context, businessID uuid.UUID) (subscriptions.Summary, error) {
	var out subscriptions.Summary
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		sub, err := tx.SubscriptionByBusiness(ctx, businessID, false)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		out = subscriptions.Summary{Status: string(sub.Status), TrialEndsAt: sub.TrialEndsAt, Entitled: sub.Entitled(s.clock.Now())}
		plan, err := planOf(ctx, tx, sub, false)
		if err != nil {
			return err
		}
		if plan != nil {
			out.PlanKey, out.PlanName, out.Currency = plan.Key, plan.Name, plan.Currency
		}
		out.BillingPeriod, out.PeriodEnd, out.Credit = string(sub.Period), sub.PeriodEnd, sub.Credit
		out.PaymentMethod, out.CancelAtPeriodEnd = sub.PaymentMethodLabel, sub.CancelAtPeriodEnd
		if l := domain.LimitOf(plan); !l.Unlimited {
			out.MaxProfessionals = &l.Max
		}
		return nil
	})
	return out, err
}

// Get returns a business's subscription (PLATFORM_ADMIN).
func (s *Service) Get(ctx context.Context, p contract.Principal, businessID uuid.UUID) (domain.Subscription, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return domain.Subscription{}, err
	}
	var sub domain.Subscription
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		sub, err = tx.SubscriptionByBusiness(ctx, businessID, false)
		return err
	})
	return sub, err
}

// ExtendTrial gives a running or expired demo `days` more days counted from now
// (PLATFORM_ADMIN).
func (s *Service) ExtendTrial(ctx context.Context, p contract.Principal, businessID uuid.UUID, days int) (domain.Subscription, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return domain.Subscription{}, err
	}
	if days < 1 || days > MaxExtensionDays {
		return domain.Subscription{}, domain.ErrInvalidExtension
	}
	return s.change(ctx, p, businessID, AuditTrialExtended, func(sub *domain.Subscription, now time.Time) (bool, error) {
		return true, sub.ExtendTrial(now.Add(time.Duration(days)*24*time.Hour), now)
	})
}

// EndTrial ends a running demo now (PLATFORM_ADMIN, PC-C16): for support, and to test in QA a
// business without entitlement (Booka Clinical read-only). Audited.
func (s *Service) EndTrial(ctx context.Context, p contract.Principal, businessID uuid.UUID) (domain.Subscription, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return domain.Subscription{}, err
	}
	return s.change(ctx, p, businessID, AuditTrialEnded, func(sub *domain.Subscription, now time.Time) (bool, error) {
		return true, sub.EndTrial(now)
	})
}

// ActivateCourtesy marks the subscription ACTIVE without payment (PLATFORM_ADMIN), until the
// payments phase exists.
func (s *Service) ActivateCourtesy(ctx context.Context, p contract.Principal, businessID uuid.UUID) (domain.Subscription, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return domain.Subscription{}, err
	}
	return s.change(ctx, p, businessID, AuditCourtesyActivated, func(sub *domain.Subscription, now time.Time) (bool, error) {
		return sub.ActivateCourtesy(now), nil
	})
}

func (s *Service) change(ctx context.Context, p contract.Principal, businessID uuid.UUID, action string,
	apply func(*domain.Subscription, time.Time) (bool, error)) (domain.Subscription, error) {
	var sub domain.Subscription
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		var err error
		if sub, err = tx.SubscriptionByBusiness(ctx, businessID, true); err != nil {
			return err
		}
		now := s.clock.Now()
		changed, err := apply(&sub, now)
		if err != nil || !changed {
			return err
		}
		if err := tx.UpdateSubscription(ctx, sub); err != nil {
			return err
		}
		e := audit.New(ctx, now, action, audit.Success).Actor(p.UserID).Business(businessID).
			Resource("subscription", businessID.String()).Meta("status", string(sub.Status))
		if sub.TrialEndsAt != nil {
			e.Meta("trial_ends_at", sub.TrialEndsAt.Format(time.RFC3339))
		}
		return tx.AppendAudit(ctx, e)
	})
	return sub, err
}

// ExpireDueTrials moves ended demos to Booka Gratis (hourly River job; phase PG, before EXPIRED)
// and fits their professionals in it. Each one is audited without actor (system). Returns how many.
func (s *Service) ExpireDueTrials(ctx context.Context) (int, error) {
	total := 0
	for {
		var n int
		err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
			now := s.clock.Now()
			ids, err := tx.ExpireDueTrials(ctx, now, expireBatch)
			if err != nil {
				return err
			}
			for _, id := range ids {
				if err := tx.AppendAudit(ctx, audit.New(ctx, now, AuditTrialExpired, audit.Success).
					Business(id).Resource("subscription", id.String()).Meta("source", "job").Meta("plan", domain.FreePlanKey)); err != nil {
					return err
				}
				sub, err := tx.SubscriptionByBusiness(ctx, id, false)
				if err != nil {
					return err
				}
				if err := s.fitFree(ctx, tx, sub); err != nil {
					return err
				}
				if err := tx.EnqueueNotice(ctx, Notice{BusinessID: id, Kind: NoticeExpired, Date: now}); err != nil {
					return err
				}
			}
			n = len(ids)
			return nil
		})
		if err != nil {
			return total, err
		}
		total += n
		if n < expireBatch {
			return total, nil
		}
	}
}
