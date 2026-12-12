//go:build integration

package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	subapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/gateway/wompi"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// fakeWompi is Wompi's API as the gateway uses it (synthetic keys; no network).
type fakeWompi struct {
	t      *testing.T
	mu     sync.Mutex
	next   string // status of the next transaction created
	n      int
	txs    map[string]map[string]any // by id
	emails []string                  // customer_email of each transaction created
}

func (f *fakeWompi) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path != "/merchants/info" && r.Header.Get("Authorization") != "Bearer prv_test_integration" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch {
	case r.URL.Path == "/merchants/info":
		_, _ = io.WriteString(w, `{"data":{"presigned_acceptance":{"acceptance_token":"terms-tok","permalink":"https://wompi.test/t.pdf"},
			"presigned_personal_data_auth":{"acceptance_token":"data-tok","permalink":"https://wompi.test/d.pdf"}}}`)
	case r.URL.Path == "/payment_sources" && r.Method == http.MethodPost:
		if body["acceptance_token"] != "terms-tok" || body["accept_personal_auth"] != "data-tok" || body["token"] != "tok_test_1_card" {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = io.WriteString(w, `{"error":{"type":"INPUT_VALIDATION_ERROR","messages":{"acceptance_token":["invalid"]}}}`)
			return
		}
		_, _ = io.WriteString(w, `{"data":{"id":3891,"type":"CARD","status":"AVAILABLE","public_data":{"type":"CARD"}}}`)
	case r.URL.Path == "/transactions" && r.Method == http.MethodPost:
		if body["payment_source_id"] != float64(3891) {
			f.t.Errorf("charge of source %v", body["payment_source_id"])
		}
		ref, _ := body["reference"].(string)
		amount := int64(body["amount_in_cents"].(float64))
		if body["signature"] != wompi.IntegritySignature(ref, amount, "COP", "test_integrity_integration") {
			f.t.Errorf("transaction signature %v", body["signature"])
		}
		f.n++
		tx := map[string]any{"id": fmt.Sprintf("tx-%d", f.n), "reference": ref, "amount_in_cents": amount, "currency": "COP", "status": f.next}
		f.txs[tx["id"].(string)] = tx
		f.emails = append(f.emails, fmt.Sprint(body["customer_email"]))
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"data": tx})
	case r.URL.Path == "/transactions" && r.Method == http.MethodGet:
		out := []map[string]any{}
		for _, tx := range f.txs {
			if tx["reference"] == r.URL.Query().Get("reference") {
				out = append(out, tx)
			}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": out})
	case strings.HasPrefix(r.URL.Path, "/transactions/"):
		_ = json.NewEncoder(w).Encode(map[string]any{"data": f.txs[strings.TrimPrefix(r.URL.Path, "/transactions/")]})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

// settle makes the transactions of a reference final (what Wompi does after a while).
func (f *fakeWompi) settle(ref, status string) (id string, amount int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, tx := range f.txs {
		if tx["reference"] == ref {
			tx["status"] = status
			id, amount = tx["id"].(string), tx["amount_in_cents"].(int64)
		}
	}
	return id, amount
}

// wompiEvent is transaction.updated signed with the events secret, as Wompi sends it.
func wompiEvent(id, ref, status string, amount int64) []byte {
	const ts = 1765540000
	sum := sha256.Sum256([]byte(id + status + strconv.FormatInt(amount, 10) + strconv.Itoa(ts) + "test_events_integration"))
	b, _ := json.Marshal(map[string]any{
		"event": "transaction.updated",
		"data": map[string]any{"transaction": map[string]any{
			"id": id, "reference": ref, "amount_in_cents": amount, "currency": "COP", "status": status,
		}},
		"signature": map[string]any{"properties": []string{"transaction.id", "transaction.status", "transaction.amount_in_cents"}, "checksum": hex.EncodeToString(sum[:])},
		"timestamp": ts,
	})
	return b
}

// TestWompiOnPostgres (ADR-0036) with the real SQL and a fake of Wompi's API: the Web Checkout
// and its signed event; storing a payment source; the checkout charging it; the reconciliation of
// a payment whose event never arrived (and the late event applied once); the renewal charging the
// source with the owner's e-mail.
func TestWompiOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	subs := NewSubscriptionsService(pool, identity)
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), subs)
	LinkPlanLimits(subs, NewProfessionalsService(pool, identity))
	api := &fakeWompi{t: t, next: "APPROVED", txs: map[string]map[string]any{}}
	srv := httptest.NewServer(api)
	defer srv.Close()
	subs.SetPayments(wompi.New(wompi.Config{
		BaseURL: srv.URL, Client: srv.Client(), PublicKey: "pub_test_integration", PrivateKey: "prv_test_integration",
		EventsSecret: "test_events_integration", IntegritySecret: "test_integrity_integration", PollInterval: time.Millisecond, PollAttempts: 2,
	}), "https://app.test/pagos/resultado")

	ownerID, ownerEmail := activeUser(t, pool, "ACTIVE")
	owner := identitycontract.Principal{UserID: ownerID}
	b, err := biz.CreateOwnBusiness(ctx, owner, bizapp.BusinessInput{
		Types: []string{"barberia"}, Name: "Barbería Wompi", ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1",
	})
	if err != nil {
		t.Fatal(err)
	}
	statusOf := func(ref string) string {
		var s string
		if err := pool.QueryRow(ctx, `SELECT status FROM payments WHERE reference = $1`, ref).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}

	// 1. Web Checkout (no stored method) and its signed event.
	res, err := subs.Checkout(ctx, owner, b.ID(), subapp.CheckoutInput{Plan: "solo", Period: "MONTHLY"})
	if err != nil || !strings.HasPrefix(res.CheckoutURL, wompi.CheckoutPage+"?") || !strings.Contains(res.CheckoutURL, "reference="+res.Payment.Reference) {
		t.Fatalf("checkout = %q %v", res.CheckoutURL, err)
	}
	ev := wompiEvent("tx-web", res.Payment.Reference, "APPROVED", res.Payment.Amount)
	forged := strings.Replace(string(ev), `"APPROVED"`, `"DECLINED"`, 1)
	if err := subs.HandlePaymentEvent(ctx, wompi.Name, []byte(forged), func(string) string { return "" }); err == nil {
		t.Fatal("a forged event was accepted")
	}
	if err := subs.HandlePaymentEvent(ctx, wompi.Name, ev, func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
	if s := statusOf(res.Payment.Reference); s != "APPROVED" {
		t.Fatalf("web checkout payment = %s", s)
	}

	// 2. A payment source.
	if _, err := subs.SavePaymentMethod(ctx, owner, b.ID(), subapp.SavePaymentMethodInput{
		Type: "CARD", Token: "tok_test_1_card", TermsToken: "expired-tok", PersonalDataToken: "data-tok", Brand: "VISA", LastFour: "4242",
	}); err == nil || !strings.Contains(err.Error(), "acceptance") {
		t.Errorf("expired acceptance = %v", err)
	}
	setup, err := subs.PaymentMethodSetup(ctx, owner, b.ID())
	if err != nil {
		t.Fatal(err)
	}
	label, err := subs.SavePaymentMethod(ctx, owner, b.ID(), subapp.SavePaymentMethodInput{
		Type: "CARD", Token: "tok_test_1_card", TermsToken: setup.TermsToken, PersonalDataToken: setup.PersonalDataToken, Brand: "VISA", LastFour: "4242",
	})
	if err != nil || label != "VISA •••• 4242" {
		t.Fatalf("save = %q %v", label, err)
	}
	var token, stored string
	if err := pool.QueryRow(ctx, `SELECT payment_token, payment_method_label FROM subscriptions WHERE business_id = $1`, b.ID()).Scan(&token, &stored); err != nil ||
		token != "CARD:3891" || stored != label {
		t.Fatalf("stored method = %q %q %v", token, stored, err)
	}

	// 3. The checkout charges the source (a change of plan), no checkout page.
	res, err = subs.Checkout(ctx, owner, b.ID(), subapp.CheckoutInput{Plan: "pro", Period: "MONTHLY"})
	if err != nil || res.CheckoutURL != "" || res.Payment.Status != "APPROVED" {
		t.Fatalf("checkout with the source = %+v %v", res, err)
	}
	if api.emails[0] != ownerEmail {
		t.Errorf("charge e-mail = %q, want the owner's", api.emails[0])
	}

	// 4. A charge left PENDING whose event never arrives: the reconciliation decides it.
	api.next = "PENDING"
	res, err = subs.Checkout(ctx, owner, b.ID(), subapp.CheckoutInput{Plan: "premium", Period: "MONTHLY"})
	if err != nil || res.Payment.Status != "PENDING" {
		t.Fatalf("pending charge = %+v %v", res.Payment, err)
	}
	if n, err := subs.ReconcilePayments(ctx); n != 0 || err != nil {
		t.Errorf("a recent payment must wait for its event: %d %v", n, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE payments SET created_at = now() - interval '11 minutes' WHERE reference = $1`, res.Payment.Reference); err != nil {
		t.Fatal(err)
	}
	txID, amount := api.settle(res.Payment.Reference, "APPROVED")
	if n, err := subs.ReconcilePayments(ctx); n != 1 || err != nil {
		t.Fatalf("reconcile = %d %v", n, err)
	}
	if s := statusOf(res.Payment.Reference); s != "APPROVED" {
		t.Fatalf("reconciled payment = %s", s)
	}
	paid := count(t, pool, `SELECT count(*) FROM audit_log WHERE action = 'subscription.paid' AND business_id = $1`, b.ID())
	if err := subs.HandlePaymentEvent(ctx, wompi.Name, wompiEvent(txID, res.Payment.Reference, "APPROVED", amount), func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE action = 'subscription.paid' AND business_id = $1`, b.ID()); n != paid {
		t.Errorf("the late event was applied again: %d → %d", paid, n)
	}

	// 5. The renewal charges the source.
	api.next = "APPROVED"
	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET period_start = now() - interval '31 days', period_end = now() - interval '1 minute' WHERE business_id = $1`, b.ID()); err != nil {
		t.Fatal(err)
	}
	if err := subs.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM payments WHERE business_id = $1 AND kind = 'RENEWAL' AND status = 'APPROVED' AND gateway = 'wompi'`, b.ID()); n != 1 {
		t.Errorf("approved renewals = %d, want 1", n)
	}
	if last := api.emails[len(api.emails)-1]; last != ownerEmail {
		t.Errorf("renewal e-mail = %q, want the owner's", last)
	}
}
