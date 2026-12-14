package postgres

// The persistence of the administrator's metrics (ADR-0027).

import (
	"context"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

func (t *txStore) MessagesByPeriod(ctx context.Context, r period.Range) ([]application.MessageCount, error) {
	rows, err := t.q.MessagesByPeriod(ctx, sqlcgen.MessagesByPeriodParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return nil, err
	}
	out := make([]application.MessageCount, 0, len(rows))
	for _, x := range rows {
		out = append(out, application.MessageCount{Period: x.Period, Channel: domain.Channel(x.Channel), Status: domain.Status(x.Status), Count: int(x.Messages)})
	}
	return out, nil
}
