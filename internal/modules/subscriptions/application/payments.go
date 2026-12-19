package application

// Payments of plans (phase 11B, task 11B.2, ADR-0024): the owner checks out a plan and period,
// pays at the gateway (simulated while Wompi or Mercado Pago is negotiated) and the gateway's
// signed event activates the plan. Events are applied once; the amount and currency must match
// the payment. Card data never reaches the platform: the gateway keeps it and returns a token
// for the automatic renewal (11B.3).

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// Audited actions of payments.
const (
	AuditPaymentCreated  = "payment.created"
	AuditPaymentDeclined = "payment.declined"
	AuditPaymentMismatch = "payment.mismatch"
	AuditPaid            = "subscription.paid"
)

// Errors of payments.
var (
	ErrPaymentsDisabled     = errors.New("subscriptions: payments are not available")
	ErrPaymentNotFound      = errors.New("subscriptions: payment not found")
	ErrInvalidSignature     = errors.New("subscriptions: invalid payment event")
	ErrDuplicateTransaction = errors.New("subscriptions: the gateway transaction is already recorded")
	ErrGateway              = errors.New("subscriptions: the payment gateway failed")
)

// CodeInvalidPeriod is the field error code of a period that is not MONTHLY nor ANNUAL.
const CodeInvalidPeriod = "INVALID_PERIOD"

// GatewayCredit names payments the business's credit paid in full (nothing was charged).
const GatewayCredit = "credit"

// MaxPaymentsListed bounds the list of a business's payments.
const MaxPaymentsListed = 50

// CheckoutRequest is what the gateway needs to collect a payment.
type CheckoutRequest struct {
	Reference   string
	Description string
	Amount      int64 // minor units
	Currency    string
	ReturnURL   string // where the gateway sends the payer back (see PaymentReturnURL)
}

// GatewayEvent is a verified notification of the gateway about a payment.
type GatewayEvent struct {
	ID          string // unique per gateway: events are applied once
	Reference   string
	Transaction string
	Status      domain.PaymentStatus
	Amount      int64
	Currency    string
	// Token and MethodLabel: the card the gateway keeps for the automatic renewal.
	Token       string
	MethodLabel string
}

// PaymentGateway is the payment provider (ADR-0024): the simulated one now, Wompi or Mercado
// Pago later.
type PaymentGateway interface {
	Name() string
	// CreateCheckout returns the URL of the gateway's payment page.
	CreateCheckout(ctx context.Context, r CheckoutRequest) (string, error)
	// ParseEvent verifies a notification (signature) and reads it; ErrInvalidSignature otherwise.
	ParseEvent(body []byte, header func(string) string) (GatewayEvent, error)
	// Charge charges a stored card (automatic renewal, ADR-0025).
	Charge(ctx context.Context, r ChargeRequest) (ChargeResult, error)
}

// PaymentsTx is the persistence of payments inside a transaction.
type PaymentsTx interface {
	InsertPayment(ctx context.Context, p domain.Payment) error
	// UpdatePayment returns ErrDuplicateTransaction for a gateway transaction already recorded.
	UpdatePayment(ctx context.Context, p domain.Payment) error
	// PaymentByReference and PaymentOfBusiness return ErrPaymentNotFound when absent.
	PaymentByReference(ctx context.Context, reference string, forUpdate bool) (domain.Payment, error)
	PaymentOfBusiness(ctx context.Context, businessID, id uuid.UUID) (domain.Payment, error)
	PaymentsOfBusiness(ctx context.Context, businessID uuid.UUID, limit int) ([]domain.Payment, error)
	// RecordPaymentEvent stores an event; false if it was already received.
	RecordPaymentEvent(ctx context.Context, gateway, eventID, reference, status string, at time.Time) (bool, error)
	// PendingPayments returns the references of the PENDING payments of a gateway created between
	// from and to (oldest first; the reconciliation, ADR-0036).
	PendingPayments(ctx context.Context, gateway string, from, to time.Time, limit int) ([]string, error)
}

// SetPayments plugs the payment gateway (composition root only, before serving); returnURL is the
// frontend's page the payer comes back to. Without a gateway, checkouts are ErrPaymentsDisabled.
func (s *Service) SetPayments(gw PaymentGateway, returnURL string) {
	s.gateway, s.returnURL = gw, returnURL
}

