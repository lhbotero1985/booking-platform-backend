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
