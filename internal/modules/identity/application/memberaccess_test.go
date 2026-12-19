package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

// accesses records the reports of the member accesses.
type accesses struct {
	calls [][]uuid.UUID
	err   error
}

func (a *accesses) MembersAccessed(_ context.Context, ids []uuid.UUID, _ time.Time) error {
	a.calls = append(a.calls, ids)
	return a.err
}

// TestMemberAccessReported (phase PG, PG-B6): an authenticated member is reported with its
// businesses at most once an hour; an account without memberships is never reported; the
// listener's error never fails the request.
func TestMemberAccessReported(t *testing.T) {
	e := newEnv()
	a := &accesses{err: errors.New("boom")}
	e.svc.SetMemberAccess(a)
	e.verifiedUser(t, "ana@example.com")
	e.verifiedUser(t, "beto@example.com")
	biz := uuid.Must(uuid.NewV7())
	e.store.GrantMembership(e.store.User("ana@example.com").ID(), biz, contract.RoleOwner)
	ana, _ := e.login("ana@example.com", goodPassword, "MOBILE")
	beto, _ := e.login("beto@example.com", goodPassword, "MOBILE")

	for range 3 {
		if _, err := e.svc.Authenticate(context.Background(), ana.Token.Reveal()); err != nil {
			t.Fatal(err)
		}
		e.clock.Advance(10 * time.Minute)
	}
	if len(a.calls) != 1 || len(a.calls[0]) != 1 || a.calls[0][0] != biz {
		t.Fatalf("reports = %v, want one with the business", a.calls)
	}
	e.clock.Advance(time.Hour)
	if _, err := e.svc.Authenticate(context.Background(), ana.Token.Reveal()); err != nil {
		t.Fatal(err)
	}
	if len(a.calls) != 2 {
		t.Errorf("reports after an hour = %d, want 2", len(a.calls))
	}
	if _, err := e.svc.Authenticate(context.Background(), beto.Token.Reveal()); err != nil {
		t.Fatal(err)
	}
	if len(a.calls) != 2 {
		t.Error("an account without memberships is not reported")
	}
}