// CheckoutInput is a plan and period to pay.
type CheckoutInput struct{ Plan, Period string }

// CheckoutResult is the payment created and the gateway's page to pay it ("" when the
// business's credit paid it in full and the plan is already active).
type CheckoutResult struct {
	Payment     domain.Payment
	CheckoutURL string
}

// Checkout starts the payment of a plan and period for a business (OWNER, PLATFORM_ADMIN). The
// plan must be offered and the ACTIVE professionals must fit in it (*PlanTooSmallError); the
// plan and period already paid is ErrAlreadySubscribed (the renewal is automatic). A quote the
// credit covers applies at once without the gateway. With a gateway that charges the stored
// method at the checkout (Wompi, ADR-0036) and a stored method, the method is charged and there
// is no checkout page: the payment comes back decided, or PENDING until its event.
func (s *Service) Checkout(ctx context.Context, p contract.Principal, businessID uuid.UUID, in CheckoutInput) (CheckoutResult, error) {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, contract.RolesOwner...); err != nil {
		return CheckoutResult{}, err
	}
	var verr ValidationError
	if !domain.IsPlanKey(in.Plan) {
		verr.add("plan", required(in.Plan, CodeInvalidPlan))
	}
	period, err := domain.ParsePeriod(in.Period)
	if err != nil {
		verr.add("period", required(in.Period, CodeInvalidPeriod))
	}
	if err := verr.orNil(); err != nil {
		return CheckoutResult{}, err
	}
	if s.gateway == nil {
		return CheckoutResult{}, ErrPaymentsDisabled
	}
	var pay domain.Payment
	var planName, storedToken string
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		sub, err := tx.SubscriptionByBusiness(ctx, businessID, true)
		if err != nil {
			return err
		}
		storedToken = sub.PaymentToken
		plan, err := tx.PlanByKey(ctx, in.Plan, false)
		if err != nil {
			return err
		}
		if plan.Free() {
			return ErrPlanNotPurchasable
		}
		if !plan.Active {
			return ErrPlanInactive
		}
		if err := s.fits(ctx, businessID, plan); err != nil {
			return err
		}
		now := s.clock.Now()
		q, err := sub.Quote(plan, period, now)
		if err != nil {
			return err
		}
		planName = plan.Name
		actor := p.UserID
		pay = domain.Payment{
			ID: uuid.Must(uuid.NewV7()), BusinessID: businessID, Reference: newReference(), Kind: q.Kind,
			PlanKey: plan.Key, Period: period, Price: q.Price, CreditApplied: q.CreditApplied, Amount: q.Amount,
			Currency: plan.Currency, Status: domain.PaymentPending, Gateway: s.gateway.Name(), CreatedBy: &actor,
			CreatedAt: now, UpdatedAt: now,
		}
		if q.Amount > 0 {
			if err := tx.InsertPayment(ctx, pay); err != nil {
				return err
			}
			return tx.AppendAudit(ctx, s.paymentAudit(ctx, AuditPaymentCreated, pay).Actor(p.UserID))
		}
		// The credit pays it all: no gateway, the plan applies now.
		pay.Gateway = GatewayCredit
		if err := pay.Decide(domain.PaymentApproved, now); err != nil {
			return err
		}
		if err := tx.InsertPayment(ctx, pay); err != nil {
			return err
		}
		return s.applyApproved(ctx, tx, pay, GatewayEvent{}, now, &p.UserID)
	})
	if err != nil || pay.Status != domain.PaymentPending {
		return CheckoutResult{Payment: pay}, err
	}
	if storedToken != "" && s.storedMethodCheckout() {
		pay, err = s.chargeAtCheckout(ctx, p, pay, storedToken, planName)
		return CheckoutResult{Payment: pay}, err
	}
	url, gwErr := s.gateway.CreateCheckout(ctx, CheckoutRequest{
		Reference: pay.Reference, Amount: pay.Amount, Currency: pay.Currency, ReturnURL: s.PaymentReturnURL(pay),
		Description: planName + " · " + periodName(period),
	})
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		cur, err := tx.PaymentByReference(ctx, pay.Reference, true)
		if err != nil {
			return err
		}
		if cur.Status != domain.PaymentPending { // the gateway already decided it
			pay = cur
			return nil
		}
		if gwErr != nil {
			_ = cur.Decide(domain.PaymentError, s.clock.Now())
		} else {
			cur.CheckoutURL, cur.UpdatedAt = url, s.clock.Now()
		}
		pay = cur
		return tx.UpdatePayment(ctx, cur)
	})
	if gwErr != nil {
		return CheckoutResult{Payment: pay}, fmt.Errorf("%w: %w", ErrGateway, gwErr)
	}
	return CheckoutResult{Payment: pay, CheckoutURL: url}, err
}

