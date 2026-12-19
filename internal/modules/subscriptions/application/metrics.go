package application

// The administrator's metrics of subscriptions and revenue (task M1, ADR-0027,
// decisions of the user 2026-11-28). Revenue and growth read the history that survives the purge
// (billing_ledger and subscription_status_changes, migration 00037); the snapshot reads the
// current subscriptions. Money is never added across currencies.

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// StatusPurged is the last entry of the history of a deleted business (not a status of a
// subscription: it no longer exists).
const StatusPurged = "PURGED"

// LedgerRow aggregates the decided payments of one period, currency, kind and status.
type LedgerRow struct {
	Period, Currency string
	Kind             domain.PaymentKind
	Status           domain.PaymentStatus
	Payments         int
	Amount           int64
}

// PlanRevenueRow aggregates the approved payments of one plan and billing period.
type PlanRevenueRow struct {
	Currency, PlanKey string
	Period            domain.Period
	Payments          int
	Amount            int64
}

// StatusChangeRow counts the changes of status of one period; From "" is a creation and To may
// be StatusPurged.
type StatusChangeRow struct {
	Period   string
	From, To string
	Changes  int
}

// CountRow counts something in one period.
type CountRow struct {
	Period string
	Count  int
}

// CohortRow counts the demos started in one period and how many of them ever paid.
type CohortRow struct {
	Period            string
	Trials, Converted int
}

// MetricsTx is the persistence of the metrics.
type MetricsTx interface {
	AllSubscriptions(ctx context.Context) ([]domain.Subscription, error)
	LedgerByPeriod(ctx context.Context, r period.Range) ([]LedgerRow, error)
	RevenueByPlan(ctx context.Context, r period.Range) ([]PlanRevenueRow, error)
	StatusChangesByPeriod(ctx context.Context, r period.Range) ([]StatusChangeRow, error)
	FirstPaymentsByPeriod(ctx context.Context, r period.Range) ([]CountRow, error)
	TrialCohortsByPeriod(ctx context.Context, r period.Range) ([]CohortRow, error)
	// PayingAt counts the subscriptions ACTIVE or PAST_DUE at an instant (from the history).
	PayingAt(ctx context.Context, at time.Time) (int, error)
	// RecordPurge adds the deletion of a business to the history (which survives it).
	RecordPurge(ctx context.Context, businessID uuid.UUID, from domain.Status, at time.Time) error
}

// BusinessNames returns the names of the given businesses (missing ones omitted).
type BusinessNames func(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error)

// SetBusinessNames plugs the names of the businesses (composition root only, before serving).
func (s *Service) SetBusinessNames(f BusinessNames) { s.names = f }

// PurgeSoon is a business whose data will be deleted within domain.SoonWindow.
type PurgeSoon struct {
	domain.PurgeCandidate
	Name string
}

// SubscriptionsSnapshot is the current picture of the subscriptions.
type SubscriptionsSnapshot struct {
	AsOf time.Time
	domain.Snapshot
	PurgeSoonNamed []PurgeSoon
}

// SubscriptionsMetrics returns the snapshot of every subscription (PLATFORM_ADMIN).
func (s *Service) SubscriptionsMetrics(ctx context.Context, p contract.Principal) (SubscriptionsSnapshot, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return SubscriptionsSnapshot{}, err
	}
	now := s.clock.Now()
	var subs []domain.Subscription
	var plans []domain.Plan
	err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		if subs, err = tx.AllSubscriptions(ctx); err != nil {
			return err
		}
		if err = markClinical(ctx, tx, subs); err != nil {
			return err
		}
		plans, err = tx.Plans(ctx, false)
		return err
	})
	if err != nil {
		return SubscriptionsSnapshot{}, err
	}
	out := SubscriptionsSnapshot{AsOf: now, Snapshot: domain.NewSnapshot(subs, plans, now), PurgeSoonNamed: []PurgeSoon{}}
	names := map[uuid.UUID]string{}
	if s.names != nil && len(out.PurgeSoon) > 0 {
		ids := make([]uuid.UUID, 0, len(out.PurgeSoon))
		for _, c := range out.PurgeSoon {
			ids = append(ids, c.BusinessID)
		}
		if names, err = s.names(ctx, ids); err != nil {
			return SubscriptionsSnapshot{}, err
		}
	}
	for _, c := range out.PurgeSoon {
		out.PurgeSoonNamed = append(out.PurgeSoonNamed, PurgeSoon{PurgeCandidate: c, Name: names[c.BusinessID]})
	}
	return out, nil
}

// RevenueFigures are the payments of a period in one currency, in minor units. Revenue is what
// the approved payments charged (the balance applied is not revenue).
type RevenueFigures struct {
	Revenue                    int64
	Payments                   int
	Subscribe, Change, Renewal int64
	Failed                     int
	FailedAmount               int64
	// RenewalAttempts and RenewalFailures: the charges of the automatic renewal decided.
	RenewalAttempts, RenewalFailures int
}

