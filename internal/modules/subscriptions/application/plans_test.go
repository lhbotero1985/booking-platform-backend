package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
)

type counter map[uuid.UUID]int

func (c counter) ActiveProfessionals(_ context.Context, id uuid.UUID) (int, error) { return c[id], nil }

func ptr[T any](v T) *T { return &v }

// One demo per account (ADR-0023): the owner's first business gets it, the next ones are
// PENDING_PAYMENT; another account gets its own demo.
func TestOneDemoPerAccount(t *testing.T) {
	ctx := context.Background()
	svc, st, _ := newService()
	owner, other := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	a, b, c := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	for _, tc := range []struct {
		business, owner uuid.UUID
		trial           bool
	}{{a, owner, true}, {b, owner, false}, {c, other, true}} {
		trial, err := svc.StartSubscription(ctx, tc.business, tc.owner)
		if err != nil || trial != tc.trial {
			t.Fatalf("business %v: trial = %v, %v; want %v", tc.business, trial, err, tc.trial)
		}
	}
	sb, _ := st.Get(b)
	// Phase PG (PG-B3): the second business starts on Booka Gratis, visible.
	if !sb.OnFree() || sb.TrialEndsAt != nil || sb.TrialOwnerID != nil || sb.OwnerID == nil || *sb.OwnerID != owner {
		t.Errorf("second business = %+v", sb)
	}
	if ok, _ := svc.Entitled(ctx, b); !ok {
		t.Error("a business on Booka Gratis is visible")
	}
	if sa, _ := st.Get(a); sa.TrialOwnerID == nil || *sa.TrialOwnerID != owner {
		t.Errorf("the demo must record its account: %+v", sa)
	}
	acts := st.AuditActions()
	if len(acts) != 3 || acts[1] != application.AuditFreeStarted {
		t.Errorf("audit = %v", acts)
	}
	// The expiry job leaves it alone; the administrator may still give it a demo.
	if n, err := svc.ExpireDueTrials(ctx); n != 0 || err != nil {
		t.Fatalf("expire: %d %v", n, err)
	}
	if sub, err := svc.ExtendTrial(ctx, admin, b, 7); err != nil || sub.Status != domain.StatusTrialing {
		t.Fatalf("demo for a pending business: %v %+v", err, sub)
	}
	// A demo the administrator gives does not count: the owner's next business is still pending.
	if trial, _ := svc.StartSubscription(ctx, uuid.Must(uuid.NewV7()), owner); trial {
		t.Error("the account already had its demo")
	}
}

func TestPlansCatalog(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService()
	plans, err := svc.ActivePlans(ctx)
	if err != nil || len(plans) != 4 || plans[0].Key != "gratis" || plans[1].Key != "solo" ||
		plans[3].Key != "premium" || plans[3].MaxProfessionals != nil {
		t.Fatalf("active plans = %+v, %v", plans, err)
	}
	if _, err := svc.AllPlans(ctx, someone); !errors.Is(err, authz.ErrForbidden) {
		t.Errorf("non-admin list: %v", err)
	}
	if _, err := svc.UpdatePlan(ctx, someone, "pro", application.PlanPatch{Name: ptr("X")}); !errors.Is(err, authz.ErrForbidden) {
		t.Errorf("non-admin update: %v", err)
	}

	// Validation, before reading anything.
	_, err = svc.UpdatePlan(ctx, admin, "pro", application.PlanPatch{
		Name: ptr(" "), SetMaxProfessionals: true, MaxProfessionals: ptr(0), MonthlyPrice: ptr(int64(-1)),
		AnnualPrice: ptr(int64(-1)), SortOrder: ptr(1001),
	})
	var verr *application.ValidationError
	if !errors.As(err, &verr) || len(verr.Fields) != 5 {
		t.Fatalf("invalid patch: %v", err)
	}
	if _, err := svc.UpdatePlan(ctx, admin, "nope", application.PlanPatch{}); !errors.Is(err, application.ErrPlanNotFound) {
		t.Errorf("unknown plan: %v", err)
	}
	if _, err := svc.UpdatePlan(ctx, admin, "pro", application.PlanPatch{Name: ptr("booka solo")}); !errors.Is(err, application.ErrPlanNameTaken) {
		t.Errorf("taken name: %v", err)
	}

	// Price, unlimited, deactivate: audited once; the inactive plan leaves the public list.
	p, err := svc.UpdatePlan(ctx, admin, "pro", application.PlanPatch{
		MonthlyPrice: ptr(int64(6490000)), SetMaxProfessionals: true, MaxProfessionals: nil, Active: ptr(false),
	})
	if err != nil || p.MonthlyPrice != 6490000 || p.MaxProfessionals != nil || p.Active {
		t.Fatalf("update: %+v %v", p, err)
	}
	if plans, _ := svc.ActivePlans(ctx); len(plans) != 3 {
		t.Errorf("an inactive plan must leave the public list: %+v", plans)
	}
	if all, _ := svc.AllPlans(ctx, admin); len(all) != 4 {
		t.Errorf("the administrator sees every plan: %d", len(all))
	}
	// A paid plan never gets a price of 0.
	if _, err := svc.UpdatePlan(ctx, admin, "solo", application.PlanPatch{AnnualPrice: ptr(int64(0))}); !errors.As(err, &verr) ||
		verr.Fields[0].Field != "annualPrice" || verr.Fields[0].Code != application.CodeInvalidPrice {
		t.Errorf("paid plan at 0: %v", err)
	}
	// The same values again change nothing.
	before := p.UpdatedAt
	if p, err = svc.UpdatePlan(ctx, admin, "pro", application.PlanPatch{MonthlyPrice: ptr(int64(6490000))}); err != nil || !p.UpdatedAt.Equal(before) {
		t.Errorf("no-op update: %v %+v", err, p)
	}
}