// chargeAtCheckout charges the stored method for a pending checkout payment (outside the
// transactions, like the renewal) and applies the answer: a decline does not touch the
// subscription (only renewals lead to PAST_DUE); PENDING waits for the gateway's event.
func (s *Service) chargeAtCheckout(ctx context.Context, p contract.Principal, pay domain.Payment, token, planName string) (domain.Payment, error) {
	email, _ := s.accountEmail(ctx, p.UserID) // without it the gateway's receipt is not sent
	res, gwErr := s.gateway.Charge(ctx, ChargeRequest{
		Reference: pay.Reference, Token: token, Amount: pay.Amount, Currency: pay.Currency,
		Description: planName + " · " + periodName(pay.Period), CustomerEmail: email,
	})
	if gwErr != nil {
		res = ChargeResult{Status: domain.PaymentError}
	}
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		cur, err := tx.PaymentByReference(ctx, pay.Reference, true)
		if err != nil {
			return err
		}
		pay = cur
		if cur.Status != domain.PaymentPending { // its event already decided it
			return nil
		}
		cur.GatewayTransaction = res.Transaction
		if res.Status == domain.PaymentPending {
			cur.UpdatedAt = s.clock.Now()
			pay = cur
			return tx.UpdatePayment(ctx, cur)
		}
		if err := s.decide(ctx, tx, cur, GatewayEvent{Status: res.Status}, s.clock.Now()); err != nil {
			return err
		}
		pay, err = tx.PaymentByReference(ctx, pay.Reference, false)
		return err
	})
	if err == nil && gwErr != nil {
		err = fmt.Errorf("%w: %w", ErrGateway, gwErr)
	}
	return pay, err
}

// fits refuses a plan in which the business's ACTIVE professionals do not fit.
func (s *Service) fits(ctx context.Context, businessID uuid.UUID, plan domain.Plan) error {
	if s.counter == nil {
		return nil
	}
	active, err := s.counter.ActiveProfessionals(ctx, businessID)
	if err != nil {
		return err
	}
	if l := domain.LimitOf(&plan); !l.Fits(active) {
		return &PlanTooSmallError{Active: active, Max: l.Max}
	}
	return nil
}

// HandlePaymentEvent applies a notification of the gateway named gateway (public webhook). An
// event already received, about an unknown reference or about a decided payment changes nothing;
// an approval whose amount or currency differs from the payment is refused (audited) and the
// payment marked ERROR. A verified event payments do not track changes nothing either.
// ErrPaymentsDisabled for another gateway, ErrInvalidSignature.
func (s *Service) HandlePaymentEvent(ctx context.Context, gateway string, body []byte, header func(string) string) error {
	if s.gateway == nil || gateway != s.gateway.Name() {
		return ErrPaymentsDisabled
	}
	ev, err := s.gateway.ParseEvent(body, header)
	if errors.Is(err, ErrUnsupportedEvent) {
		return nil
	}
	if err != nil {
		return err
	}
	return s.applyEvent(ctx, gateway, ev)
}

