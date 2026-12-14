package domain

// Billing (phase 11B, task 11B.2, ADR-0024, decisions of the user 2026-11-28):
//   - a business pays a plan monthly or annually;
//   - paying during the demo starts the paid period when the demo ends;
//   - changing plan or period during a paid period applies at once with proration: the unused
//     part of the current period becomes credit, the new period starts at once and the credit
//     pays part of it (or all of it: then nothing is charged and the rest stays as credit).
// Pure Go: amounts in minor units of the plan's currency.

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// Errors of billing.
var (
	ErrInvalidPeriod     = errors.New("subscriptions: invalid billing period")
	ErrAlreadySubscribed = errors.New("subscriptions: the business already pays that plan and period")
	ErrPaymentNotPending = errors.New("subscriptions: the payment is not pending")
)

// Period is how often a plan is paid.
type Period string

// Periods.
const (
	PeriodMonthly Period = "MONTHLY"
	PeriodAnnual  Period = "ANNUAL"
)

// ParsePeriod validates a period.
func ParsePeriod(s string) (Period, error) {
	switch p := Period(s); p {
	case PeriodMonthly, PeriodAnnual:
		return p, nil
	default:
		return "", ErrInvalidPeriod
	}
}

// End is when a period started at start ends.
func (p Period) End(start time.Time) time.Time {
	if p == PeriodAnnual {
		return start.AddDate(1, 0, 0)
	}
	return start.AddDate(0, 1, 0)
}

// Price is the price of the plan for a period.
func (p Plan) Price(period Period) int64 {
	if period == PeriodAnnual {
		return p.AnnualPrice
	}
	return p.MonthlyPrice
}

// PaymentKind tells what a payment buys.
type PaymentKind string

// Kinds of payments.
const (
	// KindSubscribe: a plan for a business without a paid period (demo, pending payment, expired).
	KindSubscribe PaymentKind = "SUBSCRIBE"
	// KindChange: another plan or period during a paid period (prorated, applies at once).
	KindChange PaymentKind = "CHANGE"
	// KindRenewal: the automatic charge of the next period (11B.3).
	KindRenewal PaymentKind = "RENEWAL"
)

// PaymentStatus is the state of a payment at the gateway.
type PaymentStatus string

// Statuses of payments. PENDING is the only non-final one.
const (
	PaymentPending  PaymentStatus = "PENDING"
	PaymentApproved PaymentStatus = "APPROVED"
	PaymentDeclined PaymentStatus = "DECLINED"
	PaymentError    PaymentStatus = "ERROR"
)

// ParsePaymentStatus validates a stored status.
func ParsePaymentStatus(s string) (PaymentStatus, error) {
	switch st := PaymentStatus(s); st {
	case PaymentPending, PaymentApproved, PaymentDeclined, PaymentError:
		return st, nil
	default:
		return "", errors.New("subscriptions: invalid payment status")
	}
}

// Payment is a charge of a plan to a business.
type Payment struct {
	ID         uuid.UUID
	BusinessID uuid.UUID
	Reference  string // sent to the gateway (random, unguessable)
	Kind       PaymentKind
	PlanKey    string
	Period     Period
	// Price of the period; CreditApplied is the part the business's credit pays; Amount the
	// part charged (Price = CreditApplied + Amount).
	Price, CreditApplied, Amount int64
	Currency                     string
	Status                       PaymentStatus
	Gateway                      string // "fake", later "wompi" or "mercadopago"; "credit" when nothing was charged
	GatewayTransaction           string
	CheckoutURL                  string
	MethodLabel                  string // e.g. "VISA •••• 4242"
	CreatedBy                    *uuid.UUID
	CreatedAt, UpdatedAt         time.Time
	DecidedAt                    *time.Time
}

// Decide moves a pending payment to a final status.
func (p *Payment) Decide(st PaymentStatus, now time.Time) error {
	if p.Status != PaymentPending {
		return ErrPaymentNotPending
	}
	p.Status, p.UpdatedAt, p.DecidedAt = st, now, &now
	return nil
}

// Quote is what a checkout of a plan and period costs at a moment.
type Quote struct {
	Kind          PaymentKind
	Price         int64
	CreditApplied int64
	Amount        int64
}

