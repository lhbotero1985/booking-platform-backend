package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application/subtest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

type metricsFixture struct {
	svc          *application.Service
	store        *subtest.Store
	clock        *clock.Fixed
	admin, owner contract.Principal
}

func newFixture(t *testing.T) metricsFixture {
	t.Helper()
	svc, st, clk := newService()
	return metricsFixture{svc: svc, store: st, clock: clk, admin: admin, owner: someone}
}

func TestMetricsRequireAdmin(t *testing.T) {
	f := newFixture(t)
	q := period.Query{From: "2026-11-01", To: "2026-11-30"}
	if _, err := f.svc.SubscriptionsMetrics(t.Context(), f.owner); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("snapshot: %v", err)
	}
	if _, err := f.svc.RevenueMetrics(t.Context(), f.owner, q); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("revenue: %v", err)
	}
	if _, err := f.svc.GrowthMetrics(t.Context(), f.owner, q); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("growth: %v", err)
	}
	// The range is validated after the authorization.
	if _, err := f.svc.RevenueMetrics(t.Context(), f.owner, period.Query{From: "x"}); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("revenue bad range: %v", err)
	}
	if _, err := f.svc.RevenueMetrics(t.Context(), f.admin, period.Query{From: "2026-12-01", To: "2026-11-01"}); !errors.Is(err, period.ErrInvalidRange) {
		t.Fatalf("range: %v", err)
	}
}

func TestSubscriptionsMetricsNames(t *testing.T) {
	f := newFixture(t)
	now := f.clock.Now()
	gone := uuid.Must(uuid.NewV7())
	expired := now.Add(-29 * 24 * time.Hour)
	f.store.Set(domain.Subscription{BusinessID: gone, Status: domain.StatusExpired, ExpiredAt: &expired, CreatedAt: expired, UpdatedAt: expired})
	f.svc.SetBusinessNames(func(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
		if len(ids) != 1 || ids[0] != gone {
			t.Fatalf("ids %v", ids)
		}
		return map[uuid.UUID]string{gone: "Barbería Vieja"}, nil
	})
	s, err := f.svc.SubscriptionsMetrics(t.Context(), f.admin)
	if err != nil {
		t.Fatal(err)
	}
	if !s.AsOf.Equal(now) || s.Total != 1 || len(s.PurgeSoonNamed) != 1 || s.PurgeSoonNamed[0].Name != "Barbería Vieja" {
		t.Fatalf("%+v", s)
	}
}

