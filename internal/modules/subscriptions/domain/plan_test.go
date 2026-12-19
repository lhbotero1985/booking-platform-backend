package domain

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestPendingPayment(t *testing.T) {
	s := NewPendingPayment(uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), t0)
	if s.Status != StatusPendingPayment || s.TrialEndsAt != nil || s.TrialOwnerID != nil || s.Entitled(t0) {
		t.Fatalf("pending payment = %+v (entitled %v)", s, s.Entitled(t0))
	}
	// The administrator may give it a demo, or activate it as a courtesy.
	if err := s.ExtendTrial(t0.Add(48*time.Hour), t0); err != nil || s.Status != StatusTrialing || !s.Entitled(t0) {
		t.Fatalf("demo for a pending business: %v %+v", err, s)
	}
	if s.TrialOwnerID != nil {
		t.Error("an administrator's demo must not count as the account's demo")
	}
	if !s.SetPlan("pro", t0) || s.PlanKey != "pro" || s.SetPlan("pro", t0) {
		t.Errorf("set plan: %+v", s)
	}
}

func TestPlanRules(t *testing.T) {
	for _, k := range []string{"solo", "pro", "premium-2"} {
		if !IsPlanKey(k) {
			t.Errorf("%q must be a plan key", k)
		}
	}
	for _, k := range []string{"", "a", "Pro", "pro_x", "-pro", strings.Repeat("a", 41)} {
		if IsPlanKey(k) {
			t.Errorf("%q must not be a plan key", k)
		}
	}
	if n, err := ParsePlanName("  Booka   Pro "); err != nil || n != "Booka Pro" {
		t.Errorf("name: %q %v", n, err)
	}
	if _, err := ParsePlanName("x"); !errors.Is(err, ErrInvalidPlanName) {
		t.Errorf("short name: %v", err)
	}
	zero, one, big := 0, 1, MaxPlanProfessionals+1
	if !ValidPlanLimit(nil) || !ValidPlanLimit(&one) || ValidPlanLimit(&zero) || ValidPlanLimit(&big) {
		t.Error("plan limit bounds")
	}
	if ValidMonthlyPrice(0) || !ValidMonthlyPrice(2990000) || ValidMonthlyPrice(MaxMonthlyPrice+1) ||
		ValidAnnualPrice(0) || !ValidAnnualPrice(28704000) || ValidAnnualPrice(MaxAnnualPrice+1) {
		t.Error("price bounds")
	}
}

func TestLimits(t *testing.T) {
	five := 5
	trial, pro, premium := LimitOf(nil), LimitOf(&Plan{MaxProfessionals: &five}), LimitOf(&Plan{})
	if trial.Max != TrialMaxProfessionals || trial.Unlimited || !premium.Unlimited || pro.Max != 5 {
		t.Fatalf("limits: %+v %+v %+v", trial, pro, premium)
	}
	if !pro.Allows(4) || pro.Allows(5) || !pro.Fits(5) || pro.Fits(6) {
		t.Error("pro: 5 fit, a 6th is refused")
	}
	if !premium.Allows(100000) || !premium.Fits(100000) {
		t.Error("premium is unlimited")
	}
}

// Phase PG (Booka Gratis): what a plan includes and its limits.
func TestPlanFeatures(t *testing.T) {
	demo := FeaturesOf(nil)
	if demo.MonthlyAppointments != nil || demo.WhatsAppMessages != TrialWhatsAppMessages || demo.AssistantMessages != TrialAssistantMessages || demo.PoweredByBooka {
		t.Errorf("demo features = %+v", demo)
	}
	fifty := 50
	free := Plan{Key: "gratis", MonthlyAppointments: &fifty, PoweredByBooka: true}
	f := FeaturesOf(&free)
	if !free.Free() || f.MonthlyAppointments == nil || *f.MonthlyAppointments != 50 || f.WhatsAppMessages != 0 ||
		f.AssistantMessages != 0 || !f.PoweredByBooka {
		t.Errorf("free features = %+v", f)
	}
	// The features are a copy: changing them does not change the plan.
	*f.MonthlyAppointments = 1
	if *free.MonthlyAppointments != 50 {
		t.Error("FeaturesOf must copy the appointments limit")
	}
	paid := Plan{MonthlyPrice: 1, AnnualPrice: 1, WhatsAppMessages: 500, AssistantMessages: 250}
	if paid.Free() || (Plan{MonthlyPrice: 0, AnnualPrice: 1}).Free() {
		t.Error("a plan with a price is not free")
	}
	if g := FeaturesOf(&paid); g.MonthlyAppointments != nil || g.WhatsAppMessages != 500 || g.AssistantMessages != 250 {
		t.Errorf("paid features = %+v", g)
	}
	for _, tc := range []struct {
		n  *int
		ok bool
	}{{nil, true}, {ptrInt(1), true}, {ptrInt(MaxMonthlyAppointments), true}, {ptrInt(0), false}, {ptrInt(MaxMonthlyAppointments + 1), false}} {
		if ValidMonthlyAppointments(tc.n) != tc.ok {
			t.Errorf("ValidMonthlyAppointments(%v) != %v", tc.n, tc.ok)
		}
	}
	if !ValidAssistantMessages(0) || !ValidAssistantMessages(MaxAssistantMessages) ||
		ValidAssistantMessages(-1) || ValidAssistantMessages(MaxAssistantMessages+1) {
		t.Error("ValidAssistantMessages")
	}
	if !ValidWhatsAppMessages(0) || !ValidWhatsAppMessages(MaxWhatsAppMessages) ||
		ValidWhatsAppMessages(-1) || ValidWhatsAppMessages(MaxWhatsAppMessages+1) {
		t.Error("ValidWhatsAppMessages")
	}
}

func ptrInt(n int) *int { return &n }
