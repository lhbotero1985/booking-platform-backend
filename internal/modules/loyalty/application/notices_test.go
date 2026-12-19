package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
)

type rewardListener struct {
	heard []scheduling.AppointmentEvent
	err   error
}

func (l *rewardListener) LoyaltyRewardEarned(_ context.Context, e scheduling.AppointmentEvent) error {
	l.heard = append(l.heard, e)
	return l.err
}

// TestRewardNotices (FID-5): only the appointment that completes the card is told, once; the
// listener's failure fails the change (it runs in the appointment's transaction).
func TestRewardNotices(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	l := &rewardListener{}
	e.svc.SetRewardListener(l)
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, application.ProgramInput{StampsRequired: ptr(2), Active: ptr(true), Earn: all(), Reward: all()}); err != nil {
		t.Fatal(err)
	}
	ana := uuid.Must(uuid.NewV7())
	first, second := e.completed(ana, e.corte), e.completed(ana, e.corte)
	for _, ev := range []scheduling.AppointmentEvent{first, second, second} {
		if err := e.svc.AppointmentEventRecorded(ctx, ev); err != nil {
			t.Fatal(err)
		}
	}
	if len(l.heard) != 1 || l.heard[0].ID != second.ID {
		t.Fatalf("heard %+v", l.heard)
	}
	l.err = errors.New("boom")
	_ = e.svc.AppointmentEventRecorded(ctx, e.completed(ana, e.corte))
	if err := e.svc.AppointmentEventRecorded(ctx, e.completed(ana, e.corte)); !errors.Is(err, l.err) {
		t.Errorf("listener failure: %v", err)
	}
}
