package wompi_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/gateway/wompi"
)

// Synthetic keys (never real ones; the secret scanner would flag those).
const (
	pubKey    = "pub_test_unit"
	prvKey    = "prv_test_unit"
	eventsKey = "test_events_unit"
	integrity = "test_integrity_unit"
)

func newGateway(srv *httptest.Server) *wompi.Gateway {
	c := wompi.Config{PublicKey: pubKey, PrivateKey: prvKey, EventsSecret: eventsKey, IntegritySecret: integrity, PollInterval: time.Millisecond, PollAttempts: 3}
	if srv != nil {
		c.BaseURL, c.Client = srv.URL, srv.Client()
	}
	return wompi.New(c)
}

func noHeader(string) string { return "" }

// The example of Wompi's documentation ("Genera una firma de integridad"). The secret is split so
// the secret scanner does not flag the documentation's public example.
func TestIntegritySignature(t *testing.T) {
	secret := "prod_" + "integrity_Z5mMke9x0k8gpErbDqwrJXMqsI6SFli6"
	got := wompi.IntegritySignature("sk8-438k4-xmxm392-sn2m", 2490000, "COP", secret)
	if got != "37c8407747e595535433ef8f6a811d853cd943046624a0ec04662b17bbf33bf5" {
		t.Errorf("signature = %s", got)
	}
}

func TestCreateCheckout(t *testing.T) {
	g := newGateway(nil)
	raw, err := g.CreateCheckout(context.Background(), application.CheckoutRequest{
		Reference: "bk_abc", Amount: 2990000, Currency: "COP", ReturnURL: "https://app.test/pagos/resultado?businessId=b&paymentId=p",
	})
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme+"://"+u.Host+u.Path != wompi.CheckoutPage {
		t.Fatalf("checkout = %s %v", raw, err)
	}
	q := u.Query()
	want := map[string]string{
		"public-key": pubKey, "currency": "COP", "amount-in-cents": "2990000", "reference": "bk_abc",
		"signature:integrity": wompi.IntegritySignature("bk_abc", 2990000, "COP", integrity),
		"redirect-url":        "https://app.test/pagos/resultado?businessId=b&paymentId=p",
	}
	for k, v := range want {
		if q.Get(k) != v {
			t.Errorf("%s = %q, want %q", k, q.Get(k), v)
		}
	}
	if strings.Contains(raw, integrity) || strings.Contains(raw, prvKey) {
		t.Error("the checkout URL leaks a secret")
	}
}

