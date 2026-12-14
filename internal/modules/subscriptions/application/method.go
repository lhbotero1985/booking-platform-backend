package application

// The payment method of the automatic renewal (ADR-0036, option B): the client tokenizes a card
// or a Nequi account with the gateway (card data never reaches this API) and the owner stores it
// here; the renewals and, with Wompi, the checkout charge it.

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
)

// AuditPaymentMethodSaved is audited when an owner stores a payment method.
const AuditPaymentMethodSaved = "subscription.payment_method_saved"

// Field error codes of a payment method.
const (
	CodeInvalidMethodType = "INVALID_METHOD_TYPE"
	CodeInvalidToken      = "INVALID_TOKEN"
	CodeInvalidBrand      = "INVALID_BRAND"
	CodeInvalidLastFour   = "INVALID_LAST_FOUR"
)

// Bounds of the tokens a client sends (the gateway's own formats are far shorter).
const (
	maxMethodToken     = 512
	maxAcceptanceToken = 4096
)

var (
	methodTokenRe = regexp.MustCompile(`^[A-Za-z0-9_.:-]+$`)
	acceptanceRe  = regexp.MustCompile(`^[A-Za-z0-9_.=-]+$`)
	brandRe       = regexp.MustCompile(`^[A-Za-z][A-Za-z ]{1,19}$`)
	lastFourRe    = regexp.MustCompile(`^[0-9]{4}$`)
)

// Emails reads the e-mails the gateway needs (identity contract): the account that stores a
// method and, for the renewals, the owners of a business.
type Emails interface {
	AccountEmail(ctx context.Context, userID uuid.UUID) (string, error)
	OwnerEmails(ctx context.Context, businessID uuid.UUID) ([]string, error)
}

// SetEmails plugs the identity module (composition root only, before serving).
func (s *Service) SetEmails(e Emails) { s.emails = e }

// SavePaymentMethodInput is a method tokenized by the client.
type SavePaymentMethodInput struct {
	Type, Token, TermsToken, PersonalDataToken, Brand, LastFour string
}

// PaymentMethodSetup returns what the owner's client needs to tokenize a method with the
// gateway (OWNER, PLATFORM_ADMIN). ErrPaymentsDisabled without a gateway that stores methods.
func (s *Service) PaymentMethodSetup(ctx context.Context, p contract.Principal, businessID uuid.UUID) (MethodSetup, error) {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, contract.RolesOwner...); err != nil {
		return MethodSetup{}, err
	}
	mg, ok := s.gateway.(MethodGateway)
	if !ok {
		return MethodSetup{}, ErrPaymentsDisabled
	}
	setup, err := mg.MethodSetup(ctx)
	if err != nil {
		return MethodSetup{}, fmt.Errorf("%w: %w", ErrGateway, err)
	}
	return setup, nil
}

// SavePaymentMethod stores the method for the automatic renewal, replacing the previous one
// (OWNER, PLATFORM_ADMIN), and returns its label. The gateway stores it first (outside the
// database transaction); ErrMethodDeclined or ErrInvalidAcceptance when it refuses it. A PAST_DUE
// subscription is retried by the next billing run. Audited.
func (s *Service) SavePaymentMethod(ctx context.Context, p contract.Principal, businessID uuid.UUID, in SavePaymentMethodInput) (string, error) {
	if _, err := s.authz.RequireBusinessRole(ctx, p, businessID, contract.RolesOwner...); err != nil {
		return "", err
	}
	in.Type = strings.ToUpper(strings.TrimSpace(in.Type))
	in.Token, in.Brand, in.LastFour = strings.TrimSpace(in.Token), strings.TrimSpace(in.Brand), strings.TrimSpace(in.LastFour)
	var verr ValidationError
	if in.Type != MethodCard && in.Type != MethodNequi {
		verr.add("type", required(in.Type, CodeInvalidMethodType))
	}
	if len(in.Token) > maxMethodToken || !methodTokenRe.MatchString(in.Token) {
		verr.add("token", required(in.Token, CodeInvalidToken))
	}
	for field, v := range map[string]string{"termsAcceptanceToken": in.TermsToken, "personalDataAcceptanceToken": in.PersonalDataToken} {
		if len(v) > maxAcceptanceToken || !acceptanceRe.MatchString(v) {
			verr.add(field, required(v, CodeInvalidToken))
		}
	}
	if in.Brand != "" && !brandRe.MatchString(in.Brand) {
		verr.add("brand", CodeInvalidBrand)
	}
	if in.LastFour != "" && !lastFourRe.MatchString(in.LastFour) {
		verr.add("lastFour", CodeInvalidLastFour)
	}
	if err := verr.orNil(); err != nil {
		return "", err
	}
	mg, ok := s.gateway.(MethodGateway)
	if !ok {
		return "", ErrPaymentsDisabled
	}
	// The business must have a subscription before the gateway stores anything.
	if err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		_, err := tx.SubscriptionByBusiness(ctx, businessID, false)
		return err
	}); err != nil {
		return "", err
	}
	email, err := s.accountEmail(ctx, p.UserID)
	if err != nil {
		return "", err
	}
	saved, err := mg.SaveMethod(ctx, SaveMethodRequest{
		Type: in.Type, Token: in.Token, TermsToken: in.TermsToken, PersonalDataToken: in.PersonalDataToken,
		CustomerEmail: email, Brand: in.Brand, LastFour: in.LastFour,
	})
	switch {
	case err == nil:
	case errors.Is(err, ErrMethodDeclined), errors.Is(err, ErrInvalidAcceptance):
		return "", err
	default:
		return "", fmt.Errorf("%w: %w", ErrGateway, err)
	}
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		sub, err := tx.SubscriptionByBusiness(ctx, businessID, true)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		sub.SetPaymentMethod(saved.Token, saved.Label, now)
		if err := tx.UpdateSubscription(ctx, sub); err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.New(ctx, now, AuditPaymentMethodSaved, audit.Success).Business(businessID).
			Resource("subscription", businessID.String()).Actor(p.UserID).Meta("type", in.Type).Meta("gateway", s.gateway.Name()))
	})
	if err != nil {
		return "", err
	}
	return saved.Label, nil
}

// accountEmail is the e-mail of an account ("" without the identity module or the account).
func (s *Service) accountEmail(ctx context.Context, userID uuid.UUID) (string, error) {
	if s.emails == nil {
		return "", nil
	}
	return s.emails.AccountEmail(ctx, userID)
}

// ownerEmail is the e-mail of the first active owner of a business (the receipts of the
// renewals); "" when there is none. A failure to read it does not stop a charge.
func (s *Service) ownerEmail(ctx context.Context, businessID uuid.UUID) string {
	if s.emails == nil {
		return ""
	}
	emails, err := s.emails.OwnerEmails(ctx, businessID)
	if err != nil || len(emails) == 0 {
		return ""
	}
	return emails[0]
}

// storedMethodCheckout reports whether the gateway charges a stored method at the checkout.
func (s *Service) storedMethodCheckout() bool {
	sm, ok := s.gateway.(StoredMethodCheckout)
	return ok && sm.ChargesStoredMethodAtCheckout()
}
