// Package wompi is the Wompi payment gateway of the subscriptions (ADR-0036): the Web Checkout
// for a payment, signed events, payment sources for the automatic renewal and the lookup of
// transactions for the reconciliation. Card data never reaches this API: the client tokenizes it
// with Wompi and only the token arrives here. Keys, secrets, tokens and Wompi's response bodies
// are never logged nor put in errors.
package wompi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
)

// Name of the gateway (payments.gateway, the webhook path).
const Name = "wompi"

// ChecksumHeader carries the checksum of an event (also in the body's signature.checksum).
const ChecksumHeader = "X-Event-Checksum"

// CheckoutPage is Wompi's Web Checkout (the same for sandbox and production: the key decides).
const CheckoutPage = "https://checkout.wompi.co/p/"

// eventTransactionUpdated is the only event payments track.
const eventTransactionUpdated = "transaction.updated"

// maxResponseBytes bounds a response of Wompi's API.
const maxResponseBytes = 1 << 20

// Config configures the gateway.
type Config struct {
	// BaseURL is Wompi's API of the environment (https://sandbox.wompi.co/v1 or production).
	BaseURL         string
	PublicKey       string
	PrivateKey      string
	EventsSecret    string
	IntegritySecret string
	// Client calls the API (nil: a client with a 15 s timeout).
	Client *http.Client
	// PollInterval and PollAttempts: how long a charge waits for its final status (defaults 1 s
	// and 5); a charge still pending after them is decided by its event or the reconciliation.
	PollInterval time.Duration
	PollAttempts int
}

// Gateway implements application.PaymentGateway, MethodGateway, StoredMethodCheckout and
// TransactionLookup.
type Gateway struct {
	cfg    Config
	client *http.Client
}

var (
	_ application.PaymentGateway       = (*Gateway)(nil)
	_ application.MethodGateway        = (*Gateway)(nil)
	_ application.StoredMethodCheckout = (*Gateway)(nil)
	_ application.TransactionLookup    = (*Gateway)(nil)
)

// New builds the gateway.
func New(c Config) *Gateway {
	c.BaseURL = strings.TrimRight(c.BaseURL, "/")
	if c.PollInterval <= 0 {
		c.PollInterval = time.Second
	}
	if c.PollAttempts <= 0 {
		c.PollAttempts = 5
	}
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	return &Gateway{cfg: c, client: client}
}

// Name implements application.PaymentGateway.
func (g *Gateway) Name() string { return Name }

// ChargesStoredMethodAtCheckout implements application.StoredMethodCheckout.
func (g *Gateway) ChargesStoredMethodAtCheckout() bool { return true }

// IntegritySignature is Wompi's integrity signature of a payment: the SHA-256 (hex) of the
// reference, the amount in cents, the currency and the integrity secret, concatenated.
func IntegritySignature(reference string, amountInCents int64, currency, secret string) string {
	sum := sha256.Sum256([]byte(reference + strconv.FormatInt(amountInCents, 10) + currency + secret))
	return hex.EncodeToString(sum[:])
}

// CreateCheckout implements application.PaymentGateway: the Web Checkout of the payment, signed
// so that the payer cannot change the amount.
func (g *Gateway) CreateCheckout(_ context.Context, r application.CheckoutRequest) (string, error) {
	q := url.Values{
		"public-key":          {g.cfg.PublicKey},
		"currency":            {r.Currency},
		"amount-in-cents":     {strconv.FormatInt(r.Amount, 10)},
		"reference":           {r.Reference},
		"signature:integrity": {IntegritySignature(r.Reference, r.Amount, r.Currency, g.cfg.IntegritySecret)},
	}
	if r.ReturnURL != "" {
		q.Set("redirect-url", r.ReturnURL)
	}
	return CheckoutPage + "?" + q.Encode(), nil
}

// event is the body of a Wompi event.
type event struct {
	Event     string          `json:"event"`
	Data      json.RawMessage `json:"data"`
	Signature struct {
		Properties []string `json:"properties"`
		Checksum   string   `json:"checksum"`
	} `json:"signature"`
	Timestamp json.Number `json:"timestamp"`
}

// transaction is a Wompi transaction as events and the API return it.
type transaction struct {
	ID            string `json:"id"`
	Reference     string `json:"reference"`
	AmountInCents int64  `json:"amount_in_cents"`
	Currency      string `json:"currency"`
	Status        string `json:"status"`
}

