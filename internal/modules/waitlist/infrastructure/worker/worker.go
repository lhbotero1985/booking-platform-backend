// Package worker holds the River jobs of the waitlist (ADR-0044): the search of the free times of
// a business (LE-2) and the hourly expiry and retention of the entries (D9).
package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
)

// MatchArgs searches the free times of a business for the customers waiting. A run queued by a
// change of an appointment is not unique (it must see that change); the next wave's run (Rerun)
// is unique per business and minute, so parallel runs do not multiply it.
type MatchArgs struct {
	BusinessID uuid.UUID `json:"business_id"`
	Rerun      bool      `json:"rerun,omitempty"`
	At         time.Time `json:"at,omitzero"`
}

// Kind implements river.JobArgs.
func (MatchArgs) Kind() string { return "waitlist.match" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (a MatchArgs) InsertOpts() river.InsertOpts {
	o := river.InsertOpts{Queue: jobs.QueueDefault, MaxAttempts: 5}
	if a.Rerun {
		o.UniqueOpts = river.UniqueOpts{ByArgs: true}
	}
	return o
}

// ExpireArgs closes the entries whose window ended and deletes the old ones. No data.
type ExpireArgs struct{}

// Kind implements river.JobArgs.
func (ExpireArgs) Kind() string { return "waitlist.expire" }

// expireEvery is how often entries expire.
const expireEvery = time.Hour

// InsertOpts implements river.JobArgsWithInsertOpts: unique per period.
func (ExpireArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueMaintenance, MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByPeriod: expireEvery}}
}

// Service is what the jobs run.
type Service interface {
	Match(ctx context.Context, businessID uuid.UUID) (int, error)
	Expire(ctx context.Context) (int, int, error)
}

// MatchWorker runs the search of a business.
type MatchWorker struct {
	river.WorkerDefaults[MatchArgs]
	svc    Service
	logger *slog.Logger
}

// Work implements river.Worker.
func (w *MatchWorker) Work(ctx context.Context, job *river.Job[MatchArgs]) error {
	n, err := w.svc.Match(ctx, job.Args.BusinessID)
	if n > 0 {
		w.logger.InfoContext(ctx, "waitlist offers made", slog.String("business_id", job.Args.BusinessID.String()), slog.Int("count", n))
	}
	if err != nil {
		return fmt.Errorf("waitlist match: %w", err)
	}
	return nil
}

// ExpireWorker runs the expiry and retention.
type ExpireWorker struct {
	river.WorkerDefaults[ExpireArgs]
	svc    Service
	logger *slog.Logger
}

// Work implements river.Worker.
func (w *ExpireWorker) Work(ctx context.Context, _ *river.Job[ExpireArgs]) error {
	expired, purged, err := w.svc.Expire(ctx)
	if expired > 0 || purged > 0 {
		w.logger.InfoContext(ctx, "waitlist entries expired", slog.Int("expired", expired), slog.Int("deleted", purged))
	}
	if err != nil {
		return fmt.Errorf("waitlist expire: %w", err)
	}
	return nil
}

// Register adds the workers of the module.
func Register(workers *river.Workers, svc Service, logger *slog.Logger) error {
	if err := river.AddWorkerSafely(workers, &MatchWorker{svc: svc, logger: logger}); err != nil {
		return err
	}
	return river.AddWorkerSafely(workers, &ExpireWorker{svc: svc, logger: logger})
}

// PeriodicJobs returns the module's scheduled jobs.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(expireEvery),
			func() (river.JobArgs, *river.InsertOpts) { return ExpireArgs{}, nil }, nil),
	}
}