// The plan of a business: the administrator sets it until payments exist; a plan smaller than
// the ACTIVE professionals is refused (decision of the user); the limit follows the plan.
func TestChangePlanAndLimits(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService()
	active := counter{}
	svc.SetProfessionalCounter(active)
	biz := uuid.Must(uuid.NewV7())
	if _, err := svc.StartSubscription(ctx, biz, uuid.Must(uuid.NewV7())); err != nil {
		t.Fatal(err)
	}
	// Without a plan (demo): 5.
	if l, err := svc.LockProfessionalLimit(ctx, biz); err != nil || l.Max != domain.TrialMaxProfessionals || l.Unlimited {
		t.Fatalf("demo limit = %+v %v", l, err)
	}
	if l, _ := svc.LockProfessionalLimit(ctx, uuid.Must(uuid.NewV7())); !l.Unlimited {
		t.Error("a business without a subscription is unlimited")
	}
	if _, err := svc.ChangePlan(ctx, someone, biz, "solo"); !errors.Is(err, authz.ErrForbidden) {
		t.Errorf("non-admin: %v", err)
	}
	var verr *application.ValidationError
	if _, err := svc.ChangePlan(ctx, admin, biz, ""); !errors.As(err, &verr) || verr.Fields[0].Code != application.CodeRequired {
		t.Errorf("empty plan: %v", err)
	}
	if _, err := svc.ChangePlan(ctx, admin, biz, "gold"); !errors.Is(err, application.ErrPlanNotFound) {
		t.Errorf("unknown plan: %v", err)
	}
	if _, err := svc.ChangePlan(ctx, admin, uuid.Must(uuid.NewV7()), "solo"); !errors.Is(err, application.ErrNotFound) {
		t.Errorf("unknown business: %v", err)
	}

	// 3 active: Solo (1) is too small, Pro (5) fits.
	active[biz] = 3
	var small *application.PlanTooSmallError
	if _, err := svc.ChangePlan(ctx, admin, biz, "solo"); !errors.As(err, &small) || small.Active != 3 || small.Max != 1 {
		t.Fatalf("downgrade below the active professionals: %v", err)
	}
	sub, err := svc.ChangePlan(ctx, admin, biz, "pro")
	if err != nil || sub.PlanKey != "pro" || sub.Status != domain.StatusTrialing {
		t.Fatalf("change to pro: %+v %v", sub, err)
	}
	sum, err := svc.SummaryOf(ctx, biz)
	if err != nil || sum.PlanKey != "pro" || sum.PlanName != "Booka Pro" || sum.MaxProfessionals == nil || *sum.MaxProfessionals != 5 {
		t.Fatalf("summary = %+v %v", sum, err)
	}
	if _, err := svc.ChangePlan(ctx, admin, biz, "premium"); err != nil {
		t.Fatal(err)
	}
	if l, _ := svc.LockProfessionalLimit(ctx, biz); !l.Unlimited {
		t.Errorf("premium limit = %+v", l)
	}
	if sum, _ := svc.SummaryOf(ctx, biz); sum.MaxProfessionals != nil {
		t.Errorf("premium summary must be unlimited: %+v", sum)
	}
	// An inactive plan cannot be chosen.
	if _, err := svc.UpdatePlan(ctx, admin, "solo", application.PlanPatch{Active: ptr(false)}); err != nil {
		t.Fatal(err)
	}
	active[biz] = 0
	if _, err := svc.ChangePlan(ctx, admin, biz, "solo"); !errors.Is(err, application.ErrPlanInactive) {
		t.Errorf("inactive plan: %v", err)
	}
}

