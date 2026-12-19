package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
)

const day = 24 * time.Hour

func TestClinicalProductLifecycle(t *testing.T) {
	ctx := context.Background()
	e := newPayEnv(t, true)
	now := e.clk.Now()

	if _, ok, err := e.svc.ClinicalStatus(ctx, e.biz); ok || err != nil {
		t.Fatalf("never had it = %v %v", ok, err)
	}
	if _, err := e.svc.ClinicalProduct(ctx, admin, e.biz); !errors.Is(err, application.ErrNotFound) {
		t.Fatalf("get before = %v", err)
	}
	// Only the platform administrator; an unknown business is not found.
	for name, p := range map[string]contract.Principal{"owner": e.owner, "someone": someone} {
		if _, err := e.svc.SetClinicalProduct(ctx, p, e.biz, now.Add(day)); !errors.Is(err, authz.ErrForbidden) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := e.svc.ClinicalProduct(ctx, someone, e.biz); !errors.Is(err, authz.ErrForbidden) {
		t.Errorf("get by someone: %v", err)
	}
	if _, err := e.svc.SetClinicalProduct(ctx, admin, uuid.Must(uuid.NewV7()), now.Add(day)); !errors.Is(err, application.ErrNotFound) {
		t.Errorf("unknown business: %v", err)
	}
	if _, err := e.svc.SetClinicalProduct(ctx, admin, e.biz, now); !errors.Is(err, domain.ErrInvalidClinicalEnd) {
		t.Errorf("new product ending now: %v", err)
	}

	c, err := e.svc.SetClinicalProduct(ctx, admin, e.biz, now.Add(30*day))
	if err != nil || c.Status != domain.ClinicalActive {
		t.Fatalf("activate = %+v, %v", c, err)
	}
	if st, ok, err := e.svc.ClinicalStatus(ctx, e.biz); st != "ACTIVE" || !ok || err != nil {
		t.Fatalf("status = %q %v %v", st, ok, err)
	}
	// Its end passes: READ_ONLY, never removed.
	e.clk.Set(now.Add(30 * day))
	if st, ok, _ := e.svc.ClinicalStatus(ctx, e.biz); st != "READ_ONLY" || !ok {
		t.Fatalf("after the end = %q %v", st, ok)
	}
	// Reopened, then ended at once by the administrator.
	later := e.clk.Now()
	if c, err := e.svc.SetClinicalProduct(ctx, admin, e.biz, later.Add(365*day)); err != nil || c.Status != domain.ClinicalActive || !c.Product.Since.Equal(now) {
		t.Fatalf("reopen = %+v, %v", c, err)
	}
	if c, err := e.svc.SetClinicalProduct(ctx, admin, e.biz, later); err != nil || c.Status != domain.ClinicalReadOnly {
		t.Fatalf("end now = %+v, %v", c, err)
	}
	// Repeating the same end changes and audits nothing.
	if _, err := e.svc.SetClinicalProduct(ctx, admin, e.biz, later); err != nil {
		t.Fatal(err)
	}
	if n := countActions(e.st.AuditActions(), application.AuditClinicalProduct); n != 3 {
		t.Errorf("audited %d changes, want 3", n)
	}
}

// TestClinicalBusinessIsNeverDeleted (C1.5): the retention neither notices nor deletes a business
// that ever had Booka Clínica, and it does not appear among the businesses about to be deleted;
// the deletion of its owner's account leaves it too.
func TestClinicalBusinessIsNeverDeleted(t *testing.T) {
	ctx := context.Background()
	e := newPayEnv(t, false) // pending payment: deleted after 30 days
	p := &purger{st: e.st}
	e.svc.SetPurger(p)
	sub, _ := e.st.Get(e.biz)
	if _, err := e.svc.SetClinicalProduct(ctx, admin, e.biz, e.clk.Now().Add(day)); err != nil {
		t.Fatal(err)
	}
	for _, d := range []time.Duration{24 * day, 40 * day, 400 * day} {
		e.clk.Set(sub.CreatedAt.Add(d))
		if err := e.svc.RunBilling(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(p.purged) != 0 || len(notices(e, application.NoticeDeletionWarning)) != 0 {
		t.Fatalf("purged %v, notices %v", p.purged, e.st.Notices)
	}
	snap, err := e.svc.SubscriptionsMetrics(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range snap.PurgeSoonNamed {
		if c.BusinessID == e.biz {
			t.Error("listed among the businesses about to be deleted")
		}
	}
	if err := e.svc.PurgeOwnedBusiness(ctx, e.biz); err != nil || len(p.purged) != 0 {
		t.Fatalf("owner's account deleted: %v, purged %v", err, p.purged)
	}
	if countActions(e.st.AuditActions(), application.AuditPurged) != 1 {
		t.Errorf("the kept business must be audited: %v", e.st.AuditActions())
	}
	if _, ok := e.st.Clinical(e.biz); !ok {
		t.Error("the product must stay")
	}

	// A business without the product is still deleted (the rule did not change for it).
	e2 := newPayEnv(t, false)
	p2 := &purger{st: e2.st}
	e2.svc.SetPurger(p2)
	if err := e2.svc.PurgeOwnedBusiness(ctx, e2.biz); err != nil || len(p2.purged) != 1 {
		t.Errorf("plain business: %v, purged %v", err, p2.purged)
	}
}

// clinicalKinds is the clinical kind of each business by its types (CL3).
type clinicalKinds map[uuid.UUID]string

func (k clinicalKinds) ClinicalKind(_ context.Context, id uuid.UUID) (string, error) {
	return k[id], nil
}

// TestClinicalIncludedByType (CL3): a business of a clinical type has Booka Clinical with its
// subscription: ACTIVE while entitled, READ_ONLY otherwise; stored (retained) at its first use only.
func TestClinicalIncludedByType(t *testing.T) {
	ctx := context.Background()
	e := newPayEnv(t, true) // in its demo
	kinds := clinicalKinds{e.biz: "HEALTH"}
	e.svc.SetClinicalProfiles(kinds)

	// The administrator sees it included before any use; nothing is stored yet.
	v, err := e.svc.ClinicalProduct(ctx, admin, e.biz)
	if err != nil || !v.Included() || v.Exists || v.Status != domain.ClinicalActive {
		t.Fatalf("before its use = %+v, %v", v, err)
	}
	if _, ok := e.st.Clinical(e.biz); ok {
		t.Fatal("stored before its first use")
	}
	// The first clinical tokens: ACTIVE; stored included once, audited once.
	for range 2 {
		if st, ok, err := e.svc.ClinicalStatus(ctx, e.biz); st != "ACTIVE" || !ok || err != nil {
			t.Fatalf("status = %q %v %v", st, ok, err)
		}
	}
	if c, ok := e.st.Clinical(e.biz); !ok || !c.Included || c.EndsAt != nil {
		t.Fatalf("stored = %+v %v", c, ok)
	}
	if n := countActions(e.st.AuditActions(), application.AuditClinicalIncluded); n != 1 {
		t.Errorf("audited %d first uses, want 1", n)
	}
	// It changes its types: it keeps the product.
	delete(kinds, e.biz)
	if st, ok, _ := e.svc.ClinicalStatus(ctx, e.biz); st != "ACTIVE" || !ok {
		t.Fatalf("after changing its types = %q %v", st, ok)
	}
	// The demo ends without payment: READ_ONLY.
	sub, _ := e.st.Get(e.biz)
	e.clk.Set(sub.TrialEndsAt.Add(time.Hour))
	if st, ok, _ := e.svc.ClinicalStatus(ctx, e.biz); st != "READ_ONLY" || !ok {
		t.Fatalf("demo over = %q %v", st, ok)
	}
	// The administrator's manual activation still opens it (support).
	if v, err := e.svc.SetClinicalProduct(ctx, admin, e.biz, e.clk.Now().Add(day)); err != nil || v.Status != domain.ClinicalActive || !v.Included() {
		t.Fatalf("manual = %+v, %v", v, err)
	}

	// A business of a clinical type on Booka Gratis (an account's second one, phase PG): READ_ONLY
	// (Gratis does not include it, D7) and not stored (not retained).
	e2 := newPayEnv(t, false)
	e2.svc.SetClinicalProfiles(clinicalKinds{e2.biz: "AESTHETIC"})
	if st, ok, _ := e2.svc.ClinicalStatus(ctx, e2.biz); st != "READ_ONLY" || !ok {
		t.Fatalf("free plan = %q %v", st, ok)
	}
	if _, ok := e2.st.Clinical(e2.biz); ok {
		t.Error("stored without a real use")
	}
	// Without a clinical type nor activation: no Booka Clinical.
	e3 := newPayEnv(t, true)
	e3.svc.SetClinicalProfiles(clinicalKinds{})
	if _, ok, err := e3.svc.ClinicalStatus(ctx, e3.biz); ok || err != nil {
		t.Fatalf("plain business = %v %v", ok, err)
	}
}