func (f *RevenueFigures) add(r LedgerRow) {
	if r.Kind == domain.KindRenewal {
		f.RenewalAttempts += r.Payments
	}
	if r.Status != domain.PaymentApproved {
		f.Failed += r.Payments
		f.FailedAmount += r.Amount
		if r.Kind == domain.KindRenewal {
			f.RenewalFailures += r.Payments
		}
		return
	}
	f.Revenue += r.Amount
	f.Payments += r.Payments
	switch r.Kind {
	case domain.KindSubscribe:
		f.Subscribe += r.Amount
	case domain.KindChange:
		f.Change += r.Amount
	case domain.KindRenewal:
		f.Renewal += r.Amount
	}
}

// RenewalFailurePercent is the share of failed renewal charges (nil without any).
func (f RevenueFigures) RenewalFailurePercent() *int {
	return percent(f.RenewalFailures, f.RenewalAttempts)
}

// PlanRevenue is the revenue of one plan and billing period.
type PlanRevenue struct {
	PlanKey, PlanName string
	Period            domain.Period
	Payments          int
	Revenue           int64
}

// CurrencyRevenue is the revenue of one currency.
type CurrencyRevenue struct {
	Currency string
	Totals   RevenueFigures
	Series   []period.Point[RevenueFigures]
	ByPlan   []PlanRevenue
	// MRR at the end of each period (or now), rebuilt from the history (task M3).
	MRR []period.Point[MRRPoint]
}

// Revenue is the result of RevenueMetrics: one entry per currency of the plans or of the payments.
type Revenue struct {
	Range      period.Range
	Currencies []CurrencyRevenue
}

// RevenueMetrics returns the revenue and the MRR of the range grouped by day, week, month or year
// (PLATFORM_ADMIN).
func (s *Service) RevenueMetrics(ctx context.Context, p contract.Principal, q period.Query) (Revenue, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return Revenue{}, err
	}
	r, err := period.Parse(q)
	if err != nil {
		return Revenue{}, err
	}
	var rows []LedgerRow
	var byPlan []PlanRevenueRow
	var plans []domain.Plan
	var paid []PaidRow
	var changes []StatusAtRow
	now := s.clock.Now()
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		if rows, err = tx.LedgerByPeriod(ctx, r); err != nil {
			return err
		}
		if paid, err = tx.ApprovedLedgerBefore(ctx, r.End()); err != nil {
			return err
		}
		if changes, err = tx.StatusChangesBefore(ctx, r.End()); err != nil {
			return err
		}
		if byPlan, err = tx.RevenueByPlan(ctx, r); err != nil {
			return err
		}
		plans, err = tx.Plans(ctx, false)
		return err
	})
	if err != nil {
		return Revenue{}, err
	}
	type acc struct {
		totals RevenueFigures
		series map[string]RevenueFigures
		plans  []PlanRevenue
	}
	by := map[string]*acc{}
	of := func(c string) *acc {
		a, ok := by[c]
		if !ok {
			a = &acc{series: map[string]RevenueFigures{}, plans: []PlanRevenue{}}
			by[c] = a
		}
		return a
	}
	names, order := map[string]string{}, map[string]int{}
	for _, pl := range plans {
		of(pl.Currency)
		names[pl.Key], order[pl.Key] = pl.Name, pl.SortOrder
	}
	for _, row := range rows {
		a := of(row.Currency)
		a.totals.add(row)
		f := a.series[row.Period]
		f.add(row)
		a.series[row.Period] = f
	}
	mrr := mrrSeries(r, now, paid, changes)
	for c := range mrr {
		of(c)
	}
	for _, row := range byPlan {
		a := of(row.Currency)
		a.plans = append(a.plans, PlanRevenue{PlanKey: row.PlanKey, PlanName: names[row.PlanKey], Period: row.Period, Payments: row.Payments, Revenue: row.Amount})
	}
	out := Revenue{Range: r, Currencies: []CurrencyRevenue{}}
	for c, a := range by {
		sort.Slice(a.plans, func(i, j int) bool {
			x, y := a.plans[i], a.plans[j]
			if order[x.PlanKey] != order[y.PlanKey] {
				return order[x.PlanKey] < order[y.PlanKey]
			}
			return x.PlanKey < y.PlanKey || (x.PlanKey == y.PlanKey && x.Period > y.Period) // MONTHLY before ANNUAL
		})
		m, ok := mrr[c]
		if !ok {
			m = period.Series(r, map[string]MRRPoint{})
		}
		out.Currencies = append(out.Currencies, CurrencyRevenue{Currency: c, Totals: a.totals, Series: period.Series(r, a.series), ByPlan: a.plans, MRR: m})
	}
	sort.Slice(out.Currencies, func(i, j int) bool { return out.Currencies[i].Currency < out.Currencies[j].Currency })
	return out, nil
}

