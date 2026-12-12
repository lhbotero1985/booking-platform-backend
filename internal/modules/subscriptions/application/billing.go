package application

// Billing run (phase 11B, task 11B.3, ADR-0025, decisions of the user 2026-11-28): every hour the
// worker renews the paid periods that ended (the card is charged; a failure leaves the
// subscription PAST_DUE and it is retried once a day, 3 times, then it expires), notices the
// owners (demo ending, charge failed, expired, deletion ahead) and deletes the businesses whose
// retention ended (30 days after expiring or, never paid, after their creation; 7 days after the
// notice at least).

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Audited actions of the billing run.
const (
	AuditPastDue = "subscription.past_due"
	AuditExpired = "subscription.expired"
	AuditPurged  = "business.purged"
)

// Kinds of notices to the owners.
const (
	NoticeTrialEnding     = "TRIAL_ENDING"
	NoticePaymentFailed   = "PAYMENT_FAILED"
	NoticeExpired         = "EXPIRED"
	NoticeDeletionWarning = "DELETION_WARNING"
)

// billingBatch bounds one step of the billing run.
const billingBatch = 200

// Notice is an email to the owners of a business; Date is what it is about (end of the demo,
// next charge, deletion).
type Notice struct {
	BusinessID uuid.UUID
	Kind       string
	Date       time.Time
}

// BillingTx is the persistence of the billing run inside a transaction.
type BillingTx interface {
	DueRenewals(ctx context.Context, now time.Time, limit int) ([]uuid.UUID, error)
	TrialsEndingBy(ctx context.Context, until time.Time, limit int) ([]uuid.UUID, error)
	DeletionNoticesDue(ctx context.Context, since time.Time, limit int) ([]uuid.UUID, error)
	PurgesDue(ctx context.Context, cutoff time.Time, limit int) ([]uuid.UUID, error)
	// EnqueueNotice queues the email in this transaction (sent only if it commits).
	EnqueueNotice(ctx context.Context, n Notice) error
}

// ChargeRequest charges a stored card (the automatic renewal).
type ChargeRequest struct {
	Reference   string
	Token       string
	Amount      int64
	Currency    string
	Description string
	// CustomerEmail receives the gateway's receipt (an owner of the business; may be empty).
	CustomerEmail string
}

// ChargeResult is the gateway's answer to a charge: APPROVED, DECLINED or ERROR, or PENDING when
// it decides later (its event then decides the payment).
type ChargeResult struct {
	Status      domain.PaymentStatus
	Transaction string
}

// BusinessPurger deletes a business and all its data (ADR-0025): PurgeBusiness inside the
// caller's transaction (ctx), DeleteFiles (its images) after it commits.
type BusinessPurger interface {
	PurgeBusiness(ctx context.Context, businessID uuid.UUID) error
	DeleteFiles(ctx context.Context, businessID uuid.UUID) error
}

// Pauses tells whether the owner paused a business (ADR-0029): its renewal is not charged.
type Pauses interface {
	Inactive(ctx context.Context, businessID uuid.UUID) (bool, error)
}

// SetPauses plugs the businesses' pauses into the renewals (composition root only, before
// serving); without it every due renewal is charged.
func (s *Service) SetPauses(p Pauses) { s.pauses = p }

// SetPurger plugs the deletion of businesses (composition root only, before serving); without it
// the retention only notices.
func (s *Service) SetPurger(p BusinessPurger) { s.purger = p }

// RunBilling runs the renewals, the notices and the retention (hourly job). A failure of one
// business does not stop the others; the errors are returned together.
func (s *Service) RunBilling(ctx context.Context) error {
	var errs []error
	now := s.clock.Now()
	ids, err := s.batch(ctx, func(ctx context.Context, tx Tx) ([]uuid.UUID, error) {
		return tx.DueRenewals(ctx, now, billingBatch)
	})
	errs = append(errs, err)
	for _, id := range ids {
		if err := s.renew(ctx, id); err != nil {
			errs = append(errs, fmt.Errorf("renew %s: %w", id, err))
		}
	}
	errs = append(errs, s.trialNotices(ctx), s.deletionNotices(ctx))
	if s.purger != nil {
		ids, err := s.batch(ctx, func(ctx context.Context, tx Tx) ([]uuid.UUID, error) {
			return tx.PurgesDue(ctx, s.clock.Now().Add(-domain.RetentionPeriod), billingBatch)
		})
		errs = append(errs, err)
		for _, id := range ids {
			if err := s.purge(ctx, id); err != nil {
				errs = append(errs, fmt.Errorf("purge %s: %w", id, err))
			}
		}
	}
	return errors.Join(errs...)
}