// Paid reports whether the business is in a paid period at now.
func (s Subscription) Paid(now time.Time) bool {
	return (s.Status == StatusActive || s.Status == StatusPastDue) && s.Period != "" && s.PeriodEnd != nil && s.PeriodEnd.After(now)
}

// unused is the value of the rest of the current paid period at now, rounded down to whole
// units (multiples of 100 minor units).
func (s Subscription) unused(now time.Time) int64 {
	if !s.Paid(now) || s.PeriodStart == nil || s.PeriodAmount <= 0 {
		return 0
	}
	total := s.PeriodEnd.Sub(*s.PeriodStart)
	left := s.PeriodEnd.Sub(now)
	if total <= 0 || left <= 0 {
		return 0
	}
	if left > total {
		left = total
	}
	v := int64(float64(s.PeriodAmount) * float64(left) / float64(total))
	return v - v%100
}

// Quote computes the checkout of plan for period at now. Buying the plan and period the
// business already pays is ErrAlreadySubscribed (the renewal is automatic).
func (s Subscription) Quote(plan Plan, period Period, now time.Time) (Quote, error) {
	q := Quote{Kind: KindSubscribe, Price: plan.Price(period)}
	credit := s.Credit
	if s.Paid(now) {
		if s.PlanKey == plan.Key && s.Period == period {
			return Quote{}, ErrAlreadySubscribed
		}
		q.Kind = KindChange
		credit += s.unused(now)
	}
	q.CreditApplied = min(credit, q.Price)
	q.Amount = q.Price - q.CreditApplied
	return q, nil
}

// ApplyPayment activates the plan an approved payment bought, at now:
//   - SUBSCRIBE: the period starts when a running demo ends, otherwise now;
//   - CHANGE: the unused part of the current period becomes credit and the new period starts now;
//   - RENEWAL: the next period follows the one that ended;
//
// the credit the payment counted on is taken from the balance. token and label, when given, are
// the card for the automatic renewal. Buying a plan with a card (SUBSCRIBE or CHANGE through the
// gateway) clears a cancellation of the renewal (the owner goes on, ADR-0026); a renewal, or a
// change the credit pays, keeps it.
//
// The credit is counted again now (phase 12, S1): a checkout quoted earlier may have counted on
// credit that has since been spent or has run out (the unused part of a period shrinks every
// day). Then the payment covers less than the price, and the new period lasts only the part it
// covers (Amount plus the credit still available); the shortfall it returns is that difference
// (0 when the payment covers the whole period).
func (s *Subscription) ApplyPayment(p Payment, token, label string, now time.Time) (shortfall int64) {
	credit := s.Credit
	start := now
	switch {
	case p.Kind == KindRenewal && s.PeriodEnd != nil:
		// The next period follows the one that ended (now if the renewal is very late).
		if start = *s.PeriodEnd; !p.Period.End(start).After(now) {
			start = now
		}
	case p.Kind == KindChange || s.Paid(now):
		credit += s.unused(now)
	case s.Status == StatusTrialing && s.TrialEndsAt != nil && s.TrialEndsAt.After(now):
		start = *s.TrialEndsAt
	}
	used := min(max(credit, 0), p.CreditApplied)
	credit -= used
	end := p.Period.End(start)
	price := p.Price
	if covered := p.Amount + used; p.Price > 0 && covered < p.Price {
		shortfall = p.Price - covered
		end = start.Add(time.Duration(float64(end.Sub(start)) * float64(covered) / float64(p.Price)))
		price = covered // the base of a later proration: what this shorter period cost
	}
	s.Status, s.PlanKey, s.Period = StatusActive, p.PlanKey, p.Period
	s.PeriodStart, s.PeriodEnd, s.PeriodAmount = &start, &end, price
	s.Credit, s.ExpiredAt, s.UpdatedAt = credit, nil, now
	s.RenewalFailures, s.NextChargeAt, s.DeletionNoticeAt = 0, nil, nil
	if token != "" && p.Kind != KindRenewal {
		s.CancelAtPeriodEnd = false
	}
	if token != "" {
		s.PaymentToken, s.PaymentMethodLabel = token, label
	}
	return shortfall
}
