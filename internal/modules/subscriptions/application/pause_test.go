package application_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
)

// paused is a fake application.Pauses: the businesses their owner paused.
type paused map[uuid.UUID]bool

func (p paused) Inactive(_ context.Context, id uuid.UUID) (bool, error) { return p[id], nil }

// TestPausedBusinessNotRenewed (ADR-0029, T1): the plan of a business its owner paused ends at
// the end of its paid period, without a charge, and the owners are told; a PAST_DUE one expires
// on the next try. Without the pause the card is charged as usual.
func TestPausedBusinessNotRenewed(t *testing.T) {
	ctx := context.Background()
	var charged []application.ChargeRequest
	e := paid(t, nil, &charged)
	e.svc.SetPauses(paused{e.biz: true})
	sub, _ := e.st.Get(e.biz)
	end := *sub.PeriodEnd
	if err := e.svc.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if sub, _ := e.st.Get(e.biz); sub.Status != domain.StatusActive {
		t.Fatalf("before the end of the period: %s", sub.Status)
	}
	e.clk.Set(end.Add(time.Minute))
	if err := e.svc.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	sub, _ = e.st.Get(e.biz)
	if len(charged) != 0 || sub.Status != domain.StatusExpired || sub.ExpiredAt == nil || !sub.ExpiredAt.Equal(end) {
		t.Fatalf("paused at the end of the period: %d charges, %+v", len(charged), sub)
	}
	if n := notices(e, application.NoticeExpired); len(n) != 1 {
		t.Errorf("expired notices = %d", len(n))
	}

	// Not paused: charged as usual.
	var charged2 []application.ChargeRequest
	e2 := paid(t, nil, &charged2)
	e2.svc.SetPauses(paused{})
	sub2, _ := e2.st.Get(e2.biz)
	e2.clk.Set(sub2.PeriodEnd.Add(time.Minute))
	if err := e2.svc.RunBilling(ctx); err != nil || len(charged2) != 1 {
		t.Fatalf("not paused: %v %d charges", err, len(charged2))
	}
}

// TestEndPaused: the domain rule.
func TestEndPaused(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	end := now.Add(-time.Hour)
	active := domain.Subscription{Status: domain.StatusActive, PeriodEnd: &end}
	if !active.EndPaused(now) || active.Status != domain.StatusExpired || !active.ExpiredAt.Equal(end) {
		t.Errorf("active, period over: %+v", active)
	}
	later := now.Add(time.Hour)
	running := domain.Subscription{Status: domain.StatusActive, PeriodEnd: &later}
	if running.EndPaused(now) || running.Status != domain.StatusActive {
		t.Errorf("period running: %+v", running)
	}
	pastDue := domain.Subscription{Status: domain.StatusPastDue, PeriodEnd: &end}
	if !pastDue.EndPaused(now) || !pastDue.ExpiredAt.Equal(now) {
		t.Errorf("past due: %+v", pastDue)
	}
	trial := domain.Subscription{Status: domain.StatusTrialing}
	if trial.EndPaused(now) {
		t.Error("a demo is not ended by the pause (it runs out by itself)")
	}
}
