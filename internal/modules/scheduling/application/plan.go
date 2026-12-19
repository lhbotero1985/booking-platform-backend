package application

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
)

// The plan of the business may cap its online appointments of a month (phase PG, PG-B2,
// ADR-0042: Booka Gratis, 50). The count covers the appointments created from the app or the
// assistant since the first day of the business's month (any status), under a per-business lock
// taken after the customer's and before the agenda's, so two bookings cannot both take the last
// one. The staff's appointments are never capped.

// ErrPlanAppointmentLimit means the business used the online appointments of its plan this month.
var ErrPlanAppointmentLimit = errors.New("scheduling: the plan's online appointments of the month are used up")

// SetPlanFeatures links the plans (phase PG); nil (the default) caps nothing. Wiring only,
// before serving.
func (s *Service) SetPlanFeatures(f subscriptions.PlanFeatures) { s.plans = f }

// onlineCap is the plan's monthly cap of online appointments; nil: none.
func (s *Service) onlineCap(ctx context.Context, businessID uuid.UUID) (*int, error) {
	if s.plans == nil {
		return nil, nil
	}
	f, err := s.plans.FeaturesOf(ctx, businessID)
	if err != nil {
		return nil, err
	}
	return f.MonthlyAppointments, nil
}

// monthBounds is [first day of the month of now, first day of the next) in loc.
func monthBounds(now time.Time, loc *time.Location) (time.Time, time.Time) {
	l := now.In(loc)
	from := time.Date(l.Year(), l.Month(), 1, 0, 0, 0, 0, loc)
	return from, from.AddDate(0, 1, 0)
}

// checkOnlineCap takes the business's lock and refuses a booking past the cap (nil: no cap).
func checkOnlineCap(ctx context.Context, tx Tx, businessID uuid.UUID, limit *int, loc *time.Location, now time.Time) error {
	if limit == nil {
		return nil
	}
	if err := tx.LockOnlineBookings(ctx, businessID); err != nil {
		return err
	}
	from, to := monthBounds(now, loc)
	n, err := tx.OnlineAppointmentsBetween(ctx, businessID, from, to)
	if err != nil {
		return err
	}
	if n >= *limit {
		return ErrPlanAppointmentLimit
	}
	return nil
}

// OnlineAppointmentsThisMonth counts the business's online appointments of its current month
// (its time zone) and returns its plan's cap (nil: unlimited). Internal: no principal (the
// business's subscription and its public page show it).
func (s *Service) OnlineAppointmentsThisMonth(ctx context.Context, businessID uuid.UUID) (used int, limit *int, err error) {
	if limit, err = s.onlineCap(ctx, businessID); err != nil {
		return 0, nil, err
	}
	pol, err := s.d.Businesses.BookingPolicyOf(ctx, businessID)
	if err != nil {
		return 0, nil, err
	}
	loc, err := location(pol)
	if err != nil {
		return 0, nil, err
	}
	from, to := monthBounds(s.d.Clock.Now(), loc)
	err = s.d.Store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		used, err = tx.OnlineAppointmentsBetween(ctx, businessID, from, to)
		return err
	})
	return used, limit, err
}