// applyEvent applies a verified event of the gateway (the webhook's or the reconciliation's).
func (s *Service) applyEvent(ctx context.Context, gateway string, ev GatewayEvent) error {
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		now := s.clock.Now()
		fresh, err := tx.RecordPaymentEvent(ctx, gateway, ev.ID, ev.Reference, string(ev.Status), now)
		if err != nil || !fresh {
			return err
		}
		pay, err := tx.PaymentByReference(ctx, ev.Reference, true)
		if errors.Is(err, ErrPaymentNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if ev.Status == domain.PaymentPending || pay.Status != domain.PaymentPending {
			return nil
		}
		pay.GatewayTransaction = ev.Transaction
		if ev.Amount != pay.Amount || ev.Currency != pay.Currency {
			_ = pay.Decide(domain.PaymentError, now)
			if err := tx.UpdatePayment(ctx, pay); err != nil {
				return err
			}
			return tx.AppendAudit(ctx, s.paymentAudit(ctx, AuditPaymentMismatch, pay).
				Meta("event_amount", strconv.FormatInt(ev.Amount, 10)).Meta("event_currency", ev.Currency))
		}
		return s.decide(ctx, tx, pay, ev, now)
	})
}

// applyApproved activates the plan an approved payment bought (the subscription is locked).
func (s *Service) applyApproved(ctx context.Context, tx Tx, pay domain.Payment, ev GatewayEvent, now time.Time, actor *uuid.UUID) error {
	sub, err := tx.SubscriptionByBusiness(ctx, pay.BusinessID, true)
	if err != nil {
		return err
	}
	shortfall := sub.ApplyPayment(pay, ev.Token, ev.MethodLabel, now)
	if err := tx.UpdateSubscription(ctx, sub); err != nil {
		return err
	}
	e := s.paymentAudit(ctx, AuditPaid, pay).Meta("period_end", sub.PeriodEnd.Format(time.RFC3339)).
		Meta("credit", strconv.FormatInt(sub.Credit, 10))
	if shortfall > 0 { // S1: the credit the checkout counted on was gone; the period is shorter
		e.Meta("shortfall", strconv.FormatInt(shortfall, 10))
	}
	if actor != nil {
		e.Actor(*actor)
	}
	return tx.AppendAudit(ctx, e)
}

func (s *Service) paymentAudit(ctx context.Context, action string, p domain.Payment) *audit.Entry {
	return audit.New(ctx, s.clock.Now(), action, audit.Success).Business(p.BusinessID).Resource("payment", p.ID.String()).
		Meta("plan", p.PlanKey).Meta("period", string(p.Period)).Meta("kind", string(p.Kind)).
		Meta("amount", strconv.FormatInt(p.Amount, 10)).Meta("currency", p.Currency).Meta("gateway", p.Gateway)
}

// Payments lists the latest payments of a business (OWNER, PLATFORM_ADMIN).
func (s *Service) Payments(ctx context.Context, p contract.Principal, businessID uuid.UUID) ([]domain.Payment, error) {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, contract.RolesOwner...); err != nil {
		return nil, err
	}
	var out []domain.Payment
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		out, err = tx.PaymentsOfBusiness(ctx, businessID, MaxPaymentsListed)
		return err
	})
	return out, err
}

// Payment returns a payment of a business (OWNER, PLATFORM_ADMIN): the frontend's result page
// polls it. ErrPaymentNotFound.
func (s *Service) Payment(ctx context.Context, p contract.Principal, businessID, id uuid.UUID) (domain.Payment, error) {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, contract.RolesOwner...); err != nil {
		return domain.Payment{}, err
	}
	var out domain.Payment
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		out, err = tx.PaymentOfBusiness(ctx, businessID, id)
		return err
	})
	return out, err
}

// PaymentByReference returns a payment by its reference, without authorization: only the
// simulated gateway's checkout page uses it (the reference is random and unguessable).
func (s *Service) PaymentByReference(ctx context.Context, reference string) (domain.Payment, error) {
	var out domain.Payment
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		out, err = tx.PaymentByReference(ctx, reference, false)
		return err
	})
	return out, err
}

// PaymentReturnURL is the frontend's page the payer comes back to after paying p:
// returnURL?businessId=…&paymentId=… (the page reads the payment's status).
func (s *Service) PaymentReturnURL(p domain.Payment) string {
	q := url.Values{"businessId": {p.BusinessID.String()}, "paymentId": {p.ID.String()}}
	return s.returnURL + "?" + q.Encode()
}

// newReference is a random payment reference ("bk_" and 32 hex digits).
func newReference() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // crypto/rand.Read never fails (Go 1.24+)
	return "bk_" + hex.EncodeToString(b)
}

func periodName(p domain.Period) string {
	if p == domain.PeriodAnnual {
		return "anual"
	}
	return "mensual"
}
