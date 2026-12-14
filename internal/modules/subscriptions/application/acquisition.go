package application

// The acquisition of businesses and the CAC (task M3, ADR-0028, decisions of the user
// 2026-11-29): the channel of each new business, the spend the platform administrator records
// per month, channel and currency, and the CAC = spend / businesses that paid for the first time.
// Also the MRR series, rebuilt from the history (billing_ledger and subscription_status_changes).

import (
	"context"
	"errors"
	"math"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// Audited actions of the spend.
const (
	AuditSpendRecorded = "acquisition_spend.recorded"
	AuditSpendDeleted  = "acquisition_spend.deleted"
)

// Field error codes of the spend.
const (
	CodeInvalidMonth    = "INVALID_MONTH"
	CodeInvalidChannel  = "INVALID_CHANNEL"
	CodeInvalidCurrency = "INVALID_CURRENCY"
	CodeInvalidAmount   = "INVALID_AMOUNT"
	CodeInvalidNote     = "INVALID_NOTE"
)

// MaxSpendMonths bounds a list of the spend (five years).
const MaxSpendMonths = 60

// ErrInvalidSpendRange means the months of a list are invalid, reversed or too many.
var ErrInvalidSpendRange = errors.New("subscriptions: invalid months")

// ChannelCountRow counts businesses of one period and channel (and currency, for payments).
type ChannelCountRow struct {
	Period, Currency, Channel string
	Count                     int
}

// PaidRow is an approved payment of the history (MRR series).
type PaidRow struct {
	BusinessID uuid.UUID
	DecidedAt  time.Time
	Period     domain.Period
	Price      int64
	Currency   string
}

// StatusAtRow is a change of status of the history (MRR series).
type StatusAtRow struct {
	BusinessID uuid.UUID
	To         string
	At         time.Time
}

// AcquisitionTx is the persistence of the acquisition.
type AcquisitionTx interface {
	InsertAcquisition(ctx context.Context, businessID uuid.UUID, channel string, at time.Time) error
	UpsertSpend(ctx context.Context, s domain.Spend) (domain.Spend, error)
	DeleteSpend(ctx context.Context, id uuid.UUID) (bool, error)
	// SpendBetween lists the entries of the months from–to (first days, inclusive).
	SpendBetween(ctx context.Context, from, to time.Time) ([]domain.Spend, error)
	NewBusinessesByChannel(ctx context.Context, r period.Range) ([]ChannelCountRow, error)
	FirstPaymentsByChannel(ctx context.Context, r period.Range) ([]ChannelCountRow, error)
	// The history before an instant, in order per business.
	ApprovedLedgerBefore(ctx context.Context, end time.Time) ([]PaidRow, error)
	StatusChangesBefore(ctx context.Context, end time.Time) ([]StatusAtRow, error)
}

// RecordAcquisition implements contract.Acquisitions: "" (not answered) is ChannelUnknown; the
// businesses module validated the channel.
func (s *Service) RecordAcquisition(ctx context.Context, businessID uuid.UUID, channel string) error {
	if channel == "" {
		channel = subscriptions.ChannelUnknown
	}
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		return tx.InsertAcquisition(ctx, businessID, channel, s.clock.Now())
	})
}

// SpendInput records the spend of a month, channel and currency (it replaces the previous one).
type SpendInput struct {
	Month, Channel, Currency string
	Amount                   int64
	Note                     string
}

// RecordSpend creates or replaces the spend of a month, channel and currency (PLATFORM_ADMIN).
// Audited.
func (s *Service) RecordSpend(ctx context.Context, p contract.Principal, in SpendInput) (domain.Spend, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return domain.Spend{}, err
	}
	var verr ValidationError
	month, err := domain.ParseMonth(in.Month)
	if err != nil {
		verr.add("month", required(in.Month, CodeInvalidMonth))
	}
	if !subscriptions.ValidChannel(in.Channel) {
		verr.add("channel", required(in.Channel, CodeInvalidChannel))
	}
	currency, err := domain.ParseCurrency(in.Currency)
	if err != nil {
		verr.add("currency", required(in.Currency, CodeInvalidCurrency))
	}
	if !domain.ValidSpendAmount(in.Amount) {
		verr.add("amountMinor", CodeInvalidAmount)
	}
	note, err := domain.ParseSpendNote(in.Note)
	if err != nil {
		verr.add("note", CodeInvalidNote)
	}
	if err := verr.orNil(); err != nil {
		return domain.Spend{}, err
	}
	var out domain.Spend
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		now := s.clock.Now()
		out, err = tx.UpsertSpend(ctx, domain.Spend{
			ID: uuid.Must(uuid.NewV7()), Month: month, Channel: in.Channel, Currency: currency, Amount: in.Amount, Note: note,
			CreatedAt: now, UpdatedAt: now,
		})
		if err != nil {
			return err
		}
		return tx.AppendAudit(ctx, audit.New(ctx, now, AuditSpendRecorded, audit.Success).Actor(p.UserID).
			Resource("acquisition_spend", out.ID.String()).Meta("month", out.MonthLabel()).Meta("channel", out.Channel).
			Meta("currency", out.Currency))
	})
	return out, err
}

