package application

// The setup of the businesses (task M3, ADR-0028, decision of the user 2026-11-29): a business
// completes its setup when it has its coordinates and at least one ACTIVE service performed by a
// bookable professional with working hours (catalog Readiness). The worker stamps the moment
// hourly (StampCompletedSetups); it is never removed, even if the business changes later.

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"

	catalog "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/contract"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// setupBatch bounds the businesses checked per step of StampCompletedSetups.
const setupBatch = 200

// SetupPeriodRow are the setups completed in one period and the seconds they took since the
// registration of each business.
type SetupPeriodRow struct {
	Period    string
	Completed int
	Seconds   int64
}

// SetupCohortRow are the businesses registered in one period and how many have completed their
// setup since.
type SetupCohortRow struct {
	Period                string
	Registered, Completed int
}

// SetupTx is the persistence of the setup.
type SetupTx interface {
	// PendingSetups lists, after the id after, up to limit businesses with coordinates whose
	// setup is not stamped, by id.
	PendingSetups(ctx context.Context, after uuid.UUID, limit int) ([]uuid.UUID, error)
	// MarkSetupCompleted stamps the setup of the businesses not stamped yet.
	MarkSetupCompleted(ctx context.Context, ids []uuid.UUID, at time.Time) (int, error)
	// SetupCounts counts every business and those with their setup completed.
	SetupCounts(ctx context.Context) (total, completed int, err error)
	SetupCompletedByPeriod(ctx context.Context, r period.Range) ([]SetupPeriodRow, error)
	SetupCohortsByPeriod(ctx context.Context, r period.Range) ([]SetupCohortRow, error)
}

// SetReadiness plugs the catalog's Readiness (composition root only, before serving; without it
// StampCompletedSetups stamps nothing).
func (s *Service) SetReadiness(r catalog.Readiness) { s.readiness = r }

// StampCompletedSetups stamps the setup of every business that just completed it and returns how
// many (the hourly job of the worker).
func (s *Service) StampCompletedSetups(ctx context.Context) (int, error) {
	if s.readiness == nil {
		return 0, nil
	}
	stamped, after := 0, uuid.Nil
	for {
		var ids []uuid.UUID
		if err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
			ids, err = tx.PendingSetups(ctx, after, setupBatch)
			return err
		}); err != nil {
			return stamped, err
		}
		if len(ids) == 0 {
			return stamped, nil
		}
		after = ids[len(ids)-1]
		ready, err := s.readiness.ReadyAmong(ctx, ids)
		if err != nil {
			return stamped, err
		}
		var done []uuid.UUID
		for _, id := range ids {
			if ready[id] {
				done = append(done, id)
			}
		}
		if len(done) > 0 {
			if err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) error {
				n, err := tx.MarkSetupCompleted(ctx, done, s.clock.Now())
				stamped += n
				return err
			}); err != nil {
				return stamped, err
			}
		}
		if len(ids) < setupBatch {
			return stamped, nil
		}
	}
}

// SetupFigures are the setups of a period: Completed in it (AverageDays after their registration)
// and, of the businesses Registered in it, how many have completed it since.
type SetupFigures struct {
	Completed             int
	Registered            int
	RegisteredCompleted   int
	AverageDaysToComplete *float64
	seconds               int64
}

// CompletedPercent is RegisteredCompleted over Registered (nil without registrations).
func (f SetupFigures) CompletedPercent() *int { return percent(f.RegisteredCompleted, f.Registered) }

func (f *SetupFigures) addCompleted(n int, seconds int64) {
	f.Completed += n
	f.seconds += seconds
	f.AverageDaysToComplete = averageDays(f.seconds, f.Completed)
}

// SetupMetrics is the result of SetupMetrics.
type SetupMetrics struct {
	Range period.Range
	// Now: every existing business, those with the setup completed and the rest.
	Total, Completed, Pending int
	Totals                    SetupFigures
	Series                    []period.Point[SetupFigures]
}

// SetupMetrics returns the setups completed in the range grouped by day, week, month or year
// (PLATFORM_ADMIN). Purged businesses are no longer counted.
func (s *Service) SetupMetrics(ctx context.Context, p identity.Principal, q period.Query) (SetupMetrics, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return SetupMetrics{}, err
	}
	r, err := period.Parse(q)
	if err != nil {
		return SetupMetrics{}, err
	}
	out := SetupMetrics{Range: r}
	var done []SetupPeriodRow
	var cohorts []SetupCohortRow
	if err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		if out.Total, out.Completed, err = tx.SetupCounts(ctx); err != nil {
			return err
		}
		if done, err = tx.SetupCompletedByPeriod(ctx, r); err != nil {
			return err
		}
		cohorts, err = tx.SetupCohortsByPeriod(ctx, r)
		return err
	}); err != nil {
		return SetupMetrics{}, err
	}
	out.Pending = out.Total - out.Completed
	series := map[string]SetupFigures{}
	for _, d := range done {
		v := series[d.Period]
		v.addCompleted(d.Completed, d.Seconds)
		series[d.Period] = v
		out.Totals.addCompleted(d.Completed, d.Seconds)
	}
	for _, c := range cohorts {
		v := series[c.Period]
		v.Registered += c.Registered
		v.RegisteredCompleted += c.Completed
		series[c.Period] = v
		out.Totals.Registered += c.Registered
		out.Totals.RegisteredCompleted += c.Completed
	}
	out.Series = period.Series(r, series)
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

// percent is part over whole rounded to an integer (nil when whole is 0).
func percent(part, whole int) *int {
	if whole <= 0 {
		return nil
	}
	v := int(math.Round(float64(part) * 100 / float64(whole)))
	return &v
}