func (s *Service) batch(ctx context.Context, f func(context.Context, Tx) ([]uuid.UUID, error)) ([]uuid.UUID, error) {
	var ids []uuid.UUID
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		ids, err = f(ctx, tx)
		return err
	})
	return ids, err
}

// renew charges the next period of one business. The charge runs outside the transactions: the
// first one records the payment and leases the charge (no second charge starts meanwhile), the
// second one applies the gateway's answer.
func (s *Service) renew(ctx context.Context, businessID uuid.UUID) error {
	paused := false
	if s.pauses != nil {
		var err error
		if paused, err = s.pauses.Inactive(ctx, businessID); err != nil {
			return err
		}
	}
	var pay domain.Payment
	var token string
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		sub, err := tx.SubscriptionByBusiness(ctx, businessID, true)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		if !sub.RenewalDue(now) {
			return nil
		}
		// The owner canceled the renewal (ADR-0026) or paused the business (ADR-0029): the plan
		// ends, no charge.
		reason := ""
		switch {
		case sub.EndCanceled(now):
			reason = "renewal_canceled"
		case paused && sub.EndPaused(now):
			reason = "business_inactive"
		}
		if reason != "" {
			if err := tx.UpdateSubscription(ctx, sub); err != nil {
				return err
			}
			if err := tx.AppendAudit(ctx, audit.New(ctx, now, AuditExpired, audit.Success).Business(businessID).
				Resource("subscription", businessID.String()).Meta("reason", reason).Meta("source", "job")); err != nil {
				return err
			}
			return tx.EnqueueNotice(ctx, Notice{BusinessID: businessID, Kind: NoticeExpired, Date: *sub.ExpiredAt})
		}
		plan, err := tx.PlanByKey(ctx, sub.PlanKey, false)
		if err != nil {
			return err
		}
		q := sub.RenewalQuote(plan)
		pay = domain.Payment{
			ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, Reference: newReference(), Kind: domain.KindRenewal,
			PlanKey: plan.Key, Period: sub.Period, Price: q.Price, CreditApplied: q.CreditApplied, Amount: q.Amount,
			Currency: plan.Currency, Status: domain.PaymentPending, CreatedAt: now, UpdatedAt: now,
		}
		switch {
		case q.Amount == 0: // the credit pays it
			pay.Gateway = GatewayCredit
			_ = pay.Decide(domain.PaymentApproved, now)
			if err := tx.InsertPayment(ctx, pay); err != nil {
				return err
			}
			return s.applyApproved(ctx, tx, pay, GatewayEvent{}, now, nil)
		case s.gateway == nil || sub.PaymentToken == "": // nothing to charge with
			pay = domain.Payment{}
			return s.chargeFailed(ctx, tx, &sub, now, "no_card")
		}
		pay.Gateway, token = s.gateway.Name(), sub.PaymentToken
		if err := tx.InsertPayment(ctx, pay); err != nil {
			return err
		}
		sub.LeaseCharge(now)
		if err := tx.UpdateSubscription(ctx, sub); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, s.paymentAudit(ctx, AuditPaymentCreated, pay))
	})
	if err != nil || pay.Status != domain.PaymentPending {
		return err
	}
	res, chargeErr := s.gateway.Charge(ctx, ChargeRequest{
		Reference: pay.Reference, Token: token, Amount: pay.Amount, Currency: pay.Currency,
		Description: "Renovación " + pay.PlanKey + " · " + periodName(pay.Period), CustomerEmail: s.ownerEmail(ctx, businessID),
	})
	if chargeErr != nil {
		res = ChargeResult{Status: domain.PaymentError}
	}
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		cur, err := tx.PaymentByReference(ctx, pay.Reference, true)
		if err != nil || cur.Status != domain.PaymentPending { // its event already decided it
			return err
		}
		now := s.clock.Now()
		cur.GatewayTransaction = res.Transaction
		if res.Status == domain.PaymentPending { // the gateway's event will decide it
			if err := tx.UpdatePayment(ctx, cur); err != nil {
				return err
			}
			sub, err := tx.SubscriptionByBusiness(ctx, businessID, true)
			if err != nil {
				return err
			}
			next := now.Add(domain.RetryInterval)
			sub.NextChargeAt, sub.UpdatedAt = &next, now
			return tx.UpdateSubscription(ctx, sub)
		}
		return s.decide(ctx, tx, cur, GatewayEvent{Status: res.Status}, now)
	})
}

