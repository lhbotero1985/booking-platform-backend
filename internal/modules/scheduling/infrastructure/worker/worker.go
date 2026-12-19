// Package worker holds the River jobs of the scheduling module: the daily notice of the
// appointments left open (FID-2, ADR-0043, P80).
package worker

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/riverqueue/river"

	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
)

// digestEvery is how often the job looks for businesses where it is 20:00: twice an hour, so a
// late run never skips that hour (each notice is sent once: staff_digests).
const digestEvery = 30 * time.Minute

// StaffDigestsArgs sends the daily notices due now. It carries no data.
type StaffDigestsArgs struct{}

// Kind implements river.JobArgs.
func (StaffDigestsArgs) Kind() string { return "scheduling.staff_digests" }

// InsertOpts implements river.JobArgsWithInsertOpts: unique per period, so several worker
// instances (or a restart) do not run it twice.
func (StaffDigestsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue:       jobs.QueueMaintenance,
		MaxAttempts: 3,
		UniqueOpts:  river.UniqueOpts{ByPeriod: digestEvery},
	}
}

// Service is what the job runs.
type Service interface {
	SendStaffDigests(ctx context.Context) (int, error)
}

// StaffDigestsWorker runs the notices.
type StaffDigestsWorker struct {
	river.WorkerDefaults[StaffDigestsArgs]
	svc    Service
	logger *slog.Logger
}

// Work implements river.Worker.
func (w *StaffDigestsWorker) Work(ctx context.Context, _ *river.Job[StaffDigestsArgs]) error {
	n, err := w.svc.SendStaffDigests(ctx)
	if n > 0 {
		w.logger.InfoContext(ctx, "open appointments notices sent", slog.Int("count", n))
	}
	if err != nil {
		return fmt.Errorf("staff digests: %w", err)
	}
	return nil
}

// Register adds the workers of the module.
func Register(workers *river.Workers, svc Service, logger *slog.Logger) error {
	return river.AddWorkerSafely(workers, &StaffDigestsWorker{svc: svc, logger: logger})
}

// PeriodicJobs returns the module's scheduled jobs.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(digestEvery),
			func() (river.JobArgs, *river.InsertOpts) { return StaffDigestsArgs{}, nil }, nil),
	}
}