// ParseEvent implements application.PaymentGateway: it verifies the checksum (the values of
// signature.properties, the timestamp and the events secret) and reads transaction.updated.
// Other verified events are ErrUnsupportedEvent; anything unverifiable is ErrInvalidSignature.
func (g *Gateway) ParseEvent(body []byte, header func(string) string) (application.GatewayEvent, error) {
	var e event
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&e); err != nil || len(e.Signature.Properties) == 0 || e.Timestamp == "" {
		return application.GatewayEvent{}, application.ErrInvalidSignature
	}
	var data map[string]any
	dec = json.NewDecoder(bytes.NewReader(e.Data))
	dec.UseNumber()
	if err := dec.Decode(&data); err != nil {
		return application.GatewayEvent{}, application.ErrInvalidSignature
	}
	var b strings.Builder
	for _, p := range e.Signature.Properties {
		v, ok := lookup(data, p)
		if !ok {
			return application.GatewayEvent{}, application.ErrInvalidSignature
		}
		b.WriteString(v)
	}
	b.WriteString(e.Timestamp.String())
	b.WriteString(g.cfg.EventsSecret)
	sum := sha256.Sum256([]byte(b.String()))
	want := hex.EncodeToString(sum[:])
	got := strings.ToLower(strings.TrimSpace(e.Signature.Checksum))
	if got == "" {
		got = strings.ToLower(strings.TrimSpace(header(ChecksumHeader)))
	}
	if subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
		return application.GatewayEvent{}, application.ErrInvalidSignature
	}
	if e.Event != eventTransactionUpdated {
		return application.GatewayEvent{}, application.ErrUnsupportedEvent
	}
	var d struct {
		Transaction transaction `json:"transaction"`
	}
	if err := json.Unmarshal(e.Data, &d); err != nil || d.Transaction.ID == "" || d.Transaction.Reference == "" {
		return application.GatewayEvent{}, application.ErrInvalidSignature
	}
	return toEvent(d.Transaction), nil
}

// lookup returns the value at a dotted path of the event's data as Wompi concatenates it.
func lookup(data map[string]any, path string) (string, bool) {
	var cur any = data
	for _, k := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return "", false
		}
		if cur, ok = m[k]; !ok {
			return "", false
		}
	}
	switch v := cur.(type) {
	case string:
		return v, true
	case json.Number:
		return v.String(), true
	case bool:
		return strconv.FormatBool(v), true
	default:
		return "", false
	}
}

// toEvent maps a transaction: VOIDED on a pending payment means it was not paid (DECLINED); an
// unknown status is treated as still pending. The event's id is the transaction and its status,
// shared by the webhook and the reconciliation so that one status is applied once.
func toEvent(t transaction) application.GatewayEvent {
	return application.GatewayEvent{
		ID: t.ID + ":" + t.Status, Reference: t.Reference, Transaction: t.ID, Status: status(t.Status),
		Amount: t.AmountInCents, Currency: t.Currency,
	}
}

func status(s string) domain.PaymentStatus {
	switch s {
	case "APPROVED":
		return domain.PaymentApproved
	case "DECLINED", "VOIDED":
		return domain.PaymentDeclined
	case "ERROR":
		return domain.PaymentError
	default:
		return domain.PaymentPending
	}
}

// Charge implements application.PaymentGateway: a transaction on the stored payment source,
// followed until its final status for a few seconds. Wompi refusing the request (4xx) is an
// ERROR payment; a failure to reach it is an error.
func (g *Gateway) Charge(ctx context.Context, r application.ChargeRequest) (application.ChargeResult, error) {
	kind, sourceID, ok := splitToken(r.Token)
	if !ok {
		return application.ChargeResult{}, errors.New("wompi: invalid stored payment method")
	}
	body := map[string]any{
		"amount_in_cents":   r.Amount,
		"currency":          r.Currency,
		"signature":         IntegritySignature(r.Reference, r.Amount, r.Currency, g.cfg.IntegritySecret),
		"customer_email":    r.CustomerEmail,
		"reference":         r.Reference,
		"payment_source_id": sourceID,
	}
	if kind == application.MethodCard {
		body["payment_method"] = map[string]any{"installments": 1}
	}
	var out struct {
		Data transaction `json:"data"`
	}
	err := g.do(ctx, http.MethodPost, "/transactions", g.cfg.PrivateKey, nil, body, &out)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status >= 400 && apiErr.Status < 500 && apiErr.Status != http.StatusUnauthorized && apiErr.Status != http.StatusForbidden {
		return application.ChargeResult{Status: domain.PaymentError}, nil
	}
	if err != nil {
		return application.ChargeResult{}, err
	}
	tx := g.follow(ctx, out.Data)
	return application.ChargeResult{Status: status(tx.Status), Transaction: tx.ID}, nil
}

// follow reads a pending transaction again every PollInterval, at most PollAttempts times, until
// it is final. A failed read or the end of ctx leaves it pending: its event or the reconciliation
// decides it.
func (g *Gateway) follow(ctx context.Context, tx transaction) transaction {
	for i := 0; i < g.cfg.PollAttempts && status(tx.Status) == domain.PaymentPending; i++ {
		select {
		case <-ctx.Done():
			return tx
		case <-time.After(g.cfg.PollInterval):
		}
		var got struct {
			Data transaction `json:"data"`
		}
		if g.do(ctx, http.MethodGet, "/transactions/"+url.PathEscape(tx.ID), g.cfg.PrivateKey, nil, nil, &got) != nil {
			return tx
		}
		tx.Status = got.Data.Status
	}
	return tx
}