// decide applies the final status of a pending payment (gateway event or charge answer).
func (s *Service) decide(ctx context.Context, tx Tx, pay domain.Payment, ev GatewayEvent, now time.Time) error {
	if ev.MethodLabel != "" {
		pay.MethodLabel = ev.MethodLabel
	}
	if err := pay.Decide(ev.Status, now); err != nil {
		return err
	}
	if err := tx.UpdatePayment(ctx, pay); err != nil {
		return err
	}
	if ev.Status == domain.PaymentApproved {
		return s.applyApproved(ctx, tx, pay, ev, now, nil)
	}
	if err := tx.AppendAudit(ctx, s.paymentAudit(ctx, AuditPaymentDeclined, pay).Meta("status", string(ev.Status))); err != nil {
		return err
	}
	if pay.Kind != domain.KindRenewal {
		return nil
	}
	sub, err := tx.SubscriptionByBusiness(ctx, pay.BusinessID, true)
	if err != nil {
		return err
	}
	return s.chargeFailed(ctx, tx, &sub, now, string(ev.Status))
}

// chargeFailed records a failed renewal charge on the (locked) subscription and notices the
// owners: the next retry, or the expiry when the retries are over.
func (s *Service) chargeFailed(ctx context.Context, tx Tx, sub *domain.Subscription, now time.Time, reason string) error {
	expired := sub.ChargeFailed(now)
	if err := tx.UpdateSubscription(ctx, *sub); err != nil {
		return err
	}
	action, notice := AuditPastDue, Notice{BusinessID: sub.BusinessID, Kind: NoticePaymentFailed}
	if expired {
		action, notice.Kind, notice.Date = AuditExpired, NoticeExpired, now
	} else {
		notice.Date = *sub.NextChargeAt
	}
	e := audit.New(ctx, now, action, audit.Success).Business(sub.BusinessID).Resource("subscription", sub.BusinessID.String()).
		Meta("reason", reason).Meta("failures", fmt.Sprint(sub.RenewalFailures)).Meta("source", "job")
	if err := tx.AppendAudit(ctx, e); err != nil {
		return err
	}
	return tx.EnqueueNotice(ctx, notice)
}

// trialNotices notices the owners whose demo ends within TrialNoticeLead (once).
func (s *Service) trialNotices(ctx context.Context) error {
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		now := s.clock.Now()
		ids, err := tx.TrialsEndingBy(ctx, now.Add(domain.TrialNoticeLead), billingBatch)
		if err != nil {
			return err
		}
		for _, id := range ids {
			sub, err := tx.SubscriptionByBusiness(ctx, id, true)
			if err != nil {
				return err
			}
			if sub.Status != domain.StatusTrialing || sub.TrialNoticeAt != nil || sub.TrialEndsAt == nil {
				continue
			}
			sub.TrialNoticeAt, sub.UpdatedAt = &now, now
			if err := tx.UpdateSubscription(ctx, sub); err != nil {
				return err
			}
			if err := tx.EnqueueNotice(ctx, Notice{BusinessID: id, Kind: NoticeTrialEnding, Date: *sub.TrialEndsAt}); err != nil {
				return err
			}
		}
		return nil
	})
}

