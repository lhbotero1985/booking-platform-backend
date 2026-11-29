package postgres

import (
	"context"

	professionals "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

func (t *txStore) ProfessionalCounts(ctx context.Context, r period.Range) (professionals.ProfessionalCounts, error) {
	c, err := t.q.ProfessionalCounts(ctx)
	if err != nil {
		return professionals.ProfessionalCounts{}, err
	}
	rows, err := t.q.NewProfessionalsByPeriod(ctx, sqlcgen.NewProfessionalsByPeriodParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return professionals.ProfessionalCounts{}, err
	}
	out := professionals.ProfessionalCounts{Total: int(c.Total), Active: int(c.Active), New: make([]period.Count, 0, len(rows))}
	for _, x := range rows {
		out.New = append(out.New, period.Count{Period: x.Period, Count: int(x.Professionals)})
	}
	return out, nil
}
