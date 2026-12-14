//go:build integration

package app

import (
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	subapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/gateway/fake"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestPaymentsOnPostgres (ADR-0024): checkout and approval with the real SQL; the same event
// delivered 20 times at once is applied once; an approval and a decline at once decide the
// payment once; the CHECK constraints of migration 00033.
func TestPaymentsOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	subs := NewSubscriptionsService(pool, identity)
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), subs)
	LinkPlanLimits(subs, NewProfessionalsService(pool, identity))
	gw := fake.New("secreto-de-prueba", "https://api.test")
	subs.SetPayments(gw, "https://app.test/pagos/resultado")

	ownerID, _ := activeUser(t, pool, "ACTIVE")
	owner := identitycontract.Principal{UserID: ownerID}
	b, err := biz.CreateOwnBusiness(ctx, owner, bizapp.BusinessInput{
		Types: []string{"barberia"}, Name: "Barbería Pagos", ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1",
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := subs.Checkout(ctx, owner, b.ID(), subapp.CheckoutInput{Plan: "pro", Period: "MONTHLY"})
	if err != nil || res.CheckoutURL == "" {
		t.Fatalf("checkout: %+v %v", res, err)
	}
	ref := res.Payment.Reference

	// The same approval delivered 20 times at once: one decision, one activation.
	body, sig, err := gw.SignedEvent(ref, fake.OutcomeApproved, res.Payment.Amount, res.Payment.Currency)
	if err != nil {
		t.Fatal(err)
	}
	header := func(k string) string {
		if k == fake.SignatureHeader {
			return sig
		}
		return ""
	}
	errs := deliverConcurrently(t, pool, 20, func(int) error { return subs.HandlePaymentEvent(ctx, fake.Name, body, header) })
	for _, err := range errs {
		if err != nil {
			t.Fatalf("delivery: %v", err)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM payment_events WHERE reference = $1`, ref); n != 1 {
		t.Errorf("events stored = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE business_id = $1 AND action = 'subscription.paid'`, b.ID()); n != 1 {
		t.Errorf("activations = %d, want 1", n)
	}
	var status, plan, period, label string
	var credit int64
	if err := pool.QueryRow(ctx, `SELECT s.status, s.plan_key, s.billing_period, s.payment_method_label, s.credit_minor
		FROM subscriptions s WHERE s.business_id = $1 AND s.period_start = s.trial_ends_at AND s.payment_token LIKE 'fake_tok_%'`, b.ID()).
		Scan(&status, &plan, &period, &label, &credit); err != nil {
		t.Fatalf("paid subscription (period from the demo's end, card kept): %v", err)
	}
	if status != "ACTIVE" || plan != "pro" || period != "MONTHLY" || label != "VISA •••• 4242" || credit != 0 {
		t.Errorf("subscription = %s %s %s %q %d", status, plan, period, label, credit)
	}
	if p, _ := subs.PaymentByReference(ctx, ref); p.Status != domain.PaymentApproved || p.GatewayTransaction == "" {
		t.Errorf("payment = %+v", p)
	}

	// An approval and a decline of another payment at once: decided once.
	res2, err := subs.Checkout(ctx, owner, b.ID(), subapp.CheckoutInput{Plan: "premium", Period: "ANNUAL"})
	if err != nil || res2.Payment.Kind != domain.KindChange {
		t.Fatalf("change checkout: %+v %v", res2.Payment, err)
	}
	outcomes := []string{fake.OutcomeApproved, fake.OutcomeDeclined}
	errs = deliverConcurrently(t, pool, 10, func(i int) error {
		body, sig, err := gw.SignedEvent(res2.Payment.Reference, outcomes[i%2], res2.Payment.Amount, res2.Payment.Currency)
		if err != nil {
			return err
		}
		return subs.HandlePaymentEvent(ctx, fake.Name, body, func(string) string { return sig })
	})
	for _, err := range errs {
		if err != nil {
			t.Fatalf("delivery: %v", err)
		}
	}
	p2, _ := subs.PaymentByReference(ctx, res2.Payment.Reference)
	var planNow string
	if err := pool.QueryRow(ctx, `SELECT plan_key FROM subscriptions WHERE business_id = $1`, b.ID()).Scan(&planNow); err != nil {
		t.Fatal(err)
	}
	if (p2.Status == domain.PaymentApproved) != (planNow == "premium") || p2.Status == domain.PaymentPending {
		t.Errorf("payment %s, plan %s: they must agree", p2.Status, planNow)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE resource_id = $1 AND action IN ('subscription.paid', 'payment.declined')`, p2.ID.String()); n != 1 {
		t.Errorf("decisions audited = %d, want 1", n)
	}

	// Constraints: amounts must add up, a decided payment has its date, a period is complete.
	if _, err := pool.Exec(ctx, `UPDATE payments SET amount_minor = amount_minor + 1 WHERE reference = $1`, ref); err == nil {
		t.Error("price = credit + amount must hold")
	}
	if _, err := pool.Exec(ctx, `UPDATE payments SET decided_at = NULL WHERE reference = $1`, ref); err == nil {
		t.Error("a decided payment needs decided_at")
	}
	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET period_end = NULL WHERE business_id = $1`, b.ID()); err == nil {
		t.Error("a period needs its end")
	}
	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET credit_minor = -1 WHERE business_id = $1`, b.ID()); err == nil {
		t.Error("credit cannot be negative")
	}
	// A forged event changes nothing.
	if err := subs.HandlePaymentEvent(ctx, fake.Name, body, func(string) string { return "sha256=00" }); !errors.Is(err, subapp.ErrInvalidSignature) {
		t.Errorf("forged event: %v", err)
	}
}

// deliverConcurrently runs n calls at once (every connection of the pool opened first) and
// returns their errors.
func deliverConcurrently(t *testing.T, pool *pgxpool.Pool, n int, call func(i int) error) []error {
	t.Helper()
	var conns []*pgxpool.Conn
	for range pool.Config().MaxConns {
		c, err := pool.Acquire(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		conns = append(conns, c)
	}
	for _, c := range conns {
		c.Release()
	}
	errs := make([]error, n)
	var wg sync.WaitGroup
	gate := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-gate
			errs[i] = call(i)
		}()
	}
	close(gate)
	wg.Wait()
	return errs
}
