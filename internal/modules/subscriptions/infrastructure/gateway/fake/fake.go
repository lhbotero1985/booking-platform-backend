// Package fake is the simulated payment gateway (ADR-0024): it stands in for Wompi or Mercado
// Pago while the contract is negotiated, never outside development and QA. Its checkout page is
// served by this API (the simulator buttons) and its events are signed like a real gateway's
// (HMAC-SHA256 of the body), so the verification path is the one production will use.
package fake

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
)

// Name of the gateway (payments.gateway, the webhook path).
const Name = "fake"

// SignatureHeader carries the signature of an event: "sha256=<hex HMAC-SHA256 of the body>".
const SignatureHeader = "X-Fake-Signature"

// Outcomes the simulator offers.
const (
	OutcomeApproved = "APPROVED"
	OutcomeDeclined = "DECLINED"
	OutcomeError    = "ERROR"
	// OutcomeApprovedCardFails approves the payment with a card whose renewal charges fail
	// (to try PAST_DUE and the expiry, ADR-0025).
	OutcomeApprovedCardFails = "APPROVED_CARD_FAILS"
)

// failingCard marks the tokens whose charges the simulator declines.
const failingCard = "fake_tok_declines_"

// Tokens a client sends to store a method with the simulator (ADR-0036): TokenOK stores a method
// whose charges are approved, TokenFails one whose charges are declined; anything else is
// declined when storing it.
const (
	TokenOK    = "fake_tok_ok"
	TokenFails = "fake_tok_fails" //nolint:gosec // G101: a public token of the simulator, not a credential
)

// Gateway implements application.PaymentGateway and application.MethodGateway.
type Gateway struct {
	secret       []byte
	checkoutBase string
}

// New builds the gateway: publicAPIURL is this API's public origin (the checkout page lives
// there); an empty secret gets a random one (events are signed and verified by this process).
func New(secret, publicAPIURL string) *Gateway {
	key := []byte(secret)
	if len(key) == 0 {
		key = []byte(random(32))
	}
	return &Gateway{secret: key, checkoutBase: strings.TrimRight(publicAPIURL, "/") + "/api/v1/payments/fake-checkout/"}
}

// Name implements application.PaymentGateway.
func (g *Gateway) Name() string { return Name }

// CreateCheckout implements application.PaymentGateway: the simulator page of the reference.
func (g *Gateway) CreateCheckout(_ context.Context, r application.CheckoutRequest) (string, error) {
	return g.checkoutBase + url.PathEscape(r.Reference), nil
}

type event struct {
	ID          string `json:"id"`
	Reference   string `json:"reference"`
	Transaction string `json:"transaction"`
	Status      string `json:"status"`
	Amount      int64  `json:"amount"`
	Currency    string `json:"currency"`
	Token       string `json:"token,omitempty"`
	MethodLabel string `json:"methodLabel,omitempty"`
}

// ParseEvent implements application.PaymentGateway.
func (g *Gateway) ParseEvent(body []byte, header func(string) string) (application.GatewayEvent, error) {
	sig, ok := strings.CutPrefix(header(SignatureHeader), "sha256=")
	got, err := hex.DecodeString(sig)
	if !ok || err != nil || !hmac.Equal(got, g.sign(body)) {
		return application.GatewayEvent{}, application.ErrInvalidSignature
	}
	var e event
	if err := json.Unmarshal(body, &e); err != nil || e.ID == "" || e.Reference == "" {
		return application.GatewayEvent{}, application.ErrInvalidSignature
	}
	st, err := domain.ParsePaymentStatus(e.Status)
	if err != nil {
		return application.GatewayEvent{}, application.ErrInvalidSignature
	}
	return application.GatewayEvent{
		ID: e.ID, Reference: e.Reference, Transaction: e.Transaction, Status: st, Amount: e.Amount,
		Currency: e.Currency, Token: e.Token, MethodLabel: e.MethodLabel,
	}, nil
}

// SignedEvent builds the event the simulator sends for a payment: the body and the value of
// SignatureHeader. An approval carries a card token for the automatic renewal.
func (g *Gateway) SignedEvent(reference, outcome string, amount int64, currency string) ([]byte, string, error) {
	e := event{
		ID: "evt_" + random(12), Reference: reference, Transaction: "fake_tx_" + random(12), Status: outcome,
		Amount: amount, Currency: currency,
	}
	switch outcome {
	case OutcomeApproved:
		e.Token, e.MethodLabel = "fake_tok_"+random(12), "VISA •••• 4242"
	case OutcomeApprovedCardFails:
		e.Status, e.Token, e.MethodLabel = OutcomeApproved, failingCard+random(12), "VISA •••• 0002"
	case OutcomeDeclined, OutcomeError:
	default:
		return nil, "", fmt.Errorf("fake gateway: unknown outcome %q", outcome)
	}
	body, err := json.Marshal(e)
	if err != nil {
		return nil, "", err
	}
	return body, "sha256=" + hex.EncodeToString(g.sign(body)), nil
}

// Charge implements application.PaymentGateway: the simulator approves every charge except those
// of the failing card (OutcomeApprovedCardFails).
func (g *Gateway) Charge(_ context.Context, r application.ChargeRequest) (application.ChargeResult, error) {
	st := domain.PaymentApproved
	if strings.HasPrefix(r.Token, failingCard) {
		st = domain.PaymentDeclined
	}
	return application.ChargeResult{Status: st, Transaction: "fake_tx_" + random(12)}, nil
}

// MethodSetup implements application.MethodGateway: no keys nor documents (the client does not
// call a real gateway; it sends TokenOK or TokenFails).
func (g *Gateway) MethodSetup(context.Context) (application.MethodSetup, error) {
	return application.MethodSetup{Gateway: Name}, nil
}

// SaveMethod implements application.MethodGateway.
func (g *Gateway) SaveMethod(_ context.Context, r application.SaveMethodRequest) (application.SavedMethod, error) {
	label := "VISA •••• 4242"
	if r.Type == application.MethodNequi {
		label = "Nequi •••• 1111"
	}
	switch r.Token {
	case TokenOK:
		return application.SavedMethod{Token: "fake_tok_" + random(12), Label: label}, nil
	case TokenFails:
		if r.Type != application.MethodNequi {
			label = "VISA •••• 0002"
		}
		return application.SavedMethod{Token: failingCard + random(12), Label: label}, nil
	default:
		return application.SavedMethod{}, application.ErrMethodDeclined
	}
}

// Sign returns the value of SignatureHeader for body (tests send their own events).
func (g *Gateway) Sign(body []byte) string { return "sha256=" + hex.EncodeToString(g.sign(body)) }

func (g *Gateway) sign(body []byte) []byte {
	m := hmac.New(sha256.New, g.secret)
	m.Write(body)
	return m.Sum(nil)
}

func random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // crypto/rand.Read never fails (Go 1.24+)
	return hex.EncodeToString(b)
}
