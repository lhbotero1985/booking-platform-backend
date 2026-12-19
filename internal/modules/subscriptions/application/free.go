package application

// Booka Gratis instead of expiring (phase PG, PG-B3, ADR-0042): a demo or a paid plan that ends
// leaves the business on the free plan with its data; the professionals that do not fit in it
// become inactive (the owner's profile first, then the oldest stay) without losing their
// appointments. Nothing is deleted 30 days later anymore.

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	professionals "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// AuditFreeStarted is audited when a business starts on Booka Gratis (an account's second one).
const AuditFreeStarted = "subscription.free_started"

// AuditConvertedToFree is audited for each legacy EXPIRED or PENDING_PAYMENT business the one-off
// command moved to Booka Gratis.
const AuditConvertedToFree = "subscription.converted_to_free"

// SetPlanFitter plugs the professionals module to fit a business into a smaller plan (composition
// root only, before serving); nil leaves the professionals as they are.
func (s *Service) SetPlanFitter(f professionals.PlanFitter) { s.fitter = f }

// fitFree makes the professionals of a business that went down to Booka Gratis fit in it, inside
// tx (ctx carries it).
func (s *Service) fitFree(ctx context.Context, tx Tx, sub domain.Subscription) error {
	if s.fitter == nil || !sub.OnFree() {
		return nil
	}
	plan, err := tx.PlanByKey(ctx, domain.FreePlanKey, false)
	if err != nil || plan.MaxProfessionals == nil {
		return err
	}
	owner := uuid.Nil
	if sub.OwnerID != nil {
		owner = *sub.OwnerID
	}
	_, err = s.fitter.FitProfessionals(ctx, sub.BusinessID, owner, *plan.MaxProfessionals)
	return err
}

// ConvertLegacyToFree is the one-off command of phase PG (PG-B3): the businesses still EXPIRED or
// PENDING_PAYMENT from before Booka Gratis go down to it, with their professionals fitted, one
// transaction each (audited, no e-mail). With apply false nothing changes: it only counts them
// (dry run). Repeating it converts nothing new. Returns how many it found (or converted before an
// error).
func (s *Service) ConvertLegacyToFree(ctx context.Context, apply bool) (int, error) {
	var ids []uuid.UUID
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		var err error
		ids, err = tx.LegacyEndedSubscriptions(ctx)
		return err
	})
	if err != nil || !apply {
		return len(ids), err
	}
	for i, id := range ids {
		err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
			sub, err := tx.SubscriptionByBusiness(ctx, id, true)
			if err != nil {
				return err
			}
			if sub.Status != domain.StatusExpired && sub.Status != domain.StatusPendingPayment {
				return nil // changed meanwhile
			}
			from, now := sub.Status, s.clock.Now()
			sub.DowngradeToFree(now)
			if err := tx.UpdateSubscription(ctx, sub); err != nil {
				return err
			}
			if err := tx.AppendAudit(ctx, audit.New(ctx, now, AuditConvertedToFree, audit.Success).Business(id).
				Resource("subscription", id.String()).Meta("source", "command").Meta("from", string(from)).
				Meta("plan", domain.FreePlanKey)); err != nil {
				return err
			}
			return s.fitFree(ctx, tx, sub)
		})
		if err != nil {
			return i, fmt.Errorf("business %s: %w", id, err)
		}
	}
	return len(ids), nil
}