// DeleteSpend removes an entry of the spend (PLATFORM_ADMIN; ErrNotFound if absent). Audited.
func (s *Service) DeleteSpend(ctx context.Context, p contract.Principal, id uuid.UUID) error {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return err
	}
	return s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
		ok, err := tx.DeleteSpend(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		return tx.AppendAudit(ctx, audit.New(ctx, s.clock.Now(), AuditSpendDeleted, audit.Success).Actor(p.UserID).
			Resource("acquisition_spend", id.String()))
	})
}

// ListSpend lists the spend of the months from–to (YYYY-MM, inclusive, at most MaxSpendMonths)
// by month, channel and currency (PLATFORM_ADMIN).
func (s *Service) ListSpend(ctx context.Context, p contract.Principal, from, to string) ([]domain.Spend, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return nil, err
	}
	var verr ValidationError
	f, err := domain.ParseMonth(from)
	if err != nil {
		verr.add("from", required(from, CodeInvalidMonth))
	}
	t, err := domain.ParseMonth(to)
	if err != nil {
		verr.add("to", required(to, CodeInvalidMonth))
	}
	if err := verr.orNil(); err != nil {
		return nil, err
	}
	if t.Before(f) || t.After(f.AddDate(0, MaxSpendMonths-1, 0)) {
		return nil, ErrInvalidSpendRange
	}
	var out []domain.Spend
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		out, err = tx.SpendBetween(ctx, f, t)
		return err
	})
	return out, err
}

// AcquisitionFigures are the spend and the new paying businesses of a period, channel or total,
// in one currency. CAC is Spend / FirstPayments in minor units (nil without first payments).
type AcquisitionFigures struct {
	Spend         int64
	FirstPayments int
}

// CAC is the cost of acquiring each paying business (nil without any).
func (f AcquisitionFigures) CAC() *int64 {
	if f.FirstPayments == 0 {
		return nil
	}
	c := int64(math.Round(float64(f.Spend) / float64(f.FirstPayments)))
	return &c
}

// ChannelAcquisition is the acquisition of one channel in one currency.
type ChannelAcquisition struct {
	Channel string
	AcquisitionFigures
}

// CurrencyAcquisition is the acquisition in one currency.
type CurrencyAcquisition struct {
	Currency  string
	Totals    AcquisitionFigures
	Series    []period.Point[AcquisitionFigures]
	ByChannel []ChannelAcquisition
}

// ChannelRegistrations counts the businesses registered through a channel.
type ChannelRegistrations struct {
	Channel       string
	NewBusinesses int
}

// Acquisition is the result of AcquisitionMetrics.
type Acquisition struct {
	Range      period.Range
	Currencies []CurrencyAcquisition
	// NewBusinesses per channel (any currency), UNKNOWN included.
	Channels []ChannelRegistrations
}

