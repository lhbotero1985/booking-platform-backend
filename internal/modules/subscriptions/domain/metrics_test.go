package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestSnapshot(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	at := func(d time.Duration) *time.Time { x := now.Add(d); return &x }
	day := 24 * time.Hour
	plans := []Plan{
		{Key: "pro", Name: "Pro", MonthlyPrice: 60_000, AnnualPrice: 600_000, Currency: "COP", SortOrder: 20},
		{Key: "solo", Name: "Solo", MonthlyPrice: 30_000, AnnualPrice: 300_000, Currency: "COP", SortOrder: 10},
		{Key: "us", Name: "US", MonthlyPrice: 1_000, AnnualPrice: 12_000, Currency: "USD", SortOrder: 30},
	}
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	purgeA, purgeB := id(), id()
	subs := []Subscription{
		// Demos: one ends in 3 days (soon), one in 10 days.
		{BusinessID: id(), Status: StatusTrialing, TrialEndsAt: at(3 * day)},
		{BusinessID: id(), Status: StatusTrialing, TrialEndsAt: at(10 * day)},
		// Monthly Pro, renews in 10 days with 5 000 of credit: 55 000 expected.
		{BusinessID: id(), Status: StatusActive, PlanKey: "pro", Period: PeriodMonthly, PeriodEnd: at(10 * day), Credit: 5_000},
		// Annual Solo, renews in 200 days: 300 000 / 12 = 25 000 of MRR, nothing expected.
		{BusinessID: id(), Status: StatusActive, PlanKey: "solo", Period: PeriodAnnual, PeriodEnd: at(200 * day)},
		// Monthly Solo canceled: counted in MRR, not expected.
		{BusinessID: id(), Status: StatusActive, PlanKey: "solo", Period: PeriodMonthly, PeriodEnd: at(5 * day), CancelAtPeriodEnd: true},
		// Courtesy Pro: not paying.
		{BusinessID: id(), Status: StatusActive, PlanKey: "pro"},
		// Past due Pro: at risk, retried tomorrow.
		{BusinessID: id(), Status: StatusPastDue, PlanKey: "pro", Period: PeriodMonthly, PeriodEnd: at(-2 * day), NextChargeAt: at(day)},
		// USD monthly.
		{BusinessID: id(), Status: StatusActive, PlanKey: "us", Period: PeriodMonthly, PeriodEnd: at(40 * day)},
		// Expired 28 days ago, noticed 2 days ago: deleted in 5 days (notice + 7 days).
		{BusinessID: purgeA, Status: StatusExpired, ExpiredAt: at(-28 * day), DeletionNoticeAt: at(-2 * day)},
		// Never paid, created 29 days ago, not noticed: deleted in 7 days (now + 7 days).
		{BusinessID: purgeB, Status: StatusPendingPayment, CreatedAt: now.Add(-29 * day)},
		// Expired 2 days ago: in retention, deleted in 28 days.
		{BusinessID: id(), Status: StatusExpired, ExpiredAt: at(-2 * day)},
	}
	s := NewSnapshot(subs, plans, now)
	if s.Total != 11 || s.ByStatus[StatusActive] != 5 || s.ByStatus[StatusTrialing] != 2 || s.ByStatus[StatusCanceled] != 0 {
		t.Fatalf("status %+v", s.ByStatus)
	}
	if s.UpToDate != 4 || s.Courtesy != 1 || s.TrialsEndingSoon != 1 || s.CancelingAtPeriodEnd != 1 || s.InRetention != 3 {
		t.Fatalf("counts %+v", s)
	}
	if len(s.PurgeSoon) != 2 || s.PurgeSoon[0].BusinessID != purgeA || !s.PurgeSoon[0].PurgeAt.Equal(now.Add(5*day)) ||
		s.PurgeSoon[1].BusinessID != purgeB || !s.PurgeSoon[1].PurgeAt.Equal(now.Add(7*day)) {
		t.Fatalf("purge %+v", s.PurgeSoon)
	}
	if len(s.ByPlan) != 3 || s.ByPlan[0].Key != "solo" || s.ByPlan[0].Monthly != 1 || s.ByPlan[0].Annual != 1 ||
		s.ByPlan[1].Key != "pro" || s.ByPlan[1].Monthly != 2 || s.ByPlan[1].Courtesy != 1 {
		t.Fatalf("plans %+v", s.ByPlan)
	}
	if len(s.Recurring) != 2 {
		t.Fatalf("currencies %+v", s.Recurring)
	}
	cop, usd := s.Recurring[0], s.Recurring[1]
	// MRR: 60 000 + 30 000 + 300 000/12 = 115 000; 3 paying (the past due one is at risk).
	if cop.Currency != "COP" || cop.Paying != 3 || cop.MRR != 115_000 || cop.ARR() != 1_380_000 || cop.ARPA() != 38_333 ||
		cop.PastDueMRR != 60_000 || cop.ExpectedNext30Days != 55_000+60_000 || cop.OutstandingCredit != 5_000 {
		t.Fatalf("COP %+v", cop)
	}
	if usd.Paying != 1 || usd.MRR != 1_000 || usd.ExpectedNext30Days != 0 {
		t.Fatalf("USD %+v", usd)
	}
	empty := NewSnapshot(nil, plans, now)
	if empty.Total != 0 || len(empty.ByStatus) != 6 || len(empty.Recurring) != 2 || empty.Recurring[0].ARPA() != 0 {
		t.Fatalf("empty %+v", empty)
	}
}
