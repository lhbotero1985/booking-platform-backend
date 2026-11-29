package postgres

// The persistence of the administrator's activity metrics (ADR-0027).

import (
	"context"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/sqlcgen"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

func (t *txStore) ActivityRows(ctx context.Context, r period.Range, top int) (application.ActivityRows, error) {
	var out application.ActivityRows
	appts, err := t.q.AppointmentsByPeriod(ctx, sqlcgen.AppointmentsByPeriodParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return out, err
	}
	for _, x := range appts {
		out.Appointments = append(out.Appointments, application.StatusCount{Period: x.Period, Status: domain.Status(x.Status), Count: int(x.Appointments)})
	}
	total, err := t.q.CustomerTotal(ctx)
	if err != nil {
		return out, err
	}
	out.Customers = int(total)
	customers, err := t.q.NewCustomersByPeriod(ctx, sqlcgen.NewCustomersByPeriodParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return out, err
	}
	for _, x := range customers {
		out.NewCustomers = append(out.NewCustomers, period.Count{Period: x.Period, Count: int(x.Customers)})
	}
	reviews, err := t.q.ReviewsByPeriod(ctx, sqlcgen.ReviewsByPeriodParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return out, err
	}
	for _, x := range reviews {
		out.Reviews = append(out.Reviews, application.ReviewCount{Period: x.Period, Reviews: int(x.Reviews),
			BusinessRatingSum: int(x.BusinessRatingSum), ProfessionalRatingSum: int(x.ProfessionalRatingSum)})
	}
	booked, err := t.q.BookedByPeriod(ctx, sqlcgen.BookedByPeriodParams{
		Unit: r.SQLUnit(), Tz: r.TimeZone(), Format: r.SQLFormat(), StartAt: r.Start(), EndAt: r.End(),
	})
	if err != nil {
		return out, err
	}
	for _, x := range booked {
		out.Booked = append(out.Booked, period.Count{Period: x.Period, Count: int(x.Appointments)})
	}
	firsts, err := t.q.FirstBookingsInRange(ctx, sqlcgen.FirstBookingsInRangeParams{StartAt: r.Start(), EndAt: r.End()})
	if err != nil {
		return out, err
	}
	for _, x := range firsts {
		out.FirstBookings = append(out.FirstBookings, application.FirstBooking{BusinessID: x.BusinessID, At: x.FirstAt})
	}
	with, err := t.q.BusinessesWithBookings(ctx)
	if err != nil {
		return out, err
	}
	out.BusinessesWithBookings = int(with)
	tops, err := t.q.TopBusinessesByAppointments(ctx, sqlcgen.TopBusinessesByAppointmentsParams{
		StartAt: r.Start(), EndAt: r.End(), MaxRows: int32(top), //nolint:gosec // small constant
	})
	if err != nil {
		return out, err
	}
	for _, x := range tops {
		out.Top = append(out.Top, application.TopBusinessRow{BusinessID: x.BusinessID, Appointments: int(x.Appointments), Completed: int(x.Completed)})
	}
	return out, nil
}
