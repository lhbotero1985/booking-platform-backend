package application

// Cancel the automatic renewal (phase 11B, P-15, ADR-0026): the OWNER stops the renewal (the plan
// ends with the paid period), resumes it while the period lasts, or removes the card (which
// cancels it). Each change is audited; a cancellation is confirmed to the owners by email.

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Audited actions of the cancellation.
const (
	AuditRenewalCanceled      = "subscription.renewal_canceled"
	AuditRenewalResumed       = "subscription.renewal_resumed"
	AuditPaymentMethodRemoved = "subscription.payment_method_removed"
)

// NoticeRenewalCanceled confirms a cancellation; its date is the end of the plan.
const NoticeRenewalCanceled = "RENEWAL_CANCELED"

// CancelRenewal stops the automatic renewal of the business (OWNER): the plan stays until the end
// of the paid period and then expires; a PAST_DUE subscription expires now. Repeating it changes
// nothing. domain.ErrNotRenewing without a renewal to cancel.
func (s *Service) CancelRenewal(ctx context.Context, p contract.Principal, businessID uuid.UUID) error {
	return s.ownerChange(ctx, p, businessID, func(ctx context.Context, tx Tx, sub *domain.Subscription, now time.Time) error {
		out, err := sub.CancelRenewal(now)
		if err != nil || out == domain.CancelUnchanged {
			return err
		}
		return s.canceled(ctx, tx, *sub, out, AuditRenewalCanceled, p, now)
	})
}

// ResumeRenewal undoes the cancellation while the paid period lasts (OWNER); it needs the card
// (domain.ErrPaymentMethodRequired). Not canceled changes nothing.
func (s *Service) ResumeRenewal(ctx context.Context, p contract.Principal, businessID uuid.UUID) error {
	return s.ownerChange(ctx, p, businessID, func(ctx context.Context, tx Tx, sub *domain.Subscription, now time.Time) error {
		changed, err := sub.ResumeRenewal(now)
		if err != nil || !changed {
			return err
		}
		if err := tx.UpdateSubscription(ctx, *sub); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, s.subAudit(ctx, AuditRenewalResumed, p, sub.BusinessID, now).
			Meta("period_end", sub.PeriodEnd.Format(time.RFC3339)))
	})
}

// RemovePaymentMethod forgets the card of the business (OWNER), which cancels the renewal as
// CancelRenewal does. Without a card it changes nothing.
func (s *Service) RemovePaymentMethod(ctx context.Context, p contract.Principal, businessID uuid.UUID) error {
	return s.ownerChange(ctx, p, businessID, func(ctx context.Context, tx Tx, sub *domain.Subscription, now time.Time) error {
		removed, out := sub.RemovePaymentMethod(now)
		if !removed {
			return nil
		}
		if out != domain.CancelUnchanged {
			return s.canceled(ctx, tx, *sub, out, AuditPaymentMethodRemoved, p, now)
		}
		if err := tx.UpdateSubscription(ctx, *sub); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, s.subAudit(ctx, AuditPaymentMethodRemoved, p, sub.BusinessID, now))
	})
}

// ownerChange runs f on the locked subscription of a business its OWNER changes.
func (s *Service) ownerChange(ctx context.Context, p contract.Principal, businessID uuid.UUID,
	f func(ctx context.Context, tx Tx, sub *domain.Subscription, now time.Time) error) error {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, contract.RolesOwner...); err != nil {
		return err
	}
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		sub, err := tx.SubscriptionByBusiness(ctx, businessID, true)
		if err != nil {
			return err
		}
		return f(ctx, tx, &sub, s.clock.Now())
	})
}

// canceled stores a cancellation, audits it and notices the owners: the end of the plan, or the
// expiry when it was PAST_DUE.
func (s *Service) canceled(ctx context.Context, tx Tx, sub domain.Subscription, out domain.CancelOutcome, action string, p contract.Principal, now time.Time) error {
	if err := tx.UpdateSubscription(ctx, sub); err != nil {
		return err
	}
	notice := Notice{BusinessID: sub.BusinessID, Kind: NoticeRenewalCanceled}
	e := s.subAudit(ctx, action, p, sub.BusinessID, now)
	if out == domain.CancelExpired { // a PAST_DUE plan canceled: down to Booka Gratis (phase PG)
		notice.Kind, notice.Date = NoticeExpired, now
		e.Meta("expired", "true").Meta("plan", domain.FreePlanKey)
		if err := s.fitFree(ctx, tx, sub); err != nil {
			return err
		}
	} else {
		notice.Date = *sub.PeriodEnd
		e.Meta("period_end", sub.PeriodEnd.Format(time.RFC3339))
	}
	if err := tx.AppendAudit(ctx, e); err != nil {
		return err
	}
	return tx.EnqueueNotice(ctx, notice)
}

func (s *Service) subAudit(ctx context.Context, action string, p contract.Principal, businessID uuid.UUID, now time.Time) *audit.Entry {
	e := audit.New(ctx, now, action, audit.Success).Business(businessID).Resource("subscription", businessID.String())
	if p.UserID != uuid.Nil {
		e.Actor(p.UserID)
	}
	return e
}
