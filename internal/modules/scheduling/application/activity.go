package application

// The administrator's metrics of the activity of the platform (task M1, ADR-0027):
// appointments by the day they take place, the businesses with the most appointments, customers,
// reviews, and (through their contracts) accounts and professionals. Counts only: the money of
// the appointments belongs to each business (its statistics, P-12).

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// TopBusinessesLimit bounds the list of the businesses with the most appointments.
const TopBusinessesLimit = 10

// StatusCount counts the appointments of one period and status.
type StatusCount struct {
	Period string
	Status domain.Status
	Count  int
}

// ReviewCount aggregates the visible reviews of one period.
type ReviewCount struct {
	Period                                   string
	Reviews                                  int
	BusinessRatingSum, ProfessionalRatingSum int
}

// TopBusinessRow is a business with its appointments (not canceled) and completed ones.
type TopBusinessRow struct {
	BusinessID              uuid.UUID
	Appointments, Completed int
}

// FirstBooking is when a business got its first real booking (task M3).
type FirstBooking struct {
	BusinessID uuid.UUID
	At         time.Time
}

// ActivityRows are what the store returns for a range.
type ActivityRows struct {
	Appointments []StatusCount
	// Task M3: appointments by the day they were booked (not canceled), the first real booking
	// of each business that got it in the range and the businesses that ever got one.
	Booked                 []period.Count
	FirstBookings          []FirstBooking
	BusinessesWithBookings int
	Customers              int // every customer record of every business
	NewCustomers           []period.Count
	Reviews                []ReviewCount
	Top                    []TopBusinessRow
}

// ActivityTx is the persistence of the activity metrics.
type ActivityTx interface {
	ActivityRows(ctx context.Context, r period.Range, top int) (ActivityRows, error)
}

// ActivityFigures are the activity of a period. Appointments excludes the canceled ones (as the
// statistics of a business).
type ActivityFigures struct {
	Appointments, Completed, Canceled, NoShow            int
	NewCustomers, NewReviews, NewUsers, NewProfessionals int
	// Booked: appointments booked in the period (not canceled); FirstBookings: businesses that
	// got their first real booking in it, AverageDaysToFirstBooking after their registration.
	Booked, FirstBookings     int
	AverageDaysToFirstBooking *float64
	firstBookingSeconds       int64
	firstBookingsDated        int
}

func (f *ActivityFigures) addFirstBooking(seconds int64, dated bool) {
	f.FirstBookings++
	if dated {
		f.firstBookingSeconds += seconds
		f.firstBookingsDated++
		f.AverageDaysToFirstBooking = averageDays(f.firstBookingSeconds, f.firstBookingsDated)
	}
}

// TopBusiness is a business with the most appointments.
type TopBusiness struct {
	TopBusinessRow
	Name string
}

// Activity is the result of PlatformActivity.
type Activity struct {
	Range  period.Range
	Totals ActivityFigures
	Series []period.Point[ActivityFigures]
	// Now: customers of every business, accounts and professionals.
	Customers                 int
	Users                     identity.UserCounts // New is in the series
	Professionals, ActivePros int
	AverageBusinessRating     *float64 // of the reviews of the range (nil without any)
	AverageProfessionalRating *float64
	TopBusinesses             []TopBusiness
	// BusinessesWithBookings: businesses that ever got a real booking (task M3).
	BusinessesWithBookings int
}

