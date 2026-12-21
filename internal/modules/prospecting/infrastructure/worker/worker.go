// Package worker holds the River jobs of prospecting (ADR-0045): the hourly tick that starts the
// weekly sweep and the sweep itself.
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

// SweepArgs runs one sweep (its row is created by whoever enqueues it).
type SweepArgs struct {
	SweepID uuid.UUID `json:"sweep_id"`
}

// Kind implements river.JobArgs.
func (SweepArgs) Kind() string { return "prospecting.sweep" }

// InsertOpts implements river.JobArgsWithInsertOpts: a failed sweep is not retried (its row is
// FAILED; the next one continues with the pending places).
func (SweepArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueMaintenance, MaxAttempts: 1}
}

// TickArgs checks every hour whether the weekly sweep is due. No data.
type TickArgs struct{}

// Kind implements river.JobArgs.
func (TickArgs) Kind() string { return "prospecting.tick" }

const tickEvery = time.Hour

// InsertOpts implements river.JobArgsWithInsertOpts: unique per period.
func (TickArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueMaintenance, MaxAttempts: 3, UniqueOpts: river.UniqueOpts{ByPeriod: tickEvery}}
}

// Service is what the jobs run.
type Service interface {
	Tick(ctx context.Context) (bool, error)
	RunSweep(ctx context.Context, id uuid.UUID) error
}

// SweepWorker runs a sweep.
type SweepWorker struct {
	river.WorkerDefaults[SweepArgs]
	svc     Service
	logger  *slog.Logger
	timeout time.Duration
}

// Timeout implements river.Worker: a sweep makes hundreds of calls to Google.
func (w *SweepWorker) Timeout(*river.Job[SweepArgs]) time.Duration { return w.timeout }

// Work implements river.Worker.
func (w *SweepWorker) Work(ctx context.Context, job *river.Job[SweepArgs]) error {
	if err := w.svc.RunSweep(ctx, job.Args.SweepID); err != nil {
		return fmt.Errorf("prospecting sweep: %w", err)
	}
	w.logger.InfoContext(ctx, "prospecting sweep finished", slog.String("sweep_id", job.Args.SweepID.String()))
	return nil
}

// TickWorker starts the weekly sweep.
type TickWorker struct {
	river.WorkerDefaults[TickArgs]
	svc    Service
	logger *slog.Logger
}

// Work implements river.Worker.
func (w *TickWorker) Work(ctx context.Context, _ *river.Job[TickArgs]) error {
	started, err := w.svc.Tick(ctx)
	if started {
		w.logger.InfoContext(ctx, "prospecting weekly sweep started")
	}
	if err != nil {
		return fmt.Errorf("prospecting tick: %w", err)
	}
	return nil
}

// Register adds the workers of the module; timeout caps a sweep.
func Register(workers *river.Workers, svc Service, logger *slog.Logger, timeout time.Duration) error {
	if err := river.AddWorkerSafely(workers, &SweepWorker{svc: svc, logger: logger, timeout: timeout}); err != nil {
		return err
	}
	return river.AddWorkerSafely(workers, &TickWorker{svc: svc, logger: logger})
}

// PeriodicJobs returns the module's scheduled jobs.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(tickEvery),
			func() (river.JobArgs, *river.InsertOpts) { return TickArgs{}, nil }, nil),
	}
}
