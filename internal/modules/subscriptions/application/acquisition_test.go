package application_test

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

func TestRecordAcquisition(t *testing.T) {
	f := newFixture(t)
	a, b := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if err := f.svc.RecordAcquisition(t.Context(), a, "INSTAGRAM"); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RecordAcquisition(t.Context(), b, ""); err != nil {
		t.Fatal(err)
	}
	// Recording it again keeps the first channel (a retried creation).
	if err := f.svc.RecordAcquisition(t.Context(), a, "GOOGLE"); err != nil {
		t.Fatal(err)
	}
	if f.store.Acquisitions[a] != "INSTAGRAM" || f.store.Acquisitions[b] != subscriptions.ChannelUnknown {
		t.Fatalf("%v", f.store.Acquisitions)
	}
}

func TestRecordSpend(t *testing.T) {
	f := newFixture(t)
	in := application.SpendInput{Month: "2026-11", Channel: "INSTAGRAM", Currency: "cop", Amount: 50_000_000, Note: " pauta "}
	if _, err := f.svc.RecordSpend(t.Context(), f.owner, in); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("owner: %v", err)
	}
	s, err := f.svc.RecordSpend(t.Context(), f.admin, in)
	if err != nil {
		t.Fatal(err)
	}
	if s.MonthLabel() != "2026-11" || s.Currency != "COP" || s.Note != "pauta" || s.Amount != 50_000_000 {
		t.Fatalf("%+v", s)
	}
	// The same month, channel and currency replaces the amount and keeps the entry.
	in.Amount = 70_000_000
	again, err := f.svc.RecordSpend(t.Context(), f.admin, in)
	if err != nil || again.ID != s.ID || again.Amount != 70_000_000 {
		t.Fatalf("%+v %v", again, err)
	}
	list, err := f.svc.ListSpend(t.Context(), f.admin, "2026-01", "2026-12")
	if err != nil || len(list) != 1 {
		t.Fatalf("%v %v", list, err)
	}

	_, err = f.svc.RecordSpend(t.Context(), f.admin, application.SpendInput{Month: "2026-13", Channel: "RADIO", Currency: "CO", Amount: -1})
	var verr *application.ValidationError
	if !errors.As(err, &verr) || len(verr.Fields) != 4 {
		t.Fatalf("%v", err)
	}
	if _, err := f.svc.ListSpend(t.Context(), f.admin, "2026-12", "2026-01"); !errors.Is(err, application.ErrInvalidSpendRange) {
		t.Fatalf("reversed: %v", err)
	}
	if _, err := f.svc.ListSpend(t.Context(), f.admin, "2020-01", "2025-01"); !errors.Is(err, application.ErrInvalidSpendRange) {
		t.Fatalf("61 months: %v", err)
	}
	if err := f.svc.DeleteSpend(t.Context(), f.admin, s.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.DeleteSpend(t.Context(), f.admin, s.ID); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("again: %v", err)
	}
	want := []string{application.AuditSpendRecorded, application.AuditSpendRecorded, application.AuditSpendDeleted}
	if got := f.store.AuditActions(); len(got) != 3 || got[0] != want[0] || got[2] != want[2] {
		t.Fatalf("audit %v", got)
	}
}

