package postgres

import (
	"context"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

func (t *txStore) UserCounts(ctx context.Context, r period.Range) (contract.UserCounts, error) {
	c, err := t.q.UserCounts(ctx)
	if err != nil {
		return contract.UserCounts{}, err
	}
	rows, err := t.q.NewUsersByPeriod(ctx, sqlcgen.NewUsersByPeriodParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return contract.UserCounts{}, err
	}
	out := contract.UserCounts{Total: int(c.Total), Owners: int(c.Owners), Professionals: int(c.Professionals),
		WithoutBusiness: int(c.WithoutBusiness), New: make([]period.Count, 0, len(rows))}
	for _, x := range rows {
		out.New = append(out.New, period.Count{Period: x.Period, Count: int(x.Users)})
	}
	return out, nil
}