// PlatformActivity returns the activity of every business in the range grouped by day, week, month
// or year (PLATFORM_ADMIN).
func (s *Service) PlatformActivity(ctx context.Context, p identity.Principal, q period.Query) (Activity, error) {
	if s.d.Admins == nil {
		return Activity{}, ErrNotFound
	}
	if err := s.d.Admins.RequirePlatformAdmin(ctx, p); err != nil {
		return Activity{}, err
	}
	r, err := period.Parse(q)
	if err != nil {
		return Activity{}, err
	}
	var rows ActivityRows
	if err := s.d.Store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		rows, err = tx.ActivityRows(ctx, r, TopBusinessesLimit)
		return err
	}); err != nil {
		return Activity{}, err
	}
	out := Activity{Range: r, Customers: rows.Customers, TopBusinesses: []TopBusiness{}, BusinessesWithBookings: rows.BusinessesWithBookings}
	series := map[string]ActivityFigures{}
	update := func(p string, f func(*ActivityFigures)) {
		v := series[p]
		f(&v)
		series[p] = v
		f(&out.Totals)
	}
	for _, c := range rows.Appointments {
		update(c.Period, func(a *ActivityFigures) {
			switch c.Status {
			case domain.StatusCancelled:
				a.Canceled += c.Count
				return
			case domain.StatusCompleted:
				a.Completed += c.Count
			case domain.StatusNoShow:
				a.NoShow += c.Count
			case domain.StatusPendingConfirmation, domain.StatusConfirmed, domain.StatusInProgress:
			}
			a.Appointments += c.Count
		})
	}
	for _, c := range rows.NewCustomers {
		update(c.Period, func(a *ActivityFigures) { a.NewCustomers += c.Count })
	}
	for _, c := range rows.Booked {
		update(c.Period, func(a *ActivityFigures) { a.Booked += c.Count })
	}
	if len(rows.FirstBookings) > 0 {
		ids := make([]uuid.UUID, 0, len(rows.FirstBookings))
		for _, f := range rows.FirstBookings {
			ids = append(ids, f.BusinessID)
		}
		sums, err := s.d.Businesses.BusinessSummaries(ctx, ids)
		if err != nil {
			return Activity{}, err
		}
		for _, f := range rows.FirstBookings {
			sum, dated := sums[f.BusinessID]
			dated = dated && !sum.CreatedAt.IsZero()
			seconds := int64(f.At.Sub(sum.CreatedAt).Seconds())
			update(r.Label(f.At), func(a *ActivityFigures) { a.addFirstBooking(seconds, dated) })
		}
	}
	var reviews, bizSum, proSum int
	for _, c := range rows.Reviews {
		update(c.Period, func(a *ActivityFigures) { a.NewReviews += c.Reviews })
		reviews, bizSum, proSum = reviews+c.Reviews, bizSum+c.BusinessRatingSum, proSum+c.ProfessionalRatingSum
	}
	out.AverageBusinessRating, out.AverageProfessionalRating = average(bizSum, reviews), average(proSum, reviews)
	if s.d.Users != nil {
		if out.Users, err = s.d.Users.CountUsers(ctx, r); err != nil {
			return Activity{}, err
		}
		for _, c := range out.Users.New {
			update(c.Period, func(a *ActivityFigures) { a.NewUsers += c.Count })
		}
		out.Users.New = nil
	}
	if s.d.ProfessionalCounts != nil {
		pc, err := s.d.ProfessionalCounts.CountProfessionals(ctx, r)
		if err != nil {
			return Activity{}, err
		}
		out.Professionals, out.ActivePros = pc.Total, pc.Active
		for _, c := range pc.New {
			update(c.Period, func(a *ActivityFigures) { a.NewProfessionals += c.Count })
		}
	}
	out.Series = period.Series(r, series)
	if len(rows.Top) > 0 {
		ids := make([]uuid.UUID, 0, len(rows.Top))
		for _, t := range rows.Top {
			ids = append(ids, t.BusinessID)
		}
		sums, err := s.d.Businesses.BusinessSummaries(ctx, ids)
		if err != nil {
			return Activity{}, err
		}
		for _, t := range rows.Top {
			out.TopBusinesses = append(out.TopBusinesses, TopBusiness{TopBusinessRow: t, Name: sums[t.BusinessID].Name})
		}
	}
	return out, nil
}

// averageDays is seconds/n in days with one decimal (nil when n is 0).
func averageDays(seconds int64, n int) *float64 {
	if n == 0 {
		return nil
	}
	v := math.Round(float64(seconds)/86400/float64(n)*10) / 10
	return &v
}

// average is sum/n with one decimal (nil when n is 0).
func average(sum, n int) *float64 {
	if n == 0 {
		return nil
	}
	v := math.Round(float64(sum)*10/float64(n)) / 10
	return &v
}