func TestAcquisitionMetrics(t *testing.T) {
	f := newFixture(t)
	for _, in := range []application.SpendInput{
		{Month: "2026-10", Channel: "INSTAGRAM", Currency: "COP", Amount: 30_000_000},
		{Month: "2026-11", Channel: "INSTAGRAM", Currency: "COP", Amount: 60_000_000},
		{Month: "2026-11", Channel: "GOOGLE", Currency: "COP", Amount: 10_000_000},
		{Month: "2026-12", Channel: "GOOGLE", Currency: "COP", Amount: 99_000_000}, // outside
	} {
		if _, err := f.svc.RecordSpend(t.Context(), f.admin, in); err != nil {
			t.Fatal(err)
		}
	}
	f.store.Metrics.FirstsByChannel = []application.ChannelCountRow{
		{Period: "2026-11", Currency: "COP", Channel: "INSTAGRAM", Count: 3},
		{Period: "2026-11", Currency: "COP", Channel: "UNKNOWN", Count: 1},
		{Period: "2026-10", Currency: "USD", Channel: "GOOGLE", Count: 1},
	}
	f.store.Metrics.Registrations = []application.ChannelCountRow{
		{Period: "2026-10", Channel: "INSTAGRAM", Count: 5}, {Period: "2026-11", Channel: "INSTAGRAM", Count: 2},
		{Period: "2026-11", Channel: "UNKNOWN", Count: 4},
	}
	q := period.Query{From: "2026-10-15", To: "2026-11-30", GroupBy: "month"}
	if _, err := f.svc.AcquisitionMetrics(t.Context(), f.owner, q); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("owner: %v", err)
	}
	for _, g := range []string{"day", "week"} {
		var inv *period.InvalidError
		if _, err := f.svc.AcquisitionMetrics(t.Context(), f.admin, period.Query{From: q.From, To: q.To, GroupBy: g}); !errors.As(err, &inv) {
			t.Fatalf("%s: %v", g, err)
		}
	}
	a, err := f.svc.AcquisitionMetrics(t.Context(), f.admin, q)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.Currencies) != 2 || a.Currencies[0].Currency != "COP" || a.Currencies[1].Currency != "USD" {
		t.Fatalf("currencies %+v", a.Currencies)
	}
	cop := a.Currencies[0]
	// October's spend counts whole although the range starts on the 15th.
	if cop.Totals.Spend != 100_000_000 || cop.Totals.FirstPayments != 4 || *cop.Totals.CAC() != 25_000_000 {
		t.Fatalf("totals %+v", cop.Totals)
	}
	if len(cop.Series) != 2 || cop.Series[0].Value.Spend != 30_000_000 || cop.Series[0].Value.CAC() != nil ||
		cop.Series[1].Value.Spend != 70_000_000 || *cop.Series[1].Value.CAC() != 17_500_000 {
		t.Fatalf("series %+v", cop.Series)
	}
	// In the order of the channels, UNKNOWN last; a channel without first payments has no CAC.
	byCh := cop.ByChannel
	if len(byCh) != 3 || byCh[0].Channel != "INSTAGRAM" || byCh[1].Channel != "GOOGLE" || byCh[2].Channel != "UNKNOWN" {
		t.Fatalf("channels %+v", byCh)
	}
	if *byCh[0].CAC() != 30_000_000 || byCh[1].CAC() != nil || byCh[2].Spend != 0 || *byCh[2].CAC() != 0 {
		t.Fatalf("channels %+v", byCh)
	}
	if usd := a.Currencies[1]; usd.Totals.Spend != 0 || *usd.Totals.CAC() != 0 {
		t.Fatalf("usd %+v", usd.Totals)
	}
	if len(a.Channels) != 2 || a.Channels[0] != (application.ChannelRegistrations{Channel: "INSTAGRAM", NewBusinesses: 7}) ||
		a.Channels[1].NewBusinesses != 4 {
		t.Fatalf("registrations %+v", a.Channels)
	}

	y, err := f.svc.AcquisitionMetrics(t.Context(), f.admin, period.Query{From: "2026-01-01", To: "2026-12-31", GroupBy: "year"})
	if err != nil {
		t.Fatal(err)
	}
	if s := y.Currencies[0].Series; len(s) != 1 || s[0].Period != "2026" || s[0].Value.Spend != 199_000_000 {
		t.Fatalf("year %+v", s)
	}
}

func TestRevenueMRRSeries(t *testing.T) {
	f := newFixture(t) // now: 2026-11-24 12:00 UTC
	monthly, annual, courtesy, churned := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	at := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 15, 0, 0, 0, time.UTC) }
	f.store.Metrics.Paid = []application.PaidRow{
		{BusinessID: monthly, DecidedAt: at(9, 10), Period: domain.PeriodMonthly, Price: 2_990_000, Currency: "COP"},
		{BusinessID: monthly, DecidedAt: at(11, 10), Period: domain.PeriodMonthly, Price: 5_990_000, Currency: "COP"}, // changed plan
		{BusinessID: annual, DecidedAt: at(10, 5), Period: domain.PeriodAnnual, Price: 12_000_000, Currency: "COP"},
		{BusinessID: churned, DecidedAt: at(9, 1), Period: domain.PeriodMonthly, Price: 2_990_000, Currency: "COP"},
	}
	f.store.Metrics.StatusAt = []application.StatusAtRow{
		{BusinessID: monthly, To: "TRIALING", At: at(9, 3)}, {BusinessID: monthly, To: "ACTIVE", At: at(9, 10)},
		{BusinessID: annual, To: "PENDING_PAYMENT", At: at(10, 5)}, {BusinessID: annual, To: "ACTIVE", At: at(10, 5).Add(time.Minute)},
		{BusinessID: courtesy, To: "ACTIVE", At: at(9, 1)}, // no payment: not MRR
		{BusinessID: churned, To: "ACTIVE", At: at(9, 1)}, {BusinessID: churned, To: "EXPIRED", At: at(10, 20)},
	}
	r, err := f.svc.RevenueMetrics(t.Context(), f.admin, period.Query{From: "2026-09-01", To: "2026-12-31", GroupBy: "month"})
	if err != nil {
		t.Fatal(err)
	}
	var cop *application.CurrencyRevenue
	for i := range r.Currencies {
		if r.Currencies[i].Currency == "COP" {
			cop = &r.Currencies[i]
		}
	}
	if cop == nil || len(cop.MRR) != 4 {
		t.Fatalf("%+v", r.Currencies)
	}
	want := []application.MRRPoint{
		{MRR: 2_990_000 + 2_990_000, Paying: 2}, // September: monthly and churned
		{MRR: 2_990_000 + 1_000_000, Paying: 2}, // October: churned left, annual is 12M/12
		{MRR: 5_990_000 + 1_000_000, Paying: 2}, // November (now): the price of the last payment
		{MRR: 5_990_000 + 1_000_000, Paying: 2}} // December has not come: measured now too
	for i, w := range want {
		if cop.MRR[i].Value != w {
			t.Fatalf("%s: %+v, want %+v", cop.MRR[i].Period, cop.MRR[i].Value, w)
		}
	}
}
