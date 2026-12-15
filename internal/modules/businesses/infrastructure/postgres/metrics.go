package postgres

// The persistence of the administrator's metrics (ADR-0027).

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

func (t *txStore) BusinessCounts(ctx context.Context) (application.BusinessCounts, error) {
	out := application.BusinessCounts{ByStatus: map[domain.Status]int{}}
	statuses, err := t.q.BusinessesByStatus(ctx)
	if err != nil {
		return out, err
	}
	for _, r := range statuses {
		out.ByStatus[domain.Status(r.Status)] = int(r.Businesses)
	}
	types, err := t.q.BusinessesByType(ctx)
	if err != nil {
		return out, err
	}
	for _, r := range types {
		out.ByType = append(out.ByType, application.TypeCount{Key: r.Key, Name: r.Name, Active: r.Active, Businesses: int(r.Businesses)})
	}
	cities, err := t.q.BusinessesByCity(ctx)
	if err != nil {
		return out, err
	}
	for _, r := range cities {
		out.ByCity = append(out.ByCity, application.CityCount{CountryCode: r.CountryCode, CityID: r.CityID, Businesses: int(r.Businesses), Active: int(r.Active)})
	}
	return out, nil
}

func (t *txStore) ActiveBusinessCities(ctx context.Context) ([]application.BusinessCity, error) {
	rows, err := t.q.ActiveBusinessCities(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]application.BusinessCity, len(rows))
	for i, r := range rows {
		out[i] = application.BusinessCity{BusinessID: r.ID, CityID: r.CityID}
	}
	return out, nil
}

func (t *txStore) PendingSetups(ctx context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error) {
	return t.q.PendingSetups(ctx, sqlcgen.PendingSetupsParams{After: after, MaxRows: int32(limit)}) //nolint:gosec // a small constant
}

func (t *txStore) MarkSetupCompleted(ctx context.Context, ids []uuid.UUID, at time.Time) (int, error) {
	n, err := t.q.MarkSetupCompleted(ctx, sqlcgen.MarkSetupCompletedParams{Ids: ids, At: at})
	return int(n), err
}

func (t *txStore) SetupCounts(ctx context.Context) (total, completed int, err error) {
	r, err := t.q.SetupCounts(ctx)
	return int(r.Total), int(r.Completed), err
}

func (t *txStore) SetupCompletedByPeriod(ctx context.Context, r period.Range) ([]application.SetupPeriodRow, error) {
	rows, err := t.q.SetupCompletedByPeriod(ctx, sqlcgen.SetupCompletedByPeriodParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]application.SetupPeriodRow, 0, len(rows))
	for _, x := range rows {
		out = append(out, application.SetupPeriodRow{Period: x.Period, Completed: int(x.Completed), Seconds: x.Seconds})
	}
	return out, nil
}

func (t *txStore) SetupCohortsByPeriod(ctx context.Context, r period.Range) ([]application.SetupCohortRow, error) {
	rows, err := t.q.SetupCohortsByPeriod(ctx, sqlcgen.SetupCohortsByPeriodParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]application.SetupCohortRow, 0, len(rows))
	for _, x := range rows {
		out = append(out, application.SetupCohortRow{Period: x.Period, Registered: int(x.Registered), Completed: int(x.Completed)})
	}
	return out, nil
}