// splitToken reads a stored method: "CARD:<source id>" or "NEQUI:<source id>".
func splitToken(token string) (kind string, sourceID int64, ok bool) {
	kind, id, found := strings.Cut(token, ":")
	if !found || (kind != application.MethodCard && kind != application.MethodNequi) {
		return "", 0, false
	}
	n, err := strconv.ParseInt(id, 10, 64)
	if err != nil || n <= 0 {
		return "", 0, false
	}
	return kind, n, true
}

// MethodSetup implements application.MethodGateway: the acceptance tokens of Wompi's terms and of
// the processing of personal data, with their documents.
func (g *Gateway) MethodSetup(ctx context.Context) (application.MethodSetup, error) {
	type acceptance struct {
		Token     string `json:"acceptance_token"`
		Permalink string `json:"permalink"`
	}
	var out struct {
		Data struct {
			Terms        acceptance `json:"presigned_acceptance"`
			PersonalData acceptance `json:"presigned_personal_data_auth"`
		} `json:"data"`
	}
	h := map[string]string{"x-merchant-public-key": g.cfg.PublicKey}
	if err := g.do(ctx, http.MethodGet, "/merchants/info", "", h, nil, &out); err != nil {
		return application.MethodSetup{}, err
	}
	d := out.Data
	if d.Terms.Token == "" || d.PersonalData.Token == "" {
		return application.MethodSetup{}, errors.New("wompi: merchant without acceptance tokens")
	}
	return application.MethodSetup{
		Gateway: Name, PublicKey: g.cfg.PublicKey, APIBaseURL: g.cfg.BaseURL,
		TermsURL: d.Terms.Permalink, TermsToken: d.Terms.Token,
		PersonalDataURL: d.PersonalData.Permalink, PersonalDataToken: d.PersonalData.Token,
	}, nil
}

// SaveMethod implements application.MethodGateway: a payment source for the token the client
// got from Wompi. Wompi refusing it is ErrInvalidAcceptance (about the acceptance tokens) or
// ErrMethodDeclined.
func (g *Gateway) SaveMethod(ctx context.Context, r application.SaveMethodRequest) (application.SavedMethod, error) {
	body := map[string]any{
		"type": r.Type, "token": r.Token, "customer_email": r.CustomerEmail,
		"acceptance_token": r.TermsToken, "accept_personal_auth": r.PersonalDataToken,
	}
	var out struct {
		Data struct {
			ID         json.Number `json:"id"`
			Status     string      `json:"status"`
			PublicData struct {
				PhoneNumber string `json:"phone_number"`
				BIN         string `json:"bin"`
				LastFour    string `json:"last_four"`
			} `json:"public_data"`
		} `json:"data"`
	}
	err := g.do(ctx, http.MethodPost, "/payment_sources", g.cfg.PrivateKey, nil, body, &out)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status >= 400 && apiErr.Status < 500 && apiErr.Status != http.StatusUnauthorized && apiErr.Status != http.StatusForbidden {
		if apiErr.About("accept") {
			return application.SavedMethod{}, application.ErrInvalidAcceptance
		}
		return application.SavedMethod{}, application.ErrMethodDeclined
	}
	if err != nil {
		return application.SavedMethod{}, err
	}
	id, err := out.Data.ID.Int64()
	if err != nil || id <= 0 {
		return application.SavedMethod{}, errors.New("wompi: payment source without id")
	}
	if out.Data.Status != "AVAILABLE" {
		return application.SavedMethod{}, application.ErrMethodDeclined
	}
	// Wompi's card data wins over the client's hint: its public_data carries the BIN and the
	// last four (not the brand, which the BIN tells).
	pd := out.Data.PublicData
	brand, lastFour := r.Brand, r.LastFour
	if b := CardBrand(pd.BIN); b != "" {
		brand = b
	}
	if lastFourRe.MatchString(pd.LastFour) {
		lastFour = pd.LastFour
	}
	return application.SavedMethod{
		Token: r.Type + ":" + strconv.FormatInt(id, 10),
		Label: Label(r.Type, brand, lastFour, pd.PhoneNumber),
	}, nil
}

var (
	brandRe    = regexp.MustCompile(`^[A-Za-z][A-Za-z ]{1,19}$`)
	lastFourRe = regexp.MustCompile(`^[0-9]{4}$`)
	digitsRe   = regexp.MustCompile(`[^0-9]`)
	binRe      = regexp.MustCompile(`^[0-9]{6,8}$`)
)

