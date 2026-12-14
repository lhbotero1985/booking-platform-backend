package postgres

// The persistence of the administrator's metrics (ADR-0027).

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

func (t *txStore) AllSubscriptions(ctx context.Context) ([]domain.Subscription, error) {
	rows, err := t.q.AllSubscriptions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]domain.Subscription, 0, len(rows))
	for _, r := range rows {
		sub, err := toDomain(sqlcgen.SubscriptionByBusinessRow(r))
		if err != nil {
			return nil, err
		}
		out = append(out, sub)
	}
	return out, nil
}

func (t *txStore) LedgerByPeriod(ctx context.Context, r period.Range) ([]application.LedgerRow, error) {
	rows, err := t.q.LedgerByPeriod(ctx, sqlcgen.LedgerByPeriodParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]application.LedgerRow, 0, len(rows))
	for _, x := range rows {
		out = append(out, application.LedgerRow{
			Period: x.Period, Currency: x.Currency, Kind: domain.PaymentKind(x.Kind), Status: domain.PaymentStatus(x.Status),
			Payments: int(x.Payments), Amount: x.AmountMinor,
		})
	}
	return out, nil
}

func (t *txStore) RevenueByPlan(ctx context.Context, r period.Range) ([]application.PlanRevenueRow, error) {
	rows, err := t.q.RevenueByPlan(ctx, sqlcgen.RevenueByPlanParams{StartAt: r.Start(), EndAt: r.End()})
	if err != nil {
		return nil, err
	}
	out := make([]application.PlanRevenueRow, 0, len(rows))
	for _, x := range rows {
		out = append(out, application.PlanRevenueRow{
			Currency: x.Currency, PlanKey: x.PlanKey, Period: domain.Period(x.BillingPeriod), Payments: int(x.Payments), Amount: x.AmountMinor,
		})
	}
	return out, nil
}

func (t *txStore) StatusChangesByPeriod(ctx context.Context, r period.Range) ([]application.StatusChangeRow, error) {
	rows, err := t.q.StatusChangesByPeriod(ctx, sqlcgen.StatusChangesByPeriodParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]application.StatusChangeRow, 0, len(rows))
	for _, x := range rows {
		out = append(out, application.StatusChangeRow{Period: x.Period, From: x.FromStatus, To: x.ToStatus, Changes: int(x.Changes)})
	}
	return out, nil
}

func (t *txStore) FirstPaymentsByPeriod(ctx context.Context, r period.Range) ([]application.CountRow, error) {
	rows, err := t.q.FirstPaymentsByPeriod(ctx, sqlcgen.FirstPaymentsByPeriodParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]application.CountRow, 0, len(rows))
	for _, x := range rows {
		out = append(out, application.CountRow{Period: x.Period, Count: int(x.Businesses)})
	}
	return out, nil
}

func (t *txStore) TrialCohortsByPeriod(ctx context.Context, r period.Range) ([]application.CohortRow, error) {
	rows, err := t.q.TrialCohortsByPeriod(ctx, sqlcgen.TrialCohortsByPeriodParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]application.CohortRow, 0, len(rows))
	for _, x := range rows {
		out = append(out, application.CohortRow{Period: x.Period, Trials: int(x.Trials), Converted: int(x.Converted)})
	}
	return out, nil
}

func (t *txStore) PayingAt(ctx context.Context, at time.Time) (int, error) {
	n, err := t.q.PayingAt(ctx, at)
	return int(n), err
}

func (t *txStore) RecordPurge(ctx context.Context, businessID uuid.UUID, from domain.Status, at time.Time) error {
	return t.statusChange(ctx, businessID, string(from), application.StatusPurged, at)
}

// ---------------------------------------------------------------------------------------------
// The acquisition and the MRR series (task M3, ADR-0028)

func (t *txStore) InsertAcquisition(ctx context.Context, businessID uuid.UUID, channel string, at time.Time) error {
	return t.q.InsertAcquisition(ctx, sqlcgen.InsertAcquisitionParams{BusinessID: businessID, Channel: channel, RegisteredAt: at})
}

func (t *txStore) UpsertSpend(ctx context.Context, s domain.Spend) (domain.Spend, error) {
	row, err := t.q.UpsertSpend(ctx, sqlcgen.UpsertSpendParams{
		ID: s.ID, Month: pgtype.Date{Time: s.Month, Valid: true}, Channel: s.Channel, Currency: s.Currency,
		AmountMinor: s.Amount, Note: s.Note, Now: s.UpdatedAt,
	})
	if err != nil {
		return domain.Spend{}, err
	}
	return toSpend(sqlcgen.SpendBetweenRow(row)), nil
}

func toSpend(r sqlcgen.SpendBetweenRow) domain.Spend {
	return domain.Spend{
		ID: r.ID, Month: r.Month.Time, Channel: r.Channel, Currency: r.Currency, Amount: r.AmountMinor, Note: r.Note,
		CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
	}
}

func (t *txStore) DeleteSpend(ctx context.Context, id uuid.UUID) (bool, error) {
	n, err := t.q.DeleteSpend(ctx, id)
	return n > 0, err
}

func (t *txStore) SpendBetween(ctx context.Context, from, to time.Time) ([]domain.Spend, error) {
	rows, err := t.q.SpendBetween(ctx, sqlcgen.SpendBetweenParams{
		FromMonth: pgtype.Date{Time: from, Valid: true}, ToMonth: pgtype.Date{Time: to, Valid: true},
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.Spend, 0, len(rows))
	for _, r := range rows {
		out = append(out, toSpend(r))
	}
	return out, nil
}

func (t *txStore) NewBusinessesByChannel(ctx context.Context, r period.Range) ([]application.ChannelCountRow, error) {
	rows, err := t.q.NewBusinessesByChannel(ctx, sqlcgen.NewBusinessesByChannelParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]application.ChannelCountRow, 0, len(rows))
	for _, x := range rows {
		out = append(out, application.ChannelCountRow{Period: x.Period, Channel: x.Channel, Count: int(x.Businesses)})
	}
	return out, nil
}

func (t *txStore) FirstPaymentsByChannel(ctx context.Context, r period.Range) ([]application.ChannelCountRow, error) {
	rows, err := t.q.FirstPaymentsByChannel(ctx, sqlcgen.FirstPaymentsByChannelParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]application.ChannelCountRow, 0, len(rows))
	for _, x := range rows {
		out = append(out, application.ChannelCountRow{Period: x.Period, Currency: x.Currency, Channel: x.Channel, Count: int(x.Businesses)})
	}
	return out, nil
}

func (t *txStore) ApprovedLedgerBefore(ctx context.Context, end time.Time) ([]application.PaidRow, error) {
	rows, err := t.q.ApprovedLedgerBefore(ctx, end)
	if err != nil {
		return nil, err
	}
	out := make([]application.PaidRow, 0, len(rows))
	for _, x := range rows {
		out = append(out, application.PaidRow{
			BusinessID: x.BusinessID, DecidedAt: x.DecidedAt, Period: domain.Period(x.BillingPeriod), Price: x.PriceMinor, Currency: x.Currency,
		})
	}
	return out, nil
}

func (t *txStore) StatusChangesBefore(ctx context.Context, end time.Time) ([]application.StatusAtRow, error) {
	rows, err := t.q.StatusChangesBefore(ctx, end)
	if err != nil {
		return nil, err
	}
	out := make([]application.StatusAtRow, 0, len(rows))
	for _, x := range rows {
		out = append(out, application.StatusAtRow{BusinessID: x.BusinessID, To: x.ToStatus, At: x.OccurredAt})
	}
	return out, nil
}
