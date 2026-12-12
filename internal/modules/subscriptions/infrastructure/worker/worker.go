// Package worker holds the River jobs of the subscriptions module: the hourly expiry of demos
// (ADR-0018), the hourly billing run (renewals, notices and retention, ADR-0025) and the
// notices to the owners.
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

// ExpireTrialsArgs runs the expiry of ended demos. It carries no data.
type ExpireTrialsArgs struct{}

// Kind implements river.JobArgs.
func (ExpireTrialsArgs) Kind() string { return "subscriptions.expire_trials" }

// InsertOpts implements river.JobArgsWithInsertOpts. Unique per hour so that several worker
// instances (or a restart) do not run it twice.
func (ExpireTrialsArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue:       jobs.QueueMaintenance,
		MaxAttempts: 5,
		UniqueOpts:  river.UniqueOpts{ByPeriod: time.Hour},
	}
}

// BillingArgs runs the renewals, the notices and the retention (ADR-0025). It carries no data.
type BillingArgs struct{}

// Kind implements river.JobArgs.
func (BillingArgs) Kind() string { return "subscriptions.billing" }

// InsertOpts implements river.JobArgsWithInsertOpts: unique per hour.
func (BillingArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue:       jobs.QueueMaintenance,
		MaxAttempts: 5,
		UniqueOpts:  river.UniqueOpts{ByPeriod: time.Hour},
	}
}

// ReconcileArgs runs the reconciliation of pending payments with the gateway (ADR-0036). It
// carries no data.
type ReconcileArgs struct{}

// Kind implements river.JobArgs.
func (ReconcileArgs) Kind() string { return "subscriptions.reconcile" }

// InsertOpts implements river.JobArgsWithInsertOpts: unique per ReconcileEvery.
func (ReconcileArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{
		Queue:       jobs.QueueMaintenance,
		MaxAttempts: 3,
		UniqueOpts:  river.UniqueOpts{ByPeriod: ReconcileEvery},
	}
}

// ReconcileEvery is how often the pending payments are looked up at the gateway.
const ReconcileEvery = 15 * time.Minute

// SendNoticeArgs sends a notice of the subscription to the owners of a business; Date is the
// date the notice is about (end of the demo, next charge, deletion).
type SendNoticeArgs struct {
	BusinessID uuid.UUID `json:"businessId"`
	Notice     string    `json:"notice"`
	Date       time.Time `json:"date"`
}

// Kind implements river.JobArgs.
func (SendNoticeArgs) Kind() string { return "subscriptions.notice" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (SendNoticeArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueNotifications, MaxAttempts: 8}
}

// Service is what the jobs run.
type Service interface {
	ExpireDueTrials(ctx context.Context) (int, error)
	RunBilling(ctx context.Context) error
	ReconcilePayments(ctx context.Context) (int, error)
}

// NoticeSender sends a notice by email to the owners of a business.
type NoticeSender interface {
	SendNotice(ctx context.Context, businessID uuid.UUID, kind string, date time.Time) error
}

// ExpireTrialsWorker runs the expiry of demos.
type ExpireTrialsWorker struct {
	river.WorkerDefaults[ExpireTrialsArgs]
	svc    Service
	logger *slog.Logger
}

// Work implements river.Worker.
func (w *ExpireTrialsWorker) Work(ctx context.Context, _ *river.Job[ExpireTrialsArgs]) error {
	n, err := w.svc.ExpireDueTrials(ctx)
	if err != nil {
		return fmt.Errorf("expire trials: %w", err)
	}
	if n > 0 {
		w.logger.InfoContext(ctx, "demos expired", slog.Int("count", n))
	}
	return nil
}

// BillingWorker runs the billing.
type BillingWorker struct {
	river.WorkerDefaults[BillingArgs]
	svc Service
}

// Work implements river.Worker.
func (w *BillingWorker) Work(ctx context.Context, _ *river.Job[BillingArgs]) error {
	if err := w.svc.RunBilling(ctx); err != nil {
		return fmt.Errorf("billing: %w", err)
	}
	return nil
}

// ReconcileWorker looks the pending payments up at the gateway (events that never arrived).
type ReconcileWorker struct {
	river.WorkerDefaults[ReconcileArgs]
	svc    Service
	logger *slog.Logger
}

// Work implements river.Worker.
func (w *ReconcileWorker) Work(ctx context.Context, _ *river.Job[ReconcileArgs]) error {
	n, err := w.svc.ReconcilePayments(ctx)
	if n > 0 {
		w.logger.InfoContext(ctx, "payments reconciled", slog.Int("count", n))
	}
	if err != nil {
		return fmt.Errorf("reconcile payments: %w", err)
	}
	return nil
}

// NoticeWorker sends the notices.
type NoticeWorker struct {
	river.WorkerDefaults[SendNoticeArgs]
	sender NoticeSender
}

// Work implements river.Worker.
func (w *NoticeWorker) Work(ctx context.Context, j *river.Job[SendNoticeArgs]) error {
	if err := w.sender.SendNotice(ctx, j.Args.BusinessID, j.Args.Notice, j.Args.Date); err != nil {
		return fmt.Errorf("subscription notice %s: %w", j.Args.Notice, err)
	}
	return nil
}

// Register adds the workers of the module.
func Register(workers *river.Workers, svc Service, sender NoticeSender, logger *slog.Logger) error {
	if err := river.AddWorkerSafely(workers, &ExpireTrialsWorker{svc: svc, logger: logger}); err != nil {
		return err
	}
	if err := river.AddWorkerSafely(workers, &BillingWorker{svc: svc}); err != nil {
		return err
	}
	if err := river.AddWorkerSafely(workers, &ReconcileWorker{svc: svc, logger: logger}); err != nil {
		return err
	}
	return river.AddWorkerSafely(workers, &NoticeWorker{sender: sender})
}

// PeriodicJobs returns the module's scheduled jobs: demo expiry and billing every hour, also at
// startup, and the reconciliation of payments every ReconcileEvery.
func PeriodicJobs() []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return ExpireTrialsArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return BillingArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(ReconcileEvery),
			func() (river.JobArgs, *river.InsertOpts) { return ReconcileArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true}),
	}
}
