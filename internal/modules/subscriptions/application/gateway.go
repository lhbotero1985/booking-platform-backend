package application

// Optional capabilities of a payment gateway (ADR-0036). PaymentGateway is what every gateway
// does; Wompi also stores a payment method outside its checkout (payment sources), charges it at
// the checkout and answers lookups of transactions for the reconciliation.

import (
	"context"
	"errors"
)

// Errors of the optional capabilities.
var (
	// ErrUnsupportedEvent is a verified notification about something payments do not track (for
	// instance a Nequi token): the webhook answers 200 and nothing changes.
	ErrUnsupportedEvent = errors.New("subscriptions: payment event not tracked")
	// ErrMethodDeclined means the gateway refused to store the payment method.
	ErrMethodDeclined = errors.New("subscriptions: the payment method was declined")
	// ErrInvalidAcceptance means the gateway refused the acceptance of its terms or of the
	// processing of personal data (missing or expired).
	ErrInvalidAcceptance = errors.New("subscriptions: invalid acceptance of the gateway's terms")
)

// MethodSetup is what a client needs to tokenize a payment method with the gateway: its public
// key and API and the documents the payer accepts (the tokens prove the acceptance).
type MethodSetup struct {
	Gateway           string
	PublicKey         string
	APIBaseURL        string
	TermsURL          string
	TermsToken        string
	PersonalDataURL   string
	PersonalDataToken string
}

// Payment method types a payer can store.
const (
	MethodCard  = "CARD"
	MethodNequi = "NEQUI"
)

// SaveMethodRequest stores a payment method tokenized by the client. Brand and LastFour are the
// client's hint for the label (what the gateway answered when tokenizing a card).
type SaveMethodRequest struct {
	Type              string
	Token             string
	TermsToken        string
	PersonalDataToken string
	CustomerEmail     string
	Brand             string
	LastFour          string
}

// SavedMethod is the stored method: the token the renewals charge and the owner's label.
type SavedMethod struct {
	Token string
	Label string
}

// MethodGateway stores payment methods outside the checkout (Wompi payment sources).
type MethodGateway interface {
	MethodSetup(ctx context.Context) (MethodSetup, error)
	// SaveMethod returns ErrMethodDeclined or ErrInvalidAcceptance when the gateway refuses it.
	SaveMethod(ctx context.Context, r SaveMethodRequest) (SavedMethod, error)
}

// StoredMethodCheckout is a gateway whose checkout charges the stored payment method, when
// there is one, instead of sending the payer to its page.
type StoredMethodCheckout interface {
	ChargesStoredMethodAtCheckout() bool
}

// TransactionLookup reads the gateway's latest transaction of a payment reference (the
// reconciliation of events that never arrived); found is false when there is none yet.
type TransactionLookup interface {
	LookupTransaction(ctx context.Context, reference string) (ev GatewayEvent, found bool, err error)
}
