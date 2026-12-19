package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application/assistanttest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
)

// planCaps is a fake subscriptions.PlanFeatures: the assistant messages of each business.
type planCaps map[uuid.UUID]int

func (p planCaps) FeaturesOf(_ context.Context, businessID uuid.UUID) (subscriptions.Features, error) {
	return subscriptions.Features{WhatsAppMessages: 500, AssistantMessages: p[businessID]}, nil
}

func TestFreePlanAssistantIsSilent(t *testing.T) {
	e := newAIEnv(t, nil)
	e.svc.SetPlanFeatures(planCaps{e.biz: 0})
	ctx := context.Background()

	e.model.Script = []assistanttest.Step{{Text: "no debería responder"}}
	e.say(t, "wa-1", customer, domain.KindText, "hola, qué precio tiene un corte?")
	if sent := e.gw.Messages(); len(sent) != 0 || len(e.model.Turns) != 0 {
		t.Fatalf("gratis answered: sent %+v, turns %d", sent, len(e.model.Turns))
	}
	if _, err := e.svc.SetEnabled(ctx, e.owner, e.biz, true); !errors.Is(err, application.ErrPlanFeatureUnavailable) {
		t.Fatalf("enable on gratis: %v", err)
	}
	if _, err := e.svc.Link(ctx, e.owner, e.biz, application.LinkInput{AcceptTerms: true, TermsVersion: domain.TermsVersion}); !errors.Is(err, application.ErrPlanFeatureUnavailable) {
		t.Fatalf("link on gratis: %v", err)
	}
	v, err := e.svc.Channel(ctx, e.owner, e.biz)
	if err != nil || v.Plan == nil || v.Plan.Included || v.Plan.MonthlyMessages != 0 {
		t.Fatalf("channel view: %+v, %v", v.Plan, err)
	}
}

func TestPlanMessagesAreCountedAndCapped(t *testing.T) {
	e := newAIEnv(t, nil)
	e.svc.SetPlanFeatures(planCaps{e.biz: 3})
	ctx := context.Background()

	// 1 text + a 45 s voice note (2 messages) use the 3 messages of the month.
	e.model.Script = []assistanttest.Step{{Text: "Un corte cuesta $25.000."}}
	e.say(t, "wa-1", customer, domain.KindText, "qué precio tiene un corte?")
	if u := e.store.UsageOf(e.biz, e.month); u.Messages != 1 {
		t.Fatalf("usage after a text: %+v", u)
	}
	e.voice.Heard[`{"n":1}`] = application.Transcript{Text: "quiero un corte mañana", Confidence: 0.9}
	e.clock.Advance(time.Minute)
	e.voiceNote(t, "wa-2", 45, `{"n":1}`)
	if u := e.store.UsageOf(e.biz, e.month); u.Messages != 3 {
		t.Fatalf("usage after a 45 s voice note: %+v", u)
	}
	v, err := e.svc.Channel(ctx, e.owner, e.biz)
	if err != nil || v.Plan == nil || !v.Plan.Included || v.Plan.MonthlyMessages != 3 || v.Plan.UsedMessages != 3 {
		t.Fatalf("channel view: %+v, %v", v.Plan, err)
	}

	// At the cap: no model, the booking link and one email to the owners.
	turns, calls := len(e.model.Turns), len(e.voice.Calls)
	e.say(t, "wa-3", customer, domain.KindText, "y con Beto?")
	if got := e.gw.Messages(); !strings.Contains(got[len(got)-1].Text, "https://app.example.test/don-pepe") {
		t.Fatalf("limit reply: %+v", got[len(got)-1])
	}
	if len(e.model.Turns) != turns || len(e.notifier.Limits) != 1 {
		t.Fatalf("turns %d (was %d), limit notices %v", len(e.model.Turns), turns, e.notifier.Limits)
	}
	if u := e.store.UsageOf(e.biz, e.month); u.Messages != 3 {
		t.Fatalf("a capped message was counted: %+v", u)
	}

	// The same day: silence; a voice note is not transcribed; no second email.
	n := len(e.gw.Messages())
	e.say(t, "wa-4", customer, domain.KindText, "hola?")
	e.voice.Heard[`{"n":2}`] = application.Transcript{Text: "hola", Confidence: 0.9}
	e.clock.Advance(time.Minute)
	e.voiceNote(t, "wa-5", 10, `{"n":2}`)
	if len(e.gw.Messages()) != n || len(e.voice.Calls) != calls || len(e.notifier.Limits) != 1 {
		t.Fatalf("sent %d (was %d), transcriptions %d (was %d), notices %d", len(e.gw.Messages()), n, len(e.voice.Calls), calls, len(e.notifier.Limits))
	}
	if m := e.inbound(t, "wa-5"); m.Transcript != domain.TranscriptSkipped {
		t.Fatalf("capped voice note: %+v", m)
	}

	// A day later the link goes again, the email does not (once a month).
	e.clock.Advance(domain.LimitReplyEvery)
	e.say(t, "wa-6", customer, domain.KindText, "hola?")
	if len(e.gw.Messages()) != n+1 || len(e.notifier.Limits) != 1 || len(e.model.Turns) != turns {
		t.Fatalf("sent %d (was %d), notices %d, turns %d", len(e.gw.Messages()), n, len(e.notifier.Limits), len(e.model.Turns))
	}
}

func TestPlanLimitNoticeRetriedAfterFailure(t *testing.T) {
	e := newAIEnv(t, nil)
	e.svc.SetPlanFeatures(planCaps{e.biz: 1})
	e.model.Script = []assistanttest.Step{{Text: "Hola."}}
	e.say(t, "wa-1", customer, domain.KindText, "qué precio tiene un corte?")

	e.notifier.Err = errors.New("smtp down")
	e.say(t, "wa-2", customer, domain.KindText, "y la barba?")
	if len(e.notifier.Limits) != 0 {
		t.Fatalf("notices: %v", e.notifier.Limits)
	}
	e.say(t, "wa-3", customer, domain.KindText, "hola?")
	if len(e.notifier.Limits) != 1 {
		t.Fatalf("the failed notice was not retried: %v", e.notifier.Limits)
	}
}

func TestNoPlansNoCaps(t *testing.T) {
	e := newAIEnv(t, nil)
	v, err := e.svc.Channel(context.Background(), e.owner, e.biz)
	if err != nil || v.Plan != nil {
		t.Fatalf("channel view without plans: %+v, %v", v.Plan, err)
	}
}
