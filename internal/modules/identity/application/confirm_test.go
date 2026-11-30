package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

// TestConfirmPassword (ADR-0029): another module asks for the password of the signed-in account
// before a sensitive change; wrong ones are audited and share the backoff of changing it.
func TestConfirmPassword(t *testing.T) {
	ctx := context.Background()
	e := newThrottledEnv()
	e.verifiedUser(t, "ana@example.com")
	p := contract.Principal{UserID: e.store.User("ana@example.com").ID()}

	if err := e.svc.ConfirmPassword(ctx, p, goodPassword); err != nil {
		t.Fatalf("right password: %v", err)
	}
	for _, bad := range []string{"", "no es la clave 123"} {
		if err := e.svc.ConfirmPassword(ctx, p, bad); !errors.Is(err, contract.ErrWrongPassword) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if got := e.store.LastAudit(); got.Action != application.AuditPasswordConfirmed || got.Outcome != application.OutcomeFailure {
		t.Errorf("wrong password audit = %s %s", got.Action, got.Outcome)
	}
	// Two more wrong ones reach the threshold (3): even the right one waits now.
	_ = e.svc.ConfirmPassword(ctx, p, "otra clave mala 1")
	_ = e.svc.ConfirmPassword(ctx, p, "otra clave mala 2")
	var throttled *contract.ThrottledError
	if err := e.svc.ConfirmPassword(ctx, p, goodPassword); !errors.As(err, &throttled) || throttled.RetryAfter <= 0 {
		t.Errorf("after repeated failures: %v", err)
	}
}