func TestRevenueMetrics(t *testing.T) {
	f := newFixture(t)
	f.store.Metrics = subtestMetrics()
	r, err := f.svc.RevenueMetrics(t.Context(), f.admin, period.Query{From: "2026-11-01", To: "2026-11-03"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Range.TimeZone() != period.DefaultTimeZone || len(r.Currencies) != 2 {
		t.Fatalf("%+v", r)
	}
	cop, usd := r.Currencies[0], r.Currencies[1]
	if cop.Currency != "COP" || usd.Currency != "USD" {
		t.Fatalf("currencies %s %s", cop.Currency, usd.Currency)
	}
	tot := cop.Totals
	if tot.Revenue != 250_000 || tot.Payments != 4 || tot.Subscribe != 100_000 || tot.Change != 30_000 || tot.Renewal != 120_000 ||
		tot.Failed != 2 || tot.FailedAmount != 120_000 || tot.RenewalAttempts != 4 || tot.RenewalFailures != 2 || *tot.RenewalFailurePercent() != 50 {
		t.Fatalf("totals %+v", tot)
	}
	if len(cop.Series) != 3 || cop.Series[0].Value.Revenue != 100_000 || cop.Series[1].Value.Revenue != 0 || cop.Series[2].Value.Revenue != 150_000 {
		t.Fatalf("series %+v", cop.Series)
	}
	if len(cop.ByPlan) != 2 || cop.ByPlan[0].PlanKey != "solo" || cop.ByPlan[0].PlanName != "Booka Solo" || cop.ByPlan[1].PlanKey != "pro" {
		t.Fatalf("plans %+v", cop.ByPlan)
	}
	if usd.Totals.Revenue != 0 || usd.Totals.Failed != 1 || usd.Totals.FailedAmount != 1_000 || usd.Totals.RenewalFailurePercent() != nil ||
		len(usd.Series) != 3 || usd.Series[1].Value.Failed != 1 || len(usd.ByPlan) != 0 {
		t.Fatalf("usd %+v", usd)
	}
}

func TestGrowthMetrics(t *testing.T) {
	f := newFixture(t)
	f.store.Metrics = subtestMetrics()
	g, err := f.svc.GrowthMetrics(t.Context(), f.admin, period.Query{From: "2026-11-01", To: "2026-11-03"})
	if err != nil {
		t.Fatal(err)
	}
	tot := g.Totals
	if tot.NewBusinesses != 5 || tot.NewTrials != 4 || tot.NewUnpaid != 1 || tot.FirstPayments != 2 || tot.TrialsConverted != 1 ||
		tot.Churned != 2 || tot.TrialsExpired != 1 || tot.EnteredPastDue != 1 || tot.Reactivated != 1 || tot.Purged != 1 {
		t.Fatalf("totals %+v", tot)
	}
	if g.PayingAtStart != 8 || *g.ChurnPercent() != 25 || *g.TrialConversionPercent() != 25 {
		t.Fatalf("rates %d %v %v", g.PayingAtStart, g.ChurnPercent(), g.TrialConversionPercent())
	}
	if len(g.Series) != 3 || g.Series[0].Value.NewBusinesses != 3 || g.Series[2].Value.NewBusinesses != 2 || g.Series[2].Value.Churned != 2 {
		t.Fatalf("series %+v", g.Series)
	}
	f.store.Metrics = subtest.Metrics{}
	g, _ = f.svc.GrowthMetrics(t.Context(), f.admin, period.Query{From: "2026-11-01", To: "2026-11-01"})
	if g.ChurnPercent() != nil || g.TrialConversionPercent() != nil {
		t.Fatal("rates without a base must be null")
	}
}

// Phase PG (PG-B3): the billing run deletes nothing, even a business noticed before the phase.
func TestBillingPurgesNothing(t *testing.T) {
	f := newFixture(t)
	f.svc.SetPurger(&purger{})
	now := f.clock.Now()
	id := uuid.Must(uuid.NewV7())
	expired, noticed := now.Add(-40*24*time.Hour), now.Add(-8*24*time.Hour)
	f.store.Set(domain.Subscription{BusinessID: id, Status: domain.StatusExpired, ExpiredAt: &expired, DeletionNoticeAt: &noticed, CreatedAt: expired, UpdatedAt: expired})
	if err := f.svc.RunBilling(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(f.store.Purges) != 0 {
		t.Fatalf("%+v", f.store.Purges)
	}
}

func subtestMetrics() subtest.Metrics {
	approved, declined, failed := domain.PaymentApproved, domain.PaymentDeclined, domain.PaymentError
	return subtest.Metrics{
		Ledger: []application.LedgerRow{
			{Period: "2026-11-01", Currency: "COP", Kind: domain.KindSubscribe, Status: approved, Payments: 1, Amount: 100_000},
			{Period: "2026-11-03", Currency: "COP", Kind: domain.KindChange, Status: approved, Payments: 1, Amount: 30_000},
			{Period: "2026-11-03", Currency: "COP", Kind: domain.KindRenewal, Status: approved, Payments: 2, Amount: 120_000},
			{Period: "2026-11-03", Currency: "COP", Kind: domain.KindRenewal, Status: declined, Payments: 1, Amount: 60_000},
			{Period: "2026-11-03", Currency: "COP", Kind: domain.KindRenewal, Status: failed, Payments: 1, Amount: 60_000},
			// Another currency (no plan in it): kept apart.
			{Period: "2026-11-02", Currency: "USD", Kind: domain.KindSubscribe, Status: declined, Payments: 1, Amount: 1_000},
		},
		ByPlan: []application.PlanRevenueRow{
			{Currency: "COP", PlanKey: "pro", Period: domain.PeriodMonthly, Payments: 3, Amount: 180_000},
			{Currency: "COP", PlanKey: "solo", Period: domain.PeriodMonthly, Payments: 1, Amount: 70_000},
		},
		Changes: []application.StatusChangeRow{
			{Period: "2026-11-01", From: "", To: "TRIALING", Changes: 3},
			{Period: "2026-11-03", From: "", To: "TRIALING", Changes: 1},
			{Period: "2026-11-03", From: "", To: "PENDING_PAYMENT", Changes: 1},
			{Period: "2026-11-03", From: "ACTIVE", To: "EXPIRED", Changes: 1},
			{Period: "2026-11-03", From: "PAST_DUE", To: "EXPIRED", Changes: 1},
			{Period: "2026-11-02", From: "ACTIVE", To: "PAST_DUE", Changes: 1},
			{Period: "2026-11-02", From: "TRIALING", To: "EXPIRED", Changes: 1},
			{Period: "2026-11-02", From: "EXPIRED", To: "ACTIVE", Changes: 1},
			{Period: "2026-11-02", From: "EXPIRED", To: application.StatusPurged, Changes: 1},
			{Period: "2026-11-02", From: "TRIALING", To: "ACTIVE", Changes: 2}, // paid: not a growth figure by itself
		},
		Firsts:  []application.CountRow{{Period: "2026-11-02", Count: 2}},
		Cohorts: []application.CohortRow{{Period: "2026-11-01", Trials: 3, Converted: 1}, {Period: "2026-11-03", Trials: 1}},
		Paying:  8,
	}
}
