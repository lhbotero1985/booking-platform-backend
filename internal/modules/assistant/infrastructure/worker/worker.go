// Package worker holds the River jobs of the WhatsApp assistant (ADR-0039): a turn per inbound
// message (the turns of one conversation take its row lock, so they run in order), the sending of
// a conversation's replies, and the periodic check of the numbers and the retention.
package worker

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
)

// ProcessArgs answers the received messages of a conversation. One job per inbound message
// (unique by its id): the first one answers them all, the rest find nothing to do.
type ProcessArgs struct {
	BusinessID     uuid.UUID `json:"business_id"`
	ConversationID uuid.UUID `json:"conversation_id"`
	MessageID      uuid.UUID `json:"message_id"`
}

// Kind implements river.JobArgs.
func (ProcessArgs) Kind() string { return "assistant.process" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (ProcessArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueAssistant, MaxAttempts: 5, UniqueOpts: river.UniqueOpts{ByArgs: true}}
}

// SendArgs sends the pending replies of a conversation, in order.
type SendArgs struct {
	BusinessID     uuid.UUID `json:"business_id"`
	ConversationID uuid.UUID `json:"conversation_id"`
}

// Kind implements river.JobArgs.
func (SendArgs) Kind() string { return "assistant.send" }

// InsertOpts implements river.JobArgsWithInsertOpts: a few retries (a reply that arrives an hour
// late is useless).
func (SendArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueAssistant, MaxAttempts: 5}
}

// NotifyArgs emails the team that a customer of a conversation waits for a person (BOT4).
type NotifyArgs struct {
	BusinessID     uuid.UUID `json:"business_id"`
	ConversationID uuid.UUID `json:"conversation_id"`
}

// Kind implements river.JobArgs.
func (NotifyArgs) Kind() string { return "assistant.notify_handoff" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (NotifyArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueAssistant, MaxAttempts: 5}
}

// MonitorArgs checks the linked numbers.
type MonitorArgs struct{}

// Kind implements river.JobArgs.
func (MonitorArgs) Kind() string { return "assistant.monitor" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (MonitorArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueMaintenance, MaxAttempts: 1}
}

// RetentionArgs closes idle conversations and deletes old messages.
type RetentionArgs struct{}

// Kind implements river.JobArgs.
func (RetentionArgs) Kind() string { return "assistant.retention" }

// InsertOpts implements river.JobArgsWithInsertOpts.
func (RetentionArgs) InsertOpts() river.InsertOpts {
	return river.InsertOpts{Queue: jobs.QueueMaintenance, MaxAttempts: 3}
}

// Service is what the jobs run.
type Service interface {
	ProcessConversation(ctx context.Context, businessID, conversationID uuid.UUID) error
	SendPending(ctx context.Context, businessID, conversationID uuid.UUID) error
	NotifyHandoff(ctx context.Context, businessID, conversationID uuid.UUID) error
	MonitorChannels(ctx context.Context) error
	Retention(ctx context.Context) error
}

type processWorker struct {
	river.WorkerDefaults[ProcessArgs]
	svc Service
}

// busyRetry is how long a turn waits while the model answers an earlier one (BOT2).
const busyRetry = 3 * time.Second

func (w *processWorker) Work(ctx context.Context, job *river.Job[ProcessArgs]) error {
	err := w.svc.ProcessConversation(ctx, job.Args.BusinessID, job.Args.ConversationID)
	if errors.Is(err, application.ErrBusy) {
		return river.JobSnooze(busyRetry)
	}
	return err
}

// Timeout covers a turn with the model (its own limit is 60 s) and both transactions.
func (w *processWorker) Timeout(*river.Job[ProcessArgs]) time.Duration { return 2 * time.Minute }

type sendWorker struct {
	river.WorkerDefaults[SendArgs]
	svc Service
}

func (w *sendWorker) Work(ctx context.Context, job *river.Job[SendArgs]) error {
	return w.svc.SendPending(ctx, job.Args.BusinessID, job.Args.ConversationID)
}

func (w *sendWorker) Timeout(*river.Job[SendArgs]) time.Duration { return time.Minute }

type notifyWorker struct {
	river.WorkerDefaults[NotifyArgs]
	svc Service
}

func (w *notifyWorker) Work(ctx context.Context, job *river.Job[NotifyArgs]) error {
	return w.svc.NotifyHandoff(ctx, job.Args.BusinessID, job.Args.ConversationID)
}

func (w *notifyWorker) Timeout(*river.Job[NotifyArgs]) time.Duration { return time.Minute }

type monitorWorker struct {
	river.WorkerDefaults[MonitorArgs]
	svc Service
}

func (w *monitorWorker) Work(ctx context.Context, _ *river.Job[MonitorArgs]) error {
	return w.svc.MonitorChannels(ctx)
}

func (w *monitorWorker) Timeout(*river.Job[MonitorArgs]) time.Duration { return 5 * time.Minute }

type retentionWorker struct {
	river.WorkerDefaults[RetentionArgs]
	svc Service
}

func (w *retentionWorker) Work(ctx context.Context, _ *river.Job[RetentionArgs]) error {
	return w.svc.Retention(ctx)
}

// Register adds the workers of the module.
func Register(workers *river.Workers, svc Service) error {
	for _, add := range []func() error{
		func() error { return river.AddWorkerSafely(workers, &processWorker{svc: svc}) },
		func() error { return river.AddWorkerSafely(workers, &sendWorker{svc: svc}) },
		func() error { return river.AddWorkerSafely(workers, &notifyWorker{svc: svc}) },
		func() error { return river.AddWorkerSafely(workers, &monitorWorker{svc: svc}) },
		func() error { return river.AddWorkerSafely(workers, &retentionWorker{svc: svc}) },
	} {
		if err := add(); err != nil {
			return fmt.Errorf("assistant worker: %w", err)
		}
	}
	return nil
}

// PeriodicJobs are the module's scheduled jobs: the check of the numbers every 15 minutes and
// the retention every hour, both also at start.
func PeriodicJobs(monitorEvery time.Duration) []*river.PeriodicJob {
	return []*river.PeriodicJob{
		river.NewPeriodicJob(river.PeriodicInterval(monitorEvery),
			func() (river.JobArgs, *river.InsertOpts) { return MonitorArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true}),
		river.NewPeriodicJob(river.PeriodicInterval(time.Hour),
			func() (river.JobArgs, *river.InsertOpts) { return RetentionArgs{}, nil },
			&river.PeriodicJobOpts{RunOnStart: true}),
	}
}
