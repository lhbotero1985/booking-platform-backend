package worker

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/riverqueue/river"

	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
)

type fakeService struct {
	n              int
	err            error
	expires        int
	billingCalls   int
	reconcileCalls int
}

func (f *fakeService) ReconcilePayments(context.Context) (int, error) {
	f.reconcileCalls++
	return f.n, f.err
}

func (f *fakeService) ExpireDueTrials(context.Context) (int, error) {
	f.expires++
	return f.n, f.err
}

func (f *fakeService) RunBilling(context.Context) error {
	f.billingCalls++
	return f.err
}

type fakeSender struct {
	got []SendNoticeArgs
	err error
}

func (f *fakeSender) SendNotice(_ context.Context, id uuid.UUID, kind string, date time.Time) error {
	f.got = append(f.got, SendNoticeArgs{BusinessID: id, Notice: kind, Date: date})
	return f.err
}

func TestWorkers(t *testing.T) {
	ctx := context.Background()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	f := &fakeService{n: 3}
	if err := (&ExpireTrialsWorker{svc: f, logger: logger}).Work(ctx, &river.Job[ExpireTrialsArgs]{}); err != nil || f.expires != 1 {
		t.Fatalf("expire: %v, calls %d", err, f.expires)
	}
	if err := (&BillingWorker{svc: f}).Work(ctx, &river.Job[BillingArgs]{}); err != nil || f.billingCalls != 1 {
		t.Fatalf("billing: %v, calls %d", err, f.billingCalls)
	}
	if err := (&ReconcileWorker{svc: f, logger: logger}).Work(ctx, &river.Job[ReconcileArgs]{}); err != nil || f.reconcileCalls != 1 {
		t.Fatalf("reconcile: %v, calls %d", err, f.reconcileCalls)
	}
	f.err = errors.New("db down")
	if err := (&ReconcileWorker{svc: f, logger: logger}).Work(ctx, &river.Job[ReconcileArgs]{}); !errors.Is(err, f.err) {
		t.Errorf("reconcile error not propagated: %v", err)
	}
	if err := (&ExpireTrialsWorker{svc: f, logger: logger}).Work(ctx, &river.Job[ExpireTrialsArgs]{}); !errors.Is(err, f.err) {
		t.Errorf("error not propagated (River must retry): %v", err)
	}
	if err := (&BillingWorker{svc: f}).Work(ctx, &river.Job[BillingArgs]{}); !errors.Is(err, f.err) {
		t.Errorf("billing error not propagated: %v", err)
	}
	s := &fakeSender{}
	args := SendNoticeArgs{BusinessID: uuid.Must(uuid.NewV7()), Notice: "EXPIRED", Date: time.Now()}
	if err := (&NoticeWorker{sender: s}).Work(ctx, &river.Job[SendNoticeArgs]{Args: args}); err != nil || len(s.got) != 1 || s.got[0] != args {
		t.Fatalf("notice: %v %+v", err, s.got)
	}
	s.err = errors.New("smtp down")
	if err := (&NoticeWorker{sender: s}).Work(ctx, &river.Job[SendNoticeArgs]{Args: args}); !errors.Is(err, s.err) {
		t.Errorf("notice error not propagated: %v", err)
	}

	for kind, opts := range map[string]river.InsertOpts{
		ExpireTrialsArgs{}.Kind(): ExpireTrialsArgs{}.InsertOpts(),
		BillingArgs{}.Kind():      BillingArgs{}.InsertOpts(),
	} {
		if opts.Queue != jobs.QueueMaintenance || opts.UniqueOpts.ByPeriod != time.Hour {
			t.Errorf("%s opts = %+v", kind, opts)
		}
	}
	if (SendNoticeArgs{}).Kind() != "subscriptions.notice" || (SendNoticeArgs{}).InsertOpts().Queue != jobs.QueueNotifications {
		t.Error("notice args")
	}
	if len(PeriodicJobs()) != 3 {
		t.Error("the hourly expiry and billing and the reconciliation must be scheduled")
	}
	if o := (ReconcileArgs{}).InsertOpts(); (ReconcileArgs{}).Kind() != "subscriptions.reconcile" || o.Queue != jobs.QueueMaintenance || o.UniqueOpts.ByPeriod != ReconcileEvery {
		t.Errorf("reconcile opts = %+v", o)
	}
	workers := river.NewWorkers()
	if err := Register(workers, f, s, logger); err != nil {
		t.Fatal(err)
	}
	if err := Register(workers, f, s, logger); err == nil {
		t.Error("registering twice must fail")
	}
}
