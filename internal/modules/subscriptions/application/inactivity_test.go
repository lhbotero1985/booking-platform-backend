package application_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
)

// Inactivity of Booka Gratis (phase PG, PG-B6): 6 months without a member entering bring one
// notice with the archive date; 12 months (30 days after the notice at least) archive the business
// (not entitled); a member entering brings it back. Paid plans are never touched.
func TestInactivityOfFreePlan(t *testing.T) {
	ctx := context.Background()
	svc, st, clk := newService()
	now := clk.Now()
	idle := now.AddDate(0, -6, 0).Add(-time.Hour)
	free, payer := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	old := now.AddDate(-2, 0, 0)
	st.Set(domain.Subscription{BusinessID: free, Status: domain.StatusActive, PlanKey: domain.FreePlanKey, LastMemberAccessAt: &idle, CreatedAt: old, UpdatedAt: old})
	end := now.AddDate(0, 1, 0)
	st.Set(domain.Subscription{BusinessID: payer, Status: domain.StatusActive, PlanKey: "pro", Period: domain.PeriodMonthly, PeriodEnd: &end, LastMemberAccessAt: &old, CreatedAt: old, UpdatedAt: old})
	sent := func(kind string) []application.Notice {
		var out []application.Notice
		for _, n := range st.Notices {
			if n.Kind == kind {
				out = append(out, n)
			}
		}
		return out
	}

	for range 2 { // repeated runs notice once
		if err := svc.RunBilling(ctx); err != nil {
			t.Fatal(err)
		}
	}
	n := sent(application.NoticeInactive)
	if len(n) != 1 || n[0].BusinessID != free || !n[0].Date.Equal(idle.AddDate(1, 0, 0)) {
		t.Fatalf("inactivity notices = %+v", n)
	}
	if ok, _ := svc.Entitled(ctx, free); !ok {
		t.Error("a noticed business stays visible")
	}

	// 11 months without access: not yet. 12: archived, not entitled.
	clk.Set(idle.AddDate(0, 11, 0))
	_ = svc.RunBilling(ctx)
	if s, _ := st.Get(free); s.ArchivedAt != nil {
		t.Fatal("archived before 12 months")
	}
	clk.Set(idle.AddDate(1, 0, 0).Add(time.Hour))
	if err := svc.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if ok, _ := svc.Entitled(ctx, free); ok {
		t.Error("an archived business is not entitled")
	}
	if s, _ := st.Get(payer); s.InactivityNoticeAt != nil || s.ArchivedAt != nil {
		t.Errorf("a paid plan is never touched: %+v", s)
	}

	// A member enters: back, the count starts again, audited.
	at := clk.Now()
	if err := svc.MembersAccessed(ctx, []uuid.UUID{free, payer, uuid.Must(uuid.NewV7())}, at); err != nil {
		t.Fatal(err)
	}
	s, _ := st.Get(free)
	if s.ArchivedAt != nil || s.InactivityNoticeAt != nil || !s.LastMemberAccessAt.Equal(at) {
		t.Errorf("after the access: %+v", s)
	}
	if ok, _ := svc.Entitled(ctx, free); !ok {
		t.Error("the business is visible again")
	}
	acts := st.AuditActions()
	for _, want := range []string{application.AuditInactivityNotice, application.AuditArchived, application.AuditUnarchived} {
		if !slices.Contains(acts, want) {
			t.Errorf("audit %v lacks %s", acts, want)
		}
	}
	// Within the hour a new access writes nothing.
	if err := svc.MembersAccessed(ctx, []uuid.UUID{free}, at.Add(30*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if s, _ := st.Get(free); !s.LastMemberAccessAt.Equal(at) {
		t.Errorf("rewritten within the hour: %v", s.LastMemberAccessAt)
	}
}

// The archive date of the notice is 12 months after the last access, and never less than 30 days
// after the notice.
func TestArchiveDate(t *testing.T) {
	last := time.Date(2026, 1, 10, 12, 0, 0, 0, time.UTC)
	if got := domain.ArchiveDate(last, last.AddDate(0, 6, 0)); !got.Equal(last.AddDate(1, 0, 0)) {
		t.Errorf("archive date = %v", got)
	}
	late := last.AddDate(0, 11, 20)
	if got := domain.ArchiveDate(last, late); !got.Equal(late.Add(domain.ArchiveNoticeLead)) {
		t.Errorf("late notice archive date = %v", got)
	}
}