// GrowthFigures are the changes of the businesses in a period.
type GrowthFigures struct {
	// NewBusinesses = NewTrials + NewUnpaid (created with a demo, pending payment or, phase PG, on
	// Booka Gratis).
	NewBusinesses, NewTrials, NewUnpaid int
	// FirstPayments: businesses that paid for the first time (became customers).
	FirstPayments int
	// TrialsConverted: of the demos started in the period, how many have ever paid.
	TrialsConverted int
	// Churned: paid subscriptions (ACTIVE or PAST_DUE) that expired, were canceled or went down to
	// Booka Gratis. TrialsExpired: demos that ended (expired or, phase PG, down to Booka Gratis).
	Churned       int
	TrialsExpired int
	// EnteredPastDue: renewals that failed (the subscription became PAST_DUE).
	EnteredPastDue int
	// Reactivated: expired (or free) subscriptions that became a paid plan or a demo again.
	Reactivated int
	Purged      int
}

func (f *GrowthFigures) add(c StatusChangeRow) {
	from, to := domain.Status(c.From), domain.Status(c.To)
	switch {
	case c.From == "" && to == domain.StatusTrialing:
		f.NewTrials += c.Changes
		f.NewBusinesses += c.Changes
	case c.From == "":
		f.NewUnpaid += c.Changes
		f.NewBusinesses += c.Changes
	case c.To == StatusPurged:
		f.Purged += c.Changes
	case (from == domain.StatusActive || from == domain.StatusPastDue) && (to == domain.StatusExpired || to == domain.StatusCanceled || c.To == domain.MetricFree):
		f.Churned += c.Changes
	case from == domain.StatusTrialing && (to == domain.StatusExpired || c.To == domain.MetricFree):
		f.TrialsExpired += c.Changes
	case (from == domain.StatusExpired || c.From == domain.MetricFree) && (to == domain.StatusActive || to == domain.StatusTrialing):
		f.Reactivated += c.Changes
	}
	if to == domain.StatusPastDue {
		f.EnteredPastDue += c.Changes
	}
}

// Growth is the result of GrowthMetrics.
type Growth struct {
	Range  period.Range
	Totals GrowthFigures
	Series []period.Point[GrowthFigures]
	// PayingAtStart: subscriptions ACTIVE or PAST_DUE when the range starts (the base of the
	// churn rate).
	PayingAtStart int
}

// ChurnPercent is Churned over PayingAtStart (nil without paying subscriptions at the start).
func (g Growth) ChurnPercent() *int { return percent(g.Totals.Churned, g.PayingAtStart) }

// TrialConversionPercent is TrialsConverted over NewTrials (nil without demos).
func (g Growth) TrialConversionPercent() *int {
	return percent(g.Totals.TrialsConverted, g.Totals.NewTrials)
}

// GrowthMetrics returns new businesses, conversions, churn and deletions of the range grouped by
// day, month or year (PLATFORM_ADMIN).
func (s *Service) GrowthMetrics(ctx context.Context, p contract.Principal, q period.Query) (Growth, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return Growth{}, err
	}
	r, err := period.Parse(q)
	if err != nil {
		return Growth{}, err
	}
	var changes []StatusChangeRow
	var firsts []CountRow
	var cohorts []CohortRow
	out := Growth{Range: r}
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		if changes, err = tx.StatusChangesByPeriod(ctx, r); err != nil {
			return err
		}
		if firsts, err = tx.FirstPaymentsByPeriod(ctx, r); err != nil {
			return err
		}
		if cohorts, err = tx.TrialCohortsByPeriod(ctx, r); err != nil {
			return err
		}
		out.PayingAtStart, err = tx.PayingAt(ctx, r.Start())
		return err
	})
	if err != nil {
		return Growth{}, err
	}
	series := map[string]GrowthFigures{}
	update := func(p string, f func(*GrowthFigures)) {
		v := series[p]
		f(&v)
		series[p] = v
		f(&out.Totals)
	}
	for _, c := range changes {
		update(c.Period, func(g *GrowthFigures) { g.add(c) })
	}
	for _, c := range firsts {
		update(c.Period, func(g *GrowthFigures) { g.FirstPayments += c.Count })
	}
	for _, c := range cohorts {
		update(c.Period, func(g *GrowthFigures) { g.TrialsConverted += c.Converted })
	}
	out.Series = period.Series(r, series)
	return out, nil
}

// percent is part over whole rounded to an integer (nil when whole is 0).
func percent(part, whole int) *int {
	if whole <= 0 {
		return nil
	}
	p := int(math.Round(float64(part) * 100 / float64(whole)))
	return &p
}