// Phase PG (Booka Gratis): what each plan includes, editable by the administrator; the free
// plan keeps its prices at 0 and is never bought nor assigned.
func TestPlanFeaturesAdmin(t *testing.T) {
	ctx := context.Background()
	svc, st, _ := newService()
	plans, _ := svc.ActivePlans(ctx)
	free := plans[0]
	if free.Key != "gratis" || !free.Free() || free.MonthlyAppointments == nil || *free.MonthlyAppointments != 50 ||
		free.WhatsAppMessages != 0 || free.AssistantMessages != 0 || !free.PoweredByBooka {
		t.Fatalf("free plan = %+v", free)
	}

	// Validation of the new fields, before reading anything.
	var verr *application.ValidationError
	_, err := svc.UpdatePlan(ctx, admin, "pro", application.PlanPatch{
		SetMonthlyAppointments: true, MonthlyAppointments: ptr(0), WhatsAppMessages: ptr(100001), AssistantMessages: ptr(-1),
	})
	if !errors.As(err, &verr) || len(verr.Fields) != 3 || verr.Fields[0].Code != application.CodeInvalidAppointments ||
		verr.Fields[1].Code != application.CodeInvalidWhatsAppMessages || verr.Fields[2].Code != application.CodeInvalidAssistantMessages {
		t.Fatalf("invalid features: %v", err)
	}

	// Edit the free plan: 0 prices are a no-op, another price is refused.
	if _, err := svc.UpdatePlan(ctx, admin, "gratis", application.PlanPatch{MonthlyPrice: ptr(int64(1000000))}); !errors.As(err, &verr) ||
		verr.Fields[0].Code != application.CodeInvalidPrice {
		t.Errorf("free plan with a price: %v", err)
	}
	audits := len(st.AuditActions())
	p, err := svc.UpdatePlan(ctx, admin, "gratis", application.PlanPatch{MonthlyPrice: ptr(int64(0)), AnnualPrice: ptr(int64(0))})
	if err != nil || !p.Free() || len(st.AuditActions()) != audits {
		t.Fatalf("free plan at 0: %+v %v", p, err)
	}
	p, err = svc.UpdatePlan(ctx, admin, "gratis", application.PlanPatch{
		SetMonthlyAppointments: true, MonthlyAppointments: ptr(80), WhatsAppMessages: ptr(100),
		AssistantMessages: ptr(10), PoweredByBooka: ptr(false),
	})
	if err != nil || *p.MonthlyAppointments != 80 || p.WhatsAppMessages != 100 || p.AssistantMessages != 10 || p.PoweredByBooka ||
		len(st.AuditActions()) != audits+1 {
		t.Fatalf("free plan features: %+v %v", p, err)
	}
	// Unlimited again.
	if p, err = svc.UpdatePlan(ctx, admin, "gratis", application.PlanPatch{SetMonthlyAppointments: true}); err != nil || p.MonthlyAppointments != nil {
		t.Fatalf("unlimited appointments: %+v %v", p, err)
	}

	// Never assigned by hand.
	biz := uuid.Must(uuid.NewV7())
	if _, err := svc.StartSubscription(ctx, biz, uuid.Must(uuid.NewV7())); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ChangePlan(ctx, admin, biz, "gratis"); !errors.Is(err, application.ErrPlanNotPurchasable) {
		t.Errorf("assign the free plan: %v", err)
	}

	// Features of a business: the demo (no plan), then its plan; no subscription = the demo.
	f, err := svc.FeaturesOf(ctx, biz)
	if err != nil || f.MonthlyAppointments != nil || f.WhatsAppMessages != domain.TrialWhatsAppMessages || f.AssistantMessages != domain.TrialAssistantMessages || f.PoweredByBooka {
		t.Fatalf("demo features = %+v %v", f, err)
	}
	if _, err := svc.ChangePlan(ctx, admin, biz, "solo"); err != nil {
		t.Fatal(err)
	}
	if f, err = svc.FeaturesOf(ctx, biz); err != nil || f.AssistantMessages != 250 || f.WhatsAppMessages != 500 || f.PoweredByBooka {
		t.Fatalf("solo features = %+v %v", f, err)
	}
	if f, err = svc.FeaturesOf(ctx, uuid.Must(uuid.NewV7())); err != nil || f.AssistantMessages != domain.TrialAssistantMessages {
		t.Fatalf("no subscription = %+v %v", f, err)
	}
}
