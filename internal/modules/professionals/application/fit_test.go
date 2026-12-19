package application_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/application"
)

// A business that went down to Booka Gratis keeps the owner's profile (even if it is the
// newest); the rest become inactive and are audited (phase PG, PG-B3). Without the owner's
// profile the oldest stays; repeating it changes nothing.
func TestFitProfessionals(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	var ids []uuid.UUID
	for _, email := range []string{"barbero@example.com", "otro@example.com", "ana@example.com"} {
		p, err := e.svc.Create(ctx, e.owner, e.biz, application.CreateInput{Email: email, DisplayName: email})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, p.ID)
	}
	n, err := e.svc.FitProfessionals(ctx, e.biz, e.users["ana@example.com"], 1)
	if err != nil || n != 2 {
		t.Fatalf("fit = %d, %v; want 2", n, err)
	}
	for i, want := range []string{"INACTIVE", "INACTIVE", "ACTIVE"} {
		p, err := e.svc.Get(ctx, e.owner, e.biz, ids[i])
		if err != nil || string(p.Status) != want {
			t.Errorf("profile %d: %s, %v; want %s", i, p.Status, err, want)
		}
	}
	deactivated := 0
	for _, a := range e.store.AuditActions() {
		if a == application.AuditProfessionalDeactivatedByPlan {
			deactivated++
		}
	}
	if deactivated != 2 {
		t.Errorf("audited %d deactivations, want 2", deactivated)
	}
	if n, err := e.svc.FitProfessionals(ctx, e.biz, e.users["ana@example.com"], 1); err != nil || n != 0 {
		t.Errorf("repeated fit = %d, %v", n, err)
	}

	// Another business without the owner's profile: the oldest stays.
	f := newEnv(t)
	var first uuid.UUID
	for i, email := range []string{"barbero@example.com", "otro@example.com"} {
		p, err := f.svc.Create(ctx, f.owner, f.biz, application.CreateInput{Email: email, DisplayName: email})
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = p.ID
		}
	}
	if n, err := f.svc.FitProfessionals(ctx, f.biz, uuid.Nil, 1); err != nil || n != 1 {
		t.Fatalf("fit without owner = %d, %v", n, err)
	}
	if p, _ := f.svc.Get(ctx, f.owner, f.biz, first); string(p.Status) != "ACTIVE" {
		t.Errorf("oldest = %s, want ACTIVE", p.Status)
	}
}