// CardBrand is the brand of a card's BIN (its first 6 to 8 digits); "" when the BIN is not
// valid or its brand is not one of the major networks.
func CardBrand(bin string) string {
	if !binRe.MatchString(bin) {
		return ""
	}
	p2, _ := strconv.Atoi(bin[:2])
	p3, _ := strconv.Atoi(bin[:3])
	p4, _ := strconv.Atoi(bin[:4])
	switch {
	case bin[0] == '4':
		return "VISA"
	case p2 >= 51 && p2 <= 55, p4 >= 2221 && p4 <= 2720:
		return "MASTERCARD"
	case p2 == 34, p2 == 37:
		return "AMEX"
	case p3 >= 300 && p3 <= 305, p2 == 36, p2 == 38, p2 == 39:
		return "DINERS"
	case p4 == 6011, p3 >= 644 && p3 <= 649, p2 == 65:
		return "DISCOVER"
	}
	return ""
}

// Label is how the owner sees a stored method: "VISA •••• 4242", "Tarjeta •••• 4242" without a
// valid brand, "Tarjeta" without valid last four, or "Nequi •••• 1703" (the phone Wompi returns).
func Label(kind, brand, lastFour, phone string) string {
	if kind == application.MethodNequi {
		if d := digitsRe.ReplaceAllString(phone, ""); len(d) >= 4 {
			return "Nequi •••• " + d[len(d)-4:]
		}
		return "Nequi"
	}
	if !lastFourRe.MatchString(lastFour) {
		return "Tarjeta"
	}
	if brand = strings.TrimSpace(brand); brandRe.MatchString(brand) {
		return strings.ToUpper(brand) + " •••• " + lastFour
	}
	return "Tarjeta •••• " + lastFour
}

// LookupTransaction implements application.TransactionLookup: the transactions of a reference;
// an approved one wins, then any final one, then a pending one.
func (g *Gateway) LookupTransaction(ctx context.Context, reference string) (application.GatewayEvent, bool, error) {
	var out struct {
		Data []transaction `json:"data"`
	}
	path := "/transactions?" + url.Values{"reference": {reference}}.Encode()
	if err := g.do(ctx, http.MethodGet, path, g.cfg.PrivateKey, nil, nil, &out); err != nil {
		return application.GatewayEvent{}, false, err
	}
	var best *transaction
	rank := func(t transaction) int {
		switch status(t.Status) {
		case domain.PaymentApproved:
			return 3
		case domain.PaymentPending:
			return 1
		default:
			return 2
		}
	}
	for i := range out.Data {
		t := out.Data[i]
		if t.Reference != reference || t.ID == "" {
			continue
		}
		if best == nil || rank(t) > rank(*best) {
			best = &t
		}
	}
	if best == nil {
		return application.GatewayEvent{}, false, nil
	}
	return toEvent(*best), true, nil
}

// APIError is an answer of Wompi's API other than 2xx: its HTTP status, its error type and the
// names of the fields it complains about (never the body nor the values).
type APIError struct {
	Status int
	Type   string
	Fields []string
}

func (e *APIError) Error() string {
	s := fmt.Sprintf("wompi: HTTP %d", e.Status)
	if e.Type != "" {
		s += " " + e.Type
	}
	if len(e.Fields) > 0 {
		s += " (" + strings.Join(e.Fields, ", ") + ")"
	}
	return s
}

// About reports whether the error is about a field (or type) containing word.
func (e *APIError) About(word string) bool {
	if strings.Contains(strings.ToLower(e.Type), word) {
		return true
	}
	for _, f := range e.Fields {
		if strings.Contains(strings.ToLower(f), word) {
			return true
		}
	}
	return false
}

// do calls the API with key as the bearer (none when empty) and decodes the answer into out.
func (g *Gateway) do(ctx context.Context, method, path, key string, header map[string]string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, g.cfg.BaseURL+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := g.client.Do(req)
	if err != nil {
		return fmt.Errorf("wompi: %s %s: %w", method, strings.SplitN(path, "?", 2)[0], unwrapURL(err))
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("wompi: reading the answer: %w", err)
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		e := &APIError{Status: res.StatusCode}
		var p struct {
			Error struct {
				Type     string                     `json:"type"`
				Messages map[string]json.RawMessage `json:"messages"`
			} `json:"error"`
		}
		if json.Unmarshal(raw, &p) == nil {
			e.Type = p.Error.Type
			for f := range p.Error.Messages {
				e.Fields = append(e.Fields, f)
			}
			sort.Strings(e.Fields)
		}
		return e
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("wompi: unexpected answer to %s %s", method, strings.SplitN(path, "?", 2)[0])
	}
	return nil
}

// unwrapURL drops the URL from a transport error (it may carry a payment reference).
func unwrapURL(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}