// AcquisitionMetrics returns the spend, the first payments and the CAC per currency and channel
// of the range grouped by month or year (PLATFORM_ADMIN; the spend is monthly).
func (s *Service) AcquisitionMetrics(ctx context.Context, p contract.Principal, q period.Query) (Acquisition, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return Acquisition{}, err
	}
	r, err := period.Parse(q)
	if err != nil {
		return Acquisition{}, err
	}
	if err := r.Require(period.Month, period.Year); err != nil {
		return Acquisition{}, err
	}
	from, _ := domain.ParseMonth(r.From()[:7])
	to, _ := domain.ParseMonth(r.To()[:7])
	var spend []domain.Spend
	var regs, firsts []ChannelCountRow
	err = s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		if spend, err = tx.SpendBetween(ctx, from, to); err != nil {
			return err
		}
		if regs, err = tx.NewBusinessesByChannel(ctx, r); err != nil {
			return err
		}
		firsts, err = tx.FirstPaymentsByChannel(ctx, r)
		return err
	})
	if err != nil {
		return Acquisition{}, err
	}
	type acc struct {
		totals    AcquisitionFigures
		series    map[string]AcquisitionFigures
		byChannel map[string]AcquisitionFigures
	}
	by := map[string]*acc{}
	of := func(c string) *acc {
		a, ok := by[c]
		if !ok {
			a = &acc{series: map[string]AcquisitionFigures{}, byChannel: map[string]AcquisitionFigures{}}
			by[c] = a
		}
		return a
	}
	add := func(currency, label, channel string, f func(*AcquisitionFigures)) {
		a := of(currency)
		f(&a.totals)
		v := a.series[label]
		f(&v)
		a.series[label] = v
		c := a.byChannel[channel]
		f(&c)
		a.byChannel[channel] = c
	}
	for _, e := range spend {
		label := e.MonthLabel()
		if r.Grouping == period.Year {
			label = label[:4]
		}
		add(e.Currency, label, e.Channel, func(f *AcquisitionFigures) { f.Spend += e.Amount })
	}
	for _, c := range firsts {
		add(c.Currency, c.Period, c.Channel, func(f *AcquisitionFigures) { f.FirstPayments += c.Count })
	}
	out := Acquisition{Range: r, Currencies: []CurrencyAcquisition{}, Channels: []ChannelRegistrations{}}
	for cur, a := range by {
		ca := CurrencyAcquisition{Currency: cur, Totals: a.totals, Series: period.Series(r, a.series), ByChannel: []ChannelAcquisition{}}
		for ch, f := range a.byChannel {
			ca.ByChannel = append(ca.ByChannel, ChannelAcquisition{Channel: ch, AcquisitionFigures: f})
		}
		sort.Slice(ca.ByChannel, func(i, j int) bool {
			return channelOrder(ca.ByChannel[i].Channel) < channelOrder(ca.ByChannel[j].Channel)
		})
		out.Currencies = append(out.Currencies, ca)
	}
	sort.Slice(out.Currencies, func(i, j int) bool { return out.Currencies[i].Currency < out.Currencies[j].Currency })
	counts := map[string]int{}
	for _, c := range regs {
		counts[c.Channel] += c.Count
	}
	for ch, n := range counts {
		out.Channels = append(out.Channels, ChannelRegistrations{Channel: ch, NewBusinesses: n})
	}
	sort.Slice(out.Channels, func(i, j int) bool {
		return channelOrder(out.Channels[i].Channel) < channelOrder(out.Channels[j].Channel)
	})
	return out, nil
}

// channelOrder sorts the channels as listed, UNKNOWN last.
func channelOrder(c string) int {
	for i, x := range subscriptions.AcquisitionChannels {
		if c == x {
			return i
		}
	}
	return len(subscriptions.AcquisitionChannels)
}

// MRRPoint is the MRR at the end of a period in one currency.
type MRRPoint struct {
	MRR    int64
	Paying int
}

// mrrSeries rebuilds the MRR at the end of each period of r (or now, if earlier) per currency:
// the subscriptions ACTIVE at that instant with an approved payment before it, at the price of
// their last one (the annual ones add up to their twelfth part, as in the snapshot). The current snapshot uses the current price
// of the plan instead, so the last point may differ from it after a price change.
func mrrSeries(r period.Range, now time.Time, paid []PaidRow, changes []StatusAtRow) map[string][]period.Point[MRRPoint] {
	type biz struct {
		paid    []PaidRow
		changes []StatusAtRow
	}
	all := map[uuid.UUID]*biz{}
	get := func(id uuid.UUID) *biz {
		b, ok := all[id]
		if !ok {
			b = &biz{}
			all[id] = b
		}
		return b
	}
	for _, x := range paid {
		get(x.BusinessID).paid = append(get(x.BusinessID).paid, x)
	}
	for _, x := range changes {
		get(x.BusinessID).changes = append(get(x.BusinessID).changes, x)
	}
	type sums struct {
		monthly, annual int64
		paying          int
	}
	by := map[string]map[string]sums{}
	for _, label := range r.Periods() {
		at := r.PeriodEnd(label)
		if at.After(now) {
			at = now
		}
		for _, b := range all {
			i := sort.Search(len(b.changes), func(i int) bool { return !b.changes[i].At.Before(at) }) - 1
			if i < 0 || domain.Status(b.changes[i].To) != domain.StatusActive {
				continue
			}
			j := sort.Search(len(b.paid), func(j int) bool { return !b.paid[j].DecidedAt.Before(at) }) - 1
			if j < 0 {
				continue // a courtesy: ACTIVE without payments
			}
			last := b.paid[j]
			if by[last.Currency] == nil {
				by[last.Currency] = map[string]sums{}
			}
			v := by[last.Currency][label]
			if last.Period == domain.PeriodAnnual {
				v.annual += last.Price
			} else {
				v.monthly += last.Price
			}
			v.paying++
			by[last.Currency][label] = v
		}
	}
	out := map[string][]period.Point[MRRPoint]{}
	for cur, m := range by {
		points := map[string]MRRPoint{}
		for label, v := range m {
			points[label] = MRRPoint{MRR: v.monthly + v.annual/12, Paying: v.paying} // as the snapshot
		}
		out[cur] = period.Series(r, points)
	}
	return out
}