// deletionNotices notices the owners whose data is deleted within DeletionNoticeLead (once).
func (s *Service) deletionNotices(ctx context.Context) error {
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		now := s.clock.Now()
		ids, err := tx.DeletionNoticesDue(ctx, now.Add(domain.DeletionNoticeLead-domain.RetentionPeriod), billingBatch)
		if err != nil {
			return err
		}
		for _, id := range ids {
			sub, err := tx.SubscriptionByBusiness(ctx, id, true)
			if err != nil {
				return err
			}
			deadline := sub.RetentionDeadline()
			if deadline == nil || sub.DeletionNoticeAt != nil {
				continue
			}
			// At least DeletionNoticeLead between the notice and the deletion.
			if earliest := now.Add(domain.DeletionNoticeLead); deadline.Before(earliest) {
				deadline = &earliest
			}
			sub.DeletionNoticeAt, sub.UpdatedAt = &now, now
			if err := tx.UpdateSubscription(ctx, sub); err != nil {
				return err
			}
			if err := tx.EnqueueNotice(ctx, Notice{BusinessID: id, Kind: NoticeDeletionWarning, Date: *deadline}); err != nil {
				return err
			}
		}
		return nil
	})
}

// purge deletes one business whose retention ended and whose owners were noticed at least
// DeletionNoticeLead before. Irreversible: only the audit log remains.
func (s *Service) purge(ctx context.Context, businessID uuid.UUID) error {
	purged := false
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		sub, err := tx.SubscriptionByBusiness(ctx, businessID, true)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		subs := []domain.Subscription{sub}
		if err := markClinical(ctx, tx, subs); err != nil {
			return err
		}
		now := s.clock.Now()
		deadline := subs[0].RetentionDeadline()
		if deadline == nil || deadline.After(now) || sub.DeletionNoticeAt == nil || sub.DeletionNoticeAt.Add(domain.DeletionNoticeLead).After(now) {
			return nil
		}
		if err := tx.AppendAudit(ctx, audit.New(ctx, now, AuditPurged, audit.Success).Business(businessID).
			Resource("business", businessID.String()).Meta("status", string(sub.Status)).Meta("source", "job")); err != nil {
			return err
		}
		if err := tx.RecordPurge(ctx, businessID, sub.Status, now); err != nil {
			return err
		}
		purged = true
		return s.purger.PurgeBusiness(ctx, businessID)
	})
	if err != nil || !purged {
		return err
	}
	return s.purger.DeleteFiles(ctx, businessID)
}

// PurgeOwnedBusiness deletes now a business whose only OWNER's account was deleted (ADR-0029,
// T3, decision B), with the same deletion as the retention (every module's rows in one
// transaction, then its images; the billing history stays). Without the purger plugged it does
// nothing; an unknown business is already gone. A business that ever had Booka Clínica is kept
// (C1.5): the deletion is audited as skipped and its other members keep reading the records.
func (s *Service) PurgeOwnedBusiness(ctx context.Context, businessID uuid.UUID) error {
	if s.purger == nil {
		return nil
	}
	purged := false
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		sub, err := tx.SubscriptionByBusiness(ctx, businessID, true)
		if errors.Is(err, ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		now := s.clock.Now()
		kept, err := tx.ClinicalBusinessesAmong(ctx, []uuid.UUID{businessID})
		if err != nil {
			return err
		}
		if kept[businessID] {
			return tx.AppendAudit(ctx, audit.New(ctx, now, AuditPurged, audit.Denied).Business(businessID).
				Resource("business", businessID.String()).Meta("reason", "clinical_records_kept").Meta("source", "job"))
		}
		if err := tx.AppendAudit(ctx, audit.New(ctx, now, AuditPurged, audit.Success).Business(businessID).
			Resource("business", businessID.String()).Meta("status", string(sub.Status)).Meta("reason", "owner_account_deleted").
			Meta("source", "job")); err != nil {
			return err
		}
		if err := tx.RecordPurge(ctx, businessID, sub.Status, now); err != nil {
			return err
		}
		purged = true
		return s.purger.PurgeBusiness(ctx, businessID)
	})
	if err != nil || !purged {
		return err
	}
	return s.purger.DeleteFiles(ctx, businessID)
}
