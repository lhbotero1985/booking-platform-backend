//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	bizpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/infrastructure/postgres"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	notifpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/postgres"
	schedpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/postgres"
	subapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/gateway/fake"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/media"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestBillingOnPostgres (ADR-0025): with the real SQL and River: a renewal charged once even with
// two runs at once; a failing card → PAST_DUE, 3 retries, EXPIRED, each with its notice job; the
// deletion notice and, 7 days later, the deletion of the business.
func TestBillingOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	subs := NewSubscriptionsService(pool, identity)
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), subs)
	LinkPlanLimits(subs, NewProfessionalsService(pool, identity))
	gw := fake.New("secreto", "https://api.test")
	subs.SetPayments(gw, "https://app.test/pagos/resultado")
	files, err := media.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	subs.SetPurger(businessPurger{steps: []interface {
		PurgeBusiness(ctx context.Context, businessID uuid.UUID) error
	}{notifpg.NewStore(pool, nil), schedpg.NewStore(pool), idpg.NewStore(pool, nil), bizpg.NewStore(pool)}, files: files})

	ownerID, _ := activeUser(t, pool, "ACTIVE")
	owner := identitycontract.Principal{UserID: ownerID}
	b, err := biz.CreateOwnBusiness(ctx, owner, bizapp.BusinessInput{
		Types: []string{"barberia"}, Name: "Barbería Renovación", ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1",
	})
	if err != nil {
		t.Fatal(err)
	}
	pay := func(outcome string) {
		t.Helper()
		res, err := subs.Checkout(ctx, owner, b.ID(), subapp.CheckoutInput{Plan: "solo", Period: "MONTHLY"})
		if err != nil {
			t.Fatal(err)
		}
		body, sig, err := gw.SignedEvent(res.Payment.Reference, outcome, res.Payment.Amount, res.Payment.Currency)
		if err != nil {
			t.Fatal(err)
		}
		if err := subs.HandlePaymentEvent(ctx, fake.Name, body, func(string) string { return sig }); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	status := func() string {
		var s string
		if err := pool.QueryRow(ctx, `SELECT status FROM subscriptions WHERE business_id = $1`, b.ID()).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	noticeJobs := func(kind string) int {
		return count(t, pool, `SELECT count(*) FROM river_job WHERE kind = 'subscriptions.notice'
			AND args->>'businessId' = $1 AND args->>'notice' = $2`, b.ID().String(), kind)
	}
	pay(fake.OutcomeApproved)
	exec(`UPDATE subscriptions SET status = 'ACTIVE', trial_ends_at = now() - interval '40 days' WHERE business_id = $1`, b.ID())

	// The period ended: two runs at once charge it once.
	exec(`UPDATE subscriptions SET period_start = now() - interval '31 days', period_end = now() - interval '1 minute' WHERE business_id = $1`, b.ID())
	errs := deliverConcurrently(t, pool, 2, func(int) error { return subs.RunBilling(ctx) })
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM payments WHERE business_id = $1 AND kind = 'RENEWAL' AND status = 'APPROVED'`, b.ID()); n != 1 {
		t.Fatalf("renewals charged = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM subscriptions WHERE business_id = $1 AND status = 'ACTIVE' AND period_end > now() + interval '25 days'`, b.ID()); n != 1 {
		t.Fatal("the renewal must start the next period")
	}

	// A failing card: PAST_DUE, then 3 retries a day apart (simulated by moving the dates), EXPIRED.
	exec(`UPDATE subscriptions SET payment_token = 'fake_tok_declines_x', period_end = now() - interval '1 minute' WHERE business_id = $1`, b.ID())
	if err := subs.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if st := status(); st != "PAST_DUE" || noticeJobs(subapp.NoticePaymentFailed) != 1 {
		t.Fatalf("after the first failure: %s, notices %d", st, noticeJobs(subapp.NoticePaymentFailed))
	}
	for range 3 {
		exec(`UPDATE subscriptions SET next_charge_at = now() - interval '1 minute' WHERE business_id = $1`, b.ID())
		if err := subs.RunBilling(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if st := status(); st != "EXPIRED" || noticeJobs(subapp.NoticeExpired) != 1 || noticeJobs(subapp.NoticePaymentFailed) != 3 {
		t.Fatalf("after the retries: %s, expired notices %d, failed %d", st, noticeJobs(subapp.NoticeExpired), noticeJobs(subapp.NoticePaymentFailed))
	}
	if n := count(t, pool, `SELECT count(*) FROM payments WHERE business_id = $1 AND kind = 'RENEWAL' AND status = 'DECLINED'`, b.ID()); n != 4 {
		t.Errorf("declined renewals = %d, want 4", n)
	}

	// Retention: 23 days after expiring, the notice; 7 days after it, the deletion.
	exec(`UPDATE subscriptions SET expired_at = now() - interval '23 days' WHERE business_id = $1`, b.ID())
	if err := subs.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if noticeJobs(subapp.NoticeDeletionWarning) != 1 || count(t, pool, `SELECT count(*) FROM businesses WHERE id = $1`, b.ID()) != 1 {
		t.Fatal("the deletion notice comes first; nothing is deleted yet")
	}
	exec(`UPDATE subscriptions SET expired_at = now() - interval '31 days', deletion_notice_at = now() - interval '8 days' WHERE business_id = $1`, b.ID())
	if err := subs.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM businesses WHERE id = $1`, b.ID()); n != 0 {
		t.Fatal("the business must be deleted")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE business_id = $1 AND action = 'business.purged'`, b.ID()); n != 1 {
		t.Errorf("purge audit entries = %d", n)
	}
}

// TestCancelRenewalOnPostgres (ADR-0026): with the real SQL, a canceled renewal is not charged;
// the plan expires at the end of its period, with its notice job; removing the card is stored.
func TestCancelRenewalOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	subs := NewSubscriptionsService(pool, identity)
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), subs)
	gw := fake.New("secreto", "https://api.test")
	subs.SetPayments(gw, "https://app.test/pagos/resultado")
	ownerID, _ := activeUser(t, pool, "ACTIVE")
	owner := identitycontract.Principal{UserID: ownerID}
	b, err := biz.CreateOwnBusiness(ctx, owner, bizapp.BusinessInput{
		Types: []string{"barberia"}, Name: "Barbería Cancela", ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1",
	})
	if err != nil {
		t.Fatal(err)
	}
	res, err := subs.Checkout(ctx, owner, b.ID(), subapp.CheckoutInput{Plan: "solo", Period: "MONTHLY"})
	if err != nil {
		t.Fatal(err)
	}
	body, sig, err := gw.SignedEvent(res.Payment.Reference, fake.OutcomeApproved, res.Payment.Amount, res.Payment.Currency)
	if err != nil {
		t.Fatal(err)
	}
	if err := subs.HandlePaymentEvent(ctx, fake.Name, body, func(string) string { return sig }); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET trial_ends_at = now() - interval '40 days',
		period_start = now() - interval '20 days', period_end = now() + interval '10 days' WHERE business_id = $1`, b.ID()); err != nil {
		t.Fatal(err)
	}
	if err := subs.CancelRenewal(ctx, owner, b.ID()); err != nil {
		t.Fatal(err)
	}
	if sum, err := subs.SummaryOf(ctx, b.ID()); err != nil || !sum.CancelAtPeriodEnd || sum.Status != "ACTIVE" {
		t.Fatalf("summary after canceling: %+v %v", sum, err)
	}
	jobs := func(kind string) int {
		return count(t, pool, `SELECT count(*) FROM river_job WHERE kind = 'subscriptions.notice'
			AND args->>'businessId' = $1 AND args->>'notice' = $2`, b.ID().String(), kind)
	}
	if jobs(subapp.NoticeRenewalCanceled) != 1 {
		t.Error("the cancellation must queue its email")
	}
	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET period_end = now() - interval '1 minute' WHERE business_id = $1`, b.ID()); err != nil {
		t.Fatal(err)
	}
	if err := subs.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM payments WHERE business_id = $1 AND kind = 'RENEWAL'`, b.ID()); n != 0 {
		t.Errorf("renewal payments = %d, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM subscriptions WHERE business_id = $1 AND status = 'EXPIRED'
		AND expired_at = period_end AND NOT cancel_at_period_end`, b.ID()); n != 1 || jobs(subapp.NoticeExpired) != 1 {
		t.Fatalf("the plan must expire at the end of its period (notices %d)", jobs(subapp.NoticeExpired))
	}
	if err := subs.RemovePaymentMethod(ctx, owner, b.ID()); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM subscriptions WHERE business_id = $1 AND payment_token IS NULL AND payment_method_label IS NULL`, b.ID()); n != 1 {
		t.Error("the card must be forgotten")
	}
}
