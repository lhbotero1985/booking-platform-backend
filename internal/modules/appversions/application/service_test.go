package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/application/appversionstest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

const (
	playURL  = "https://play.google.com/store/apps/details?id=com.booka.customer"
	appleURL = "https://apps.apple.com/co/app/booka/id1234567890"
)

var (
	admin = contract.Principal{UserID: uuid.MustParse("01a20aae-0000-7000-8000-000000000001"), IsPlatformAdmin: true}
	user  = contract.Principal{UserID: uuid.MustParse("01a20aae-0000-7000-8000-000000000002")}
)

func newService(t *testing.T) (*application.Service, *appversionstest.Store, *clock.Fixed) {
	t.Helper()
	store := appversionstest.NewStore()
	clk := clock.NewFixed(time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC))
	return application.NewService(store, appversionstest.Authorizer{}, clk), store, clk
}

func v(t *testing.T, s string) domain.Version {
	t.Helper()
	x, err := domain.ParseVersion(s)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

func ptr[T any](x T) *T { return &x }

func set(t *testing.T, svc *application.Service, app, platform string, in application.PolicyInput) domain.Policy {
	t.Helper()
	p, err := svc.SetPolicy(context.Background(), admin, app, platform, in)
	if err != nil {
		t.Fatalf("SetPolicy(%s/%s, %+v): %v", app, platform, in, err)
	}
	return p
}

func fields(err error) map[string]string {
	var verr *application.ValidationError
	if !errors.As(err, &verr) {
		return nil
	}
	out := map[string]string{}
	for _, f := range verr.Fields {
		out[f.Field] = f.Code
	}
	return out
}

func TestSetPolicyMandatoryByDefault(t *testing.T) {
	svc, store, clk := newService(t)
	p := set(t, svc, "customer", "android", application.PolicyInput{LatestVersion: "1.4.0", StoreURL: playURL})
	if p.Min != v(t, "1.4.0") || p.Latest != v(t, "1.4.0") || p.StoreURL != playURL {
		t.Errorf("policy = %+v", p)
	}
	if !p.UpdatedAt.Equal(clk.Now()) || p.UpdatedBy == nil || *p.UpdatedBy != admin.UserID {
		t.Errorf("updated = %v by %v", p.UpdatedAt, p.UpdatedBy)
	}
	if len(store.Audit) != 1 {
		t.Fatalf("audit = %d entries, want 1", len(store.Audit))
	}
	e := store.Audit[0]
	if e.Action != application.AuditAppVersionChanged || e.ResourceID != "customer/android" || *e.ActorUserID != admin.UserID ||
		e.Metadata["min_version"] != "1.4.0" || e.Metadata["latest_version"] != "1.4.0" || e.Metadata["required"] != "true" {
		t.Errorf("audit = %+v", e)
	}
	if _, ok := e.Metadata["previous_min_version"]; ok {
		t.Errorf("a new policy has no previous versions: %+v", e.Metadata)
	}

	// The next mandatory release raises the minimum too.
	p = set(t, svc, "customer", "android", application.PolicyInput{LatestVersion: "1.5.0", StoreURL: playURL})
	if p.Min != v(t, "1.5.0") || p.Latest != v(t, "1.5.0") {
		t.Errorf("policy = %+v", p)
	}
	if m := store.Audit[1].Metadata; m["previous_min_version"] != "1.4.0" || m["previous_latest_version"] != "1.4.0" {
		t.Errorf("audit metadata = %+v", m)
	}
}

func TestSetPolicyOptionalKeepsMinimum(t *testing.T) {
	svc, _, _ := newService(t)
	// A first optional release blocks nothing.
	p := set(t, svc, "specialist", "ios", application.PolicyInput{LatestVersion: "1.0.0", StoreURL: appleURL, Required: ptr(false)})
	if p.Min != v(t, "0.0.0") || p.Latest != v(t, "1.0.0") {
		t.Errorf("first optional = %+v", p)
	}
	set(t, svc, "specialist", "ios", application.PolicyInput{LatestVersion: "1.2.0", StoreURL: appleURL})
	p = set(t, svc, "specialist", "ios", application.PolicyInput{LatestVersion: "1.3.0", StoreURL: appleURL, Required: ptr(false)})
	if p.Min != v(t, "1.2.0") || p.Latest != v(t, "1.3.0") {
		t.Errorf("optional after mandatory = %+v", p)
	}
}

func TestSetPolicyDowngrade(t *testing.T) {
	svc, store, _ := newService(t)
	set(t, svc, "customer", "ios", application.PolicyInput{LatestVersion: "2.0.0", StoreURL: appleURL})
	for _, in := range []application.PolicyInput{
		{LatestVersion: "1.9.0", StoreURL: appleURL},                       // lower latest and minimum
		{LatestVersion: "1.9.0", StoreURL: appleURL, Required: ptr(false)}, // lower latest (the minimum would follow)
	} {
		if _, err := svc.SetPolicy(context.Background(), admin, "customer", "ios", in); !errors.Is(err, application.ErrDowngrade) {
			t.Errorf("SetPolicy(%+v) err = %v, want ErrDowngrade", in, err)
		}
	}
	if len(store.Audit) != 1 {
		t.Errorf("refused changes were audited: %d entries", len(store.Audit))
	}
	// Undoing a mistake: allowed and audited as a downgrade.
	p := set(t, svc, "customer", "ios", application.PolicyInput{LatestVersion: "1.9.0", StoreURL: appleURL, AllowDowngrade: true})
	if p.Min != v(t, "1.9.0") || p.Latest != v(t, "1.9.0") {
		t.Errorf("downgraded = %+v", p)
	}
	if store.Audit[1].Metadata["downgrade"] != "true" {
		t.Errorf("audit = %+v", store.Audit[1].Metadata)
	}
}

func TestSetPolicyNoChange(t *testing.T) {
	svc, store, _ := newService(t)
	set(t, svc, "customer", "android", application.PolicyInput{LatestVersion: "1.4.0", StoreURL: playURL})
	set(t, svc, "customer", "android", application.PolicyInput{LatestVersion: "1.4.0", StoreURL: playURL})
	if len(store.Audit) != 1 {
		t.Errorf("audit = %d entries, want 1 (the repeat changes nothing)", len(store.Audit))
	}
	// Only the store link changes: written and audited.
	other := "https://play.google.com/store/apps/details?id=com.booka.customer2"
	set(t, svc, "customer", "android", application.PolicyInput{LatestVersion: "1.4.0", StoreURL: other})
	if len(store.Audit) != 2 || store.Audit[1].Metadata["store_url_changed"] != "true" {
		t.Errorf("audit = %+v", store.Audit)
	}
}

func TestSetPolicyValidation(t *testing.T) {
	svc, store, _ := newService(t)
	ctx := context.Background()
	// Every invalid field at once.
	_, err := svc.SetPolicy(ctx, admin, "customer", "android", application.PolicyInput{LatestVersion: "1.4", StoreURL: appleURL})
	if got := fields(err); got["latestVersion"] != application.CodeInvalidAppVersion || got["storeUrl"] != application.CodeInvalidStoreURL {
		t.Errorf("fields = %v (%v)", got, err)
	}
	_, err = svc.SetPolicy(ctx, admin, "customer", "android", application.PolicyInput{})
	if got := fields(err); got["latestVersion"] != application.CodeRequired || got["storeUrl"] != application.CodeRequired {
		t.Errorf("fields = %v (%v)", got, err)
	}
	// Unknown app or platform in the path.
	for _, path := range [][2]string{{"admin", "android"}, {"customer", "web"}} {
		if _, err := svc.SetPolicy(ctx, admin, path[0], path[1], application.PolicyInput{LatestVersion: "1.0.0", StoreURL: playURL}); !errors.Is(err, application.ErrNotFound) {
			t.Errorf("SetPolicy(%v) err = %v, want ErrNotFound", path, err)
		}
	}
	// Only the administrator; authorization comes before validation.
	if _, err := svc.SetPolicy(ctx, user, "customer", "android", application.PolicyInput{}); !errors.Is(err, authz.ErrForbidden) {
		t.Errorf("non-admin err = %v", err)
	}
	if _, err := svc.AdminListPolicies(ctx, user); !errors.Is(err, authz.ErrForbidden) {
		t.Errorf("non-admin list err = %v", err)
	}
	if len(store.Audit) != 0 {
		t.Errorf("audit = %+v", store.Audit)
	}
}

func TestCheck(t *testing.T) {
	svc, _, _ := newService(t)
	ctx := context.Background()
	// Nothing registered: nothing is blocked.
	if r, err := svc.Check(ctx, "customer", "android", "0.0.1"); err != nil || r.Required {
		t.Errorf("Check without policy = %+v, %v", r, err)
	}
	set(t, svc, "customer", "android", application.PolicyInput{LatestVersion: "1.4.0", StoreURL: playURL})
	cases := map[string]bool{"1.3.9": true, "0.9.0": true, "1.4.0": false, "1.10.0": false}
	for ver, want := range cases {
		r, err := svc.Check(ctx, "customer", "android", ver)
		if err != nil || r.Required != want {
			t.Errorf("Check(%s) = %+v, %v; want required=%v", ver, r, err, want)
		}
		if want && (r.Policy.StoreURL != playURL || r.Policy.Min != v(t, "1.4.0")) {
			t.Errorf("Check(%s) policy = %+v", ver, r.Policy)
		}
	}
	// The other platform and app are not affected.
	if r, _ := svc.Check(ctx, "customer", "ios", "1.0.0"); r.Required {
		t.Error("ios blocked by the android policy")
	}
	if r, _ := svc.Check(ctx, "specialist", "android", "1.0.0"); r.Required {
		t.Error("specialist blocked by the customer policy")
	}
	// Invalid headers: every field at once.
	_, err := svc.Check(ctx, "Customer", "", "1.4")
	if got := fields(err); got["app"] != application.CodeInvalidApp || got["platform"] != application.CodeRequired || got["version"] != application.CodeInvalidAppVersion {
		t.Errorf("fields = %v (%v)", got, err)
	}
}

func TestCheckCache(t *testing.T) {
	svc, store, clk := newService(t)
	ctx := context.Background()
	for range 3 {
		if _, err := svc.Check(ctx, "customer", "android", "1.0.0"); err != nil {
			t.Fatal(err)
		}
	}
	if store.Reads != 1 {
		t.Errorf("reads = %d, want 1 (cached)", store.Reads)
	}
	// A change made by another process (written directly) is seen once the cache expires.
	store.Put(domain.Policy{App: domain.AppCustomer, Platform: domain.PlatformAndroid, Min: v(t, "2.0.0"), Latest: v(t, "2.0.0"), StoreURL: playURL})
	if r, _ := svc.Check(ctx, "customer", "android", "1.0.0"); r.Required {
		t.Error("blocked before the cache expired")
	}
	clk.Advance(application.CacheTTL)
	if r, _ := svc.Check(ctx, "customer", "android", "1.0.0"); !r.Required {
		t.Error("not blocked after the cache expired")
	}
	// A change in this process applies at once.
	set(t, svc, "customer", "android", application.PolicyInput{LatestVersion: "2.1.0", StoreURL: playURL})
	if r, _ := svc.Check(ctx, "customer", "android", "2.0.0"); !r.Required {
		t.Error("the new minimum is not applied at once")
	}
}

func TestCheckDatabaseDown(t *testing.T) {
	svc, store, clk := newService(t)
	ctx := context.Background()
	down := errors.New("db down")
	// Without cached policies the error is returned (the gate lets the request through).
	store.Fail = down
	if _, err := svc.Check(ctx, "customer", "android", "1.0.0"); !errors.Is(err, down) {
		t.Errorf("err = %v, want db down", err)
	}
	// With cached policies they keep applying while the database is down.
	store.Fail = nil
	store.Put(domain.Policy{App: domain.AppCustomer, Platform: domain.PlatformAndroid, Min: v(t, "2.0.0"), Latest: v(t, "2.0.0"), StoreURL: playURL})
	clk.Advance(application.CacheTTL)
	if r, _ := svc.Check(ctx, "customer", "android", "1.0.0"); !r.Required {
		t.Fatal("not blocked")
	}
	store.Fail = down
	clk.Advance(application.CacheTTL)
	if r, err := svc.Check(ctx, "customer", "android", "1.0.0"); !r.Required || err != nil {
		t.Errorf("stale = %+v, %v", r, err)
	}
}

func TestPublicPolicy(t *testing.T) {
	svc, _, _ := newService(t)
	ctx := context.Background()
	l, err := svc.PublicPolicy(ctx, "customer", "android", "")
	if err != nil || l.Policy != nil || l.Status != "" {
		t.Errorf("without policy = %+v, %v", l, err)
	}
	if l, _ = svc.PublicPolicy(ctx, "customer", "android", "1.0.0"); l.Status != domain.StatusUpToDate {
		t.Errorf("without policy, with version = %+v", l)
	}
	set(t, svc, "customer", "android", application.PolicyInput{LatestVersion: "1.4.0", StoreURL: playURL})
	set(t, svc, "customer", "android", application.PolicyInput{LatestVersion: "1.5.0", StoreURL: playURL, Required: ptr(false)})
	for ver, want := range map[string]domain.Status{
		"1.3.0": domain.StatusUpdateRequired, "1.4.2": domain.StatusUpdateAvailable, "1.5.0": domain.StatusUpToDate,
	} {
		l, err := svc.PublicPolicy(ctx, "customer", "android", ver)
		if err != nil || l.Status != want || l.Policy == nil || l.Policy.Latest != v(t, "1.5.0") {
			t.Errorf("PublicPolicy(%s) = %+v, %v; want %s", ver, l, err, want)
		}
	}
	_, err = svc.PublicPolicy(ctx, "", "windows", "x")
	if got := fields(err); got["app"] != application.CodeRequired || got["platform"] != application.CodeInvalidPlatform || got["version"] != application.CodeInvalidAppVersion {
		t.Errorf("fields = %v (%v)", got, err)
	}
}
