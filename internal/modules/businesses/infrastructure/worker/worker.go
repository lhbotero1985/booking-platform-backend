// Package worker holds the River jobs of the businesses module: the hourly stamp of the
// businesses that completed their setup (task M3, ADR-0028).
package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
)

// StampSetupsArgs stamps the completed setups. It carries no data.
type StampSetupsArgs struct{}

// Kind implements river.JobArgs.
func (StampSetupsArgs) Kind() string { return "businesses.stamp_setups" }

// InsertOpts implements river.JobArgsWithInsertOpts: unique per hour, so several worker
// instances (or a restart) do not run it twice.
func (StampSetupsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue:       jobs.QueueMaintenance,
		MaxAttempts: 5,
		UniqueOpts:  river.UniqueOpts{ByPeriod: time.Hour},
	}
}

// Service is what the job runs.
type Service interface {
	StampCompletedSetups(ctx context.Context) (int, error)
}

// StampSetupsWorker runs the stamp.
type StampSetupsWorker struct {
	river.WorkerDefaults[StampSetupsArgs]
	svc    Service
	logger *slog.Logger
}

// Work implements river.Worker.
func (w *StampSetupsWorker) Work(ctx context.Context, _ *river.Job[StampSetupsArgs]) error {
	n, err := w.svc.StampCompletedSetups(ctx)
	if err != nil {
		return fmt.Errorf("stamp setups: %w", err)
	}
	if n > 0 {
		w.logger.InfoContext(ctx, "business setups completed", slog.Int("count", n))
	}
	return nil
}

// Register adds the workers of the module.
func Register(workers *river.Workers, svc Service, logger *slog.Logger) error {
	return river.AddWorkerSafely(workers, &StampSetupsWorker{svc: svc, logger: logger})
}

// PeriodicJobs returns the module's scheduled jobs: the stamp every hour, also at startup.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return StampSetupsArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true}),
	}
}
