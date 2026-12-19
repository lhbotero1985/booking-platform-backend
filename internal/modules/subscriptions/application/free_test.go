package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
)

// fitCall is one call to the professionals PlanFitter.
type fitCall struct {
	biz, owner uuid.UUID
	keep       int
}

type fitter struct {
	calls []fitCall
	err   error
}

func (f *fitter) FitProfessionals(_ context.Context, businessID, ownerID uuid.UUID, keep int) (int, error) {
	f.calls = append(f.calls, fitCall{businessID, ownerID, keep})
	return 0, f.err
}

// An ended demo goes down to Booka Gratis and its professionals are fitted to the free plan
// (1, the owner's profile first) in the same transaction; a fitter error keeps the demo as it
// was (phase PG, PG-B3).
func TestEndedDemoFitsProfessionals(t *testing.T) {
	ctx := context.Background()
	svc, st, clk := newService()
	f := &fitter{err: errors.New("boom")}
	svc.SetPlanFitter(f)
	biz, owner := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := svc.StartSubscription(ctx, biz, owner); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("a demo fits nothing: %+v", f.calls)
	}
	clk.Advance(8 * 24 * time.Hour)
	if _, err := svc.ExpireDueTrials(ctx); err == nil {
		t.Fatal("a fitter error must fail the expiry")
	}
	if s, _ := st.Get(biz); s.OnFree() {
		t.Error("the failed expiry must not leave the business on Booka Gratis")
	}
	f.err, f.calls = nil, nil
	if n, err := svc.ExpireDueTrials(ctx); n != 1 || err != nil {
		t.Fatalf("expire: %d %v", n, err)
	}
	if len(f.calls) != 1 || f.calls[0] != (fitCall{biz, owner, 1}) {
		t.Errorf("fit calls = %+v", f.calls)
	}
	if s, _ := st.Get(biz); !s.OnFree() {
		t.Errorf("after the demo: %+v", s)
	}
}

// The one-off command (PG-B3): a dry run counts the legacy EXPIRED and PENDING_PAYMENT businesses
// and changes nothing; --apply moves them to Booka Gratis (audited, professionals fitted) and
// leaves the rest alone; repeating it finds nothing.
func TestConvertLegacyToFree(t *testing.T) {
	ctx := context.Background()
	svc, st, clk := newService()
	f := &fitter{}
	svc.SetPlanFitter(f)
	now := clk.Now()
	expired, pending, paid := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	owner := uuid.Must(uuid.NewV7())
	st.Set(domain.Subscription{BusinessID: expired, Status: domain.StatusExpired, ExpiredAt: &now, OwnerID: &owner, CreatedAt: now, UpdatedAt: now})
	st.Set(domain.Subscription{BusinessID: pending, Status: domain.StatusPendingPayment, CreatedAt: now, UpdatedAt: now})
	st.Set(domain.Subscription{BusinessID: paid, Status: domain.StatusActive, PlanKey: "pro", CreatedAt: now, UpdatedAt: now})

	if n, err := svc.ConvertLegacyToFree(ctx, false); n != 2 || err != nil {
		t.Fatalf("dry run: %d %v", n, err)
	}
	if s, _ := st.Get(expired); s.Status != domain.StatusExpired || len(f.calls) != 0 || len(st.AuditActions()) != 0 {
		t.Fatalf("a dry run changes nothing: %+v %+v", s, f.calls)
	}
	if n, err := svc.ConvertLegacyToFree(ctx, true); n != 2 || err != nil {
		t.Fatalf("apply: %d %v", n, err)
	}
	for _, id := range []uuid.UUID{expired, pending} {
		if s, _ := st.Get(id); !s.OnFree() || s.ExpiredAt != nil {
			t.Errorf("%s: %+v", id, s)
		}
	}
	if s, _ := st.Get(paid); s.PlanKey != "pro" {
		t.Errorf("a paid plan is untouched: %+v", s)
	}
	if len(f.calls) != 2 || st.AuditActions()[0] != application.AuditConvertedToFree {
		t.Errorf("fit %+v, audit %v", f.calls, st.AuditActions())
	}
	if n, err := svc.ConvertLegacyToFree(ctx, true); n != 0 || err != nil {
		t.Errorf("repeated: %d %v", n, err)
	}
}