// signedEvent builds an event as Wompi sends it, with the checksum computed over props.
func signedEvent(t *testing.T, name string, tx map[string]any, props []string, secret string) []byte {
	t.Helper()
	const ts = 1765540000
	var b strings.Builder
	for _, p := range props {
		k := strings.TrimPrefix(p, "transaction.")
		switch v := tx[k].(type) {
		case string:
			b.WriteString(v)
		case int64:
			b.WriteString(strconv.FormatInt(v, 10))
		}
	}
	b.WriteString(strconv.Itoa(ts))
	b.WriteString(secret)
	sum := sha256.Sum256([]byte(b.String()))
	body, err := json.Marshal(map[string]any{
		"event": name, "data": map[string]any{"transaction": tx}, "environment": "test",
		"signature": map[string]any{"properties": props, "checksum": strings.ToUpper(hex.EncodeToString(sum[:]))},
		"timestamp": ts, "sent_at": "2026-12-12T10:00:00.000Z",
	})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

var props = []string{"transaction.id", "transaction.status", "transaction.amount_in_cents"}

func txOf(status string) map[string]any {
	return map[string]any{
		"id": "1234-1610641025-49201", "amount_in_cents": int64(2990000), "reference": "bk_abc", "currency": "COP",
		"payment_method_type": "CARD", "status": status, "customer_email": "dueno@example.test",
	}
}

func TestParseEvent(t *testing.T) {
	g := newGateway(nil)
	ev, err := g.ParseEvent(signedEvent(t, "transaction.updated", txOf("APPROVED"), props, eventsKey), noHeader)
	if err != nil {
		t.Fatal(err)
	}
	want := application.GatewayEvent{
		ID: "1234-1610641025-49201:APPROVED", Reference: "bk_abc", Transaction: "1234-1610641025-49201",
		Status: domain.PaymentApproved, Amount: 2990000, Currency: "COP",
	}
	if ev != want {
		t.Errorf("event = %+v, want %+v", ev, want)
	}
	// VOIDED on a pending payment: not paid.
	if ev, err := g.ParseEvent(signedEvent(t, "transaction.updated", txOf("VOIDED"), props, eventsKey), noHeader); err != nil || ev.Status != domain.PaymentDeclined || ev.ID != "1234-1610641025-49201:VOIDED" {
		t.Errorf("voided = %+v %v", ev, err)
	}
	// The checksum in the header only.
	body := signedEvent(t, "transaction.updated", txOf("DECLINED"), props, eventsKey)
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	sig := m["signature"].(map[string]any)
	checksum := sig["checksum"].(string)
	delete(sig, "checksum")
	headerOnly, _ := json.Marshal(m)
	if ev, err := g.ParseEvent(headerOnly, func(k string) string {
		if k == wompi.ChecksumHeader {
			return checksum
		}
		return ""
	}); err != nil || ev.Status != domain.PaymentDeclined {
		t.Errorf("header checksum = %+v %v", ev, err)
	}
	// A verified event payments do not track.
	nequi := signedEvent(t, "nequi_token.updated", txOf("APPROVED"), props, eventsKey)
	if _, err := g.ParseEvent(nequi, noHeader); !errors.Is(err, application.ErrUnsupportedEvent) {
		t.Errorf("nequi token event = %v", err)
	}
	tampered := strings.Replace(string(signedEvent(t, "transaction.updated", txOf("APPROVED"), props, eventsKey)), "2990000", "100", 1)
	for name, b := range map[string][]byte{
		"tampered amount": []byte(tampered),
		"other secret":    signedEvent(t, "transaction.updated", txOf("APPROVED"), props, "test_events_other"),
		"missing prop":    signedEvent(t, "transaction.updated", txOf("APPROVED"), []string{"transaction.nope"}, eventsKey),
		"no properties":   signedEvent(t, "transaction.updated", txOf("APPROVED"), nil, eventsKey),
		"no checksum":     headerOnly,
		"not JSON":        []byte("{"),
	} {
		if _, err := g.ParseEvent(b, noHeader); !errors.Is(err, application.ErrInvalidSignature) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// wompiAPI fakes the endpoints of Wompi's API the gateway calls.
type wompiAPI struct {
	t       *testing.T
	polls   atomic.Int32
	finalAt int32 // the poll at which the transaction becomes final
	final   string
	create  func(w http.ResponseWriter, body map[string]any)
	source  func(w http.ResponseWriter, body map[string]any)
	txByRef []map[string]any
}

func (a *wompiAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	auth := r.Header.Get("Authorization")
	var body map[string]any
	if r.Body != nil {
		b, _ := io.ReadAll(r.Body)
		if len(b) > 0 {
			if err := json.Unmarshal(b, &body); err != nil {
				a.t.Errorf("body not JSON: %v", err)
			}
		}
	}
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/merchants/info":
		if auth != "" || r.Header.Get("x-merchant-public-key") != pubKey {
			a.t.Errorf("merchants/info auth=%q key=%q", auth, r.Header.Get("x-merchant-public-key"))
		}
		_, _ = io.WriteString(w, `{"data":{"presigned_acceptance":{"acceptance_token":"tok-terms","permalink":"https://wompi.test/terms.pdf","type":"END_USER_POLICY"},
			"presigned_personal_data_auth":{"acceptance_token":"tok-data","permalink":"https://wompi.test/data.pdf","type":"PERSONAL_DATA_AUTH"}}}`)
		return
	case auth != "Bearer "+prvKey:
		a.t.Errorf("%s %s with Authorization %q", r.Method, r.URL.Path, auth)
		w.WriteHeader(http.StatusUnauthorized)
	case r.Method == http.MethodPost && r.URL.Path == "/transactions":
		a.create(w, body)
	case r.Method == http.MethodGet && r.URL.Path == "/transactions":
		if r.URL.Query().Get("reference") == "" {
			a.t.Error("lookup without reference")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": a.txByRef})
	case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/transactions/"):
		st := "PENDING"
		if a.polls.Add(1) >= a.finalAt {
			st = a.final
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"id": strings.TrimPrefix(r.URL.Path, "/transactions/"), "status": st}})
	case r.Method == http.MethodPost && r.URL.Path == "/payment_sources":
		a.source(w, body)
	default:
		a.t.Errorf("unexpected %s %s", r.Method, r.URL.String())
		w.WriteHeader(http.StatusNotFound)
	}
}

func pendingTx(w http.ResponseWriter, _ map[string]any) {
	w.WriteHeader(http.StatusCreated)
	_, _ = io.WriteString(w, `{"data":{"id":"tx-1","reference":"bk_r1","amount_in_cents":2990000,"currency":"COP","status":"PENDING"}}`)
}

func TestCharge(t *testing.T) {
	api := &wompiAPI{t: t, finalAt: 2, final: "APPROVED", create: pendingTx}
	srv := httptest.NewServer(api)
	defer srv.Close()
	g := newGateway(srv)
	req := application.ChargeRequest{Reference: "bk_r1", Token: "CARD:3891", Amount: 2990000, Currency: "COP", CustomerEmail: "dueno@example.test"}
	res, err := g.Charge(context.Background(), req)
	if err != nil || res.Status != domain.PaymentApproved || res.Transaction != "tx-1" {
		t.Fatalf("charge = %+v %v", res, err)
	}
	var created map[string]any
	api.create = func(w http.ResponseWriter, body map[string]any) { created = body; pendingTx(w, body) }
	api.polls.Store(0)
	if _, err := g.Charge(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if created["payment_source_id"] != float64(3891) || created["reference"] != "bk_r1" || created["amount_in_cents"] != float64(2990000) ||
		created["currency"] != "COP" || created["customer_email"] != "dueno@example.test" ||
		created["signature"] != wompi.IntegritySignature("bk_r1", 2990000, "COP", integrity) {
		t.Errorf("transaction = %v", created)
	}
	if pm, _ := created["payment_method"].(map[string]any); pm["installments"] != float64(1) {
		t.Errorf("card payment_method = %v", created["payment_method"])
	}
	// Nequi: no payment_method.
	api.polls.Store(0)
	if _, err := g.Charge(context.Background(), application.ChargeRequest{Reference: "bk_r2", Token: "NEQUI:77", Amount: 1, Currency: "COP"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := created["payment_method"]; ok || created["payment_source_id"] != float64(77) {
		t.Errorf("nequi transaction = %v", created)
	}
	// Still pending after the polls: PENDING (the event decides it).
	api.polls.Store(0)
	api.finalAt = 100
	if res, err := g.Charge(context.Background(), req); err != nil || res.Status != domain.PaymentPending || res.Transaction != "tx-1" {
		t.Errorf("pending = %+v %v", res, err)
	}
	// Wompi refuses the request: an ERROR payment, no error. Unreachable or 5xx: an error.
	api.create = func(w http.ResponseWriter, _ map[string]any) {
		w.WriteHeader(http.StatusUnprocessableEntity)
		_, _ = io.WriteString(w, `{"error":{"type":"INPUT_VALIDATION_ERROR","messages":{"payment_source_id":["secret-detail 4242"]}}}`)
	}
	if res, err := g.Charge(context.Background(), req); err != nil || res.Status != domain.PaymentError {
		t.Errorf("422 = %+v %v", res, err)
	}
	api.create = func(w http.ResponseWriter, _ map[string]any) { w.WriteHeader(http.StatusBadGateway) }
	if _, err := g.Charge(context.Background(), req); err == nil {
		t.Error("502 accepted")
	}
	for _, tok := range []string{"", "3891", "PSE:1", "CARD:x", "CARD:-1"} {
		if _, err := g.Charge(context.Background(), application.ChargeRequest{Reference: "r", Token: tok, Amount: 1, Currency: "COP"}); err == nil {
			t.Errorf("token %q accepted", tok)
		}
	}
}

func TestMethodSetupAndSave(t *testing.T) {
	api := &wompiAPI{t: t}
	srv := httptest.NewServer(api)
	defer srv.Close()
	g := newGateway(srv)
	setup, err := g.MethodSetup(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := application.MethodSetup{
		Gateway: "wompi", PublicKey: pubKey, APIBaseURL: srv.URL, TermsURL: "https://wompi.test/terms.pdf", TermsToken: "tok-terms",
		PersonalDataURL: "https://wompi.test/data.pdf", PersonalDataToken: "tok-data",
	}
	if setup != want {
		t.Errorf("setup = %+v", setup)
	}

	var sent map[string]any
	api.source = func(w http.ResponseWriter, body map[string]any) {
		sent = body
		w.WriteHeader(http.StatusCreated)
		if body["type"] == "NEQUI" {
			_, _ = io.WriteString(w, `{"data":{"id":3892,"type":"NEQUI","status":"AVAILABLE","public_data":{"type":"NEQUI","phone_number":"3105671703"}}}`)
			return
		}
		if body["token"] == "tok_test_2" {
			// The shape of the sandbox's answer (2026-12-14): BIN and last four, no brand.
			_, _ = io.WriteString(w, `{"data":{"id":3893,"type":"CARD","status":"AVAILABLE","public_data":{"bin":"512345","last_four":"0008","card_holder":"Prueba","type":"CARD"}}}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":{"id":3891,"type":"CARD","status":"AVAILABLE","public_data":{"type":"CARD"}}}`)
	}
	card := application.SaveMethodRequest{
		Type: "CARD", Token: "tok_test_1", TermsToken: "tok-terms", PersonalDataToken: "tok-data", CustomerEmail: "dueno@example.test",
		Brand: "visa", LastFour: "4242",
	}
	got, err := g.SaveMethod(context.Background(), card)
	if err != nil || got.Token != "CARD:3891" || got.Label != "VISA •••• 4242" {
		t.Fatalf("card = %+v %v", got, err)
	}
	if sent["type"] != "CARD" || sent["token"] != "tok_test_1" || sent["customer_email"] != "dueno@example.test" ||
		sent["acceptance_token"] != "tok-terms" || sent["accept_personal_auth"] != "tok-data" {
		t.Errorf("payment source = %v", sent)
	}
	// Wompi's BIN and last four win over the client's hint, and fill it when it is missing.
	for _, hint := range [][2]string{{"", ""}, {"visa", "4242"}} {
		wompiCard := card
		wompiCard.Token, wompiCard.Brand, wompiCard.LastFour = "tok_test_2", hint[0], hint[1]
		if got, err := g.SaveMethod(context.Background(), wompiCard); err != nil || got.Token != "CARD:3893" || got.Label != "MASTERCARD •••• 0008" {
			t.Errorf("card with Wompi data, hint %v = %+v %v", hint, got, err)
		}
	}
	nequi := card
	nequi.Type, nequi.Token, nequi.Brand, nequi.LastFour = "NEQUI", "nequi_test_1", "", ""
	if got, err := g.SaveMethod(context.Background(), nequi); err != nil || got.Token != "NEQUI:3892" || got.Label != "Nequi •••• 1703" {
		t.Errorf("nequi = %+v %v", got, err)
	}
	for name, tc := range map[string]struct {
		status int
		body   string
		want   error
	}{
		"acceptance":    {422, `{"error":{"type":"INPUT_VALIDATION_ERROR","messages":{"acceptance_token":["expired"]}}}`, application.ErrInvalidAcceptance},
		"personal auth": {422, `{"error":{"type":"INPUT_VALIDATION_ERROR","messages":{"accept_personal_auth":["missing"]}}}`, application.ErrInvalidAcceptance},
		"bad token":     {422, `{"error":{"type":"INPUT_VALIDATION_ERROR","messages":{"token":["invalid"]}}}`, application.ErrMethodDeclined},
		"not available": {201, `{"data":{"id":3893,"status":"DECLINED"}}`, application.ErrMethodDeclined},
	} {
		api.source = func(w http.ResponseWriter, _ map[string]any) {
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, tc.body)
		}
		if _, err := g.SaveMethod(context.Background(), card); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
	api.source = func(w http.ResponseWriter, _ map[string]any) { w.WriteHeader(http.StatusServiceUnavailable) }
	_, err = g.SaveMethod(context.Background(), card)
	if err == nil || errors.Is(err, application.ErrMethodDeclined) {
		t.Errorf("503 = %v", err)
	}
}

func TestLookupTransaction(t *testing.T) {
	api := &wompiAPI{t: t}
	srv := httptest.NewServer(api)
	defer srv.Close()
	g := newGateway(srv)
	if _, found, err := g.LookupTransaction(context.Background(), "bk_none"); err != nil || found {
		t.Errorf("none = %v %v", found, err)
	}
	api.txByRef = []map[string]any{
		{"id": "tx-a", "reference": "bk_r1", "status": "DECLINED", "amount_in_cents": 2990000, "currency": "COP"},
		{"id": "tx-b", "reference": "bk_r1", "status": "APPROVED", "amount_in_cents": 2990000, "currency": "COP"},
		{"id": "tx-c", "reference": "bk_r1", "status": "PENDING", "amount_in_cents": 2990000, "currency": "COP"},
		{"id": "tx-x", "reference": "bk_other", "status": "APPROVED", "amount_in_cents": 1, "currency": "COP"},
	}
	ev, found, err := g.LookupTransaction(context.Background(), "bk_r1")
	if err != nil || !found || ev.Transaction != "tx-b" || ev.Status != domain.PaymentApproved || ev.ID != "tx-b:APPROVED" || ev.Amount != 2990000 {
		t.Errorf("approved wins = %+v %v %v", ev, found, err)
	}
	api.txByRef = api.txByRef[2:3]
	if ev, found, err := g.LookupTransaction(context.Background(), "bk_r1"); err != nil || !found || ev.Status != domain.PaymentPending {
		t.Errorf("pending = %+v %v %v", ev, found, err)
	}
}

// Errors carry the status, the type and the field names, never Wompi's messages nor values.
func TestAPIErrorHidesBody(t *testing.T) {
	api := &wompiAPI{t: t, create: func(w http.ResponseWriter, _ map[string]any) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, `{"error":{"type":"INVALID_ACCESS_TOKEN","messages":{"key":["prv_test_leak"]}}}`)
	}}
	srv := httptest.NewServer(api)
	defer srv.Close()
	_, err := newGateway(srv).Charge(context.Background(), application.ChargeRequest{Reference: "bk_r1", Token: "CARD:1", Amount: 1, Currency: "COP"})
	var apiErr *wompi.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 401 || strings.Contains(err.Error(), "leak") || !strings.Contains(err.Error(), "INVALID_ACCESS_TOKEN") {
		t.Errorf("error = %v", err)
	}
}

func TestCardBrand(t *testing.T) {
	for bin, want := range map[string]string{
		"424242": "VISA", "41111111": "VISA", "512345": "MASTERCARD", "552233": "MASTERCARD", "222100": "MASTERCARD",
		"272099": "MASTERCARD", "272100": "", "340000": "AMEX", "371449": "AMEX", "300000": "DINERS", "361234": "DINERS",
		"601100": "DISCOVER", "650000": "DISCOVER", "990000": "", "42424": "", "42424a": "", "": "",
	} {
		if got := wompi.CardBrand(bin); got != want {
			t.Errorf("CardBrand(%q) = %q, want %q", bin, got, want)
		}
	}
}

func TestLabel(t *testing.T) {
	for _, tc := range []struct{ kind, brand, last, phone, want string }{
		{"CARD", "MASTERCARD", "0001", "", "MASTERCARD •••• 0001"},
		{"CARD", "visa", "42", "", "Tarjeta"},
		{"CARD", "<script>", "4242", "", "Tarjeta •••• 4242"},
		{"CARD", "", "4242", "", "Tarjeta •••• 4242"},
		{"CARD", "", "", "", "Tarjeta"},
		{"NEQUI", "", "", "310 567 1703", "Nequi •••• 1703"},
		{"NEQUI", "", "", "", "Nequi"},
	} {
		if got := wompi.Label(tc.kind, tc.brand, tc.last, tc.phone); got != tc.want {
			t.Errorf("Label(%q,%q,%q,%q) = %q, want %q", tc.kind, tc.brand, tc.last, tc.phone, got, tc.want)
		}
	}
}
