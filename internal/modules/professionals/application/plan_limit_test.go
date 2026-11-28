package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/application"
	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
)

// fixedLimit is a plan limit; Locked counts the calls (each one locks the subscription).
type fixedLimit struct {
	limit  subscriptions.Limit
	err    error
	Locked int
}

func (f *fixedLimit) LockProfessionalLimit(context.Context, uuid.UUID) (subscriptions.Limit, error) {
	f.Locked++
	return f.limit, f.err
}

// The plan bounds the ACTIVE professionals (ADR-0023): a creation or a reactivation beyond it
// is refused; inactive profiles do not count; deactivating never checks the plan.
func TestPlanLimit(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	limit := &fixedLimit{limit: subscriptions.Limit{Max: 1}}
	e.svc.SetPlanLimits(limit)

	first, err := e.svc.Create(ctx, e.owner, e.biz, application.CreateInput{Email: "barbero@example.com", DisplayName: "Barbero"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = e.svc.Create(ctx, e.owner, e.biz, application.CreateInput{Email: "otro@example.com", DisplayName: "Otro"})
	var pl *application.PlanLimitError
	if !errors.As(err, &pl) || pl.Max != 1 {
		t.Fatalf("second professional with a limit of 1: %v", err)
	}
	if n, _ := e.svc.ActiveProfessionals(ctx, e.biz); n != 1 {
		t.Fatalf("active professionals = %d, want 1 (nothing persisted)", n)
	}

	// Deactivate the first: no plan check; then the other one fits.
	before := limit.Locked
	if _, err := e.svc.Update(ctx, e.owner, e.biz, first.ID, application.UpdateInput{Status: ptr("INACTIVE")}); err != nil {
		t.Fatal(err)
	}
	if limit.Locked != before {
		t.Error("deactivating must not check the plan")
	}
	if _, err := e.svc.Create(ctx, e.owner, e.biz, application.CreateInput{Email: "otro@example.com", DisplayName: "Otro"}); err != nil {
		t.Fatalf("a professional fits after deactivating one: %v", err)
	}
	// Reactivating the first goes beyond the plan; renaming it does not check the plan.
	if _, err := e.svc.Update(ctx, e.owner, e.biz, first.ID, application.UpdateInput{Status: ptr("ACTIVE")}); !errors.As(err, &pl) {
		t.Fatalf("reactivation beyond the plan: %v", err)
	}
	if _, err := e.svc.Update(ctx, e.owner, e.biz, first.ID, application.UpdateInput{DisplayName: ptr("Barbero 2")}); err != nil {
		t.Fatalf("rename of an inactive profile: %v", err)
	}
	// Unlimited plan: it fits; the subscriptions error is returned as it is.
	limit.limit = subscriptions.Limit{Unlimited: true}
	if _, err := e.svc.Update(ctx, e.owner, e.biz, first.ID, application.UpdateInput{Status: ptr("ACTIVE")}); err != nil {
		t.Fatalf("reactivation with an unlimited plan: %v", err)
	}
	if n, _ := e.svc.ActiveProfessionals(ctx, e.biz); n != 2 {
		t.Errorf("active professionals = %d, want 2", n)
	}
	limit.err = errors.New("boom")
	if _, err := e.svc.Create(ctx, e.owner, e.biz, application.CreateInput{Email: "ana@example.com", DisplayName: "Ana"}); err == nil || err.Error() != "boom" {
		t.Errorf("limit error: %v", err)
	}
}
