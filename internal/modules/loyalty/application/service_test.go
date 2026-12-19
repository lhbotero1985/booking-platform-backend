package application_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application/loyaltytest"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

type env struct {
	svc                  *application.Service
	store                *loyaltytest.Store
	clk                  *clock.Fixed
	biz, other           uuid.UUID
	corte, barba, ajeno  uuid.UUID
	owner, barber, ninja identity.Principal
	customers            *loyaltytest.Customers
	businesses           loyaltytest.Businesses
}

func newEnv(t *testing.T) env {
	t.Helper()
	newID := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	e := env{store: loyaltytest.NewStore(), clk: clock.NewFixed(time.Date(2026, 12, 19, 15, 0, 0, 0, time.UTC)),
		biz: newID(), other: newID(), corte: newID(), barba: newID(), ajeno: newID(),
		owner: identity.Principal{UserID: newID()}, barber: identity.Principal{UserID: newID()}, ninja: identity.Principal{UserID: newID()}}
	ids := loyaltytest.NewIdentity()
	ids.Grant(e.biz, e.owner.UserID, identity.RoleOwner)
	ids.Grant(e.biz, e.barber.UserID, identity.RoleProfessional)
	ids.Grant(e.other, e.ninja.UserID, identity.RoleOwner)
	services := loyaltytest.Services{e.biz: {e.corte, e.barba}, e.other: {e.ajeno}}
	e.customers = &loyaltytest.Customers{}
	e.businesses = loyaltytest.Businesses{
		e.biz:   {ID: e.biz, Name: "Barbería Centro", Slug: "barberia-centro", Status: "ACTIVE"},
		e.other: {ID: e.other, Name: "Arte Uñas", Slug: "arte-unas", Status: "ACTIVE"},
	}
	e.svc = application.NewService(application.Deps{Store: e.store, Identity: ids, Services: services, Customers: e.customers, Businesses: e.businesses, Clock: e.clk})
	return e
}

func ptr[T any](v T) *T { return &v }

func all() application.ServiceSet { return application.ServiceSet{Set: true} }
func only(ids ...uuid.UUID) application.ServiceSet {
	return application.ServiceSet{Set: true, IDs: ids}
}

func fieldCodes(t *testing.T, err error) map[string]string {
	t.Helper()
	var verr *application.ValidationError
	if !errors.As(err, &verr) {
		t.Fatalf("err = %v, want ValidationError", err)
	}
	out := map[string]string{}
	for _, f := range verr.Fields {
		out[f.Field] = f.Code
	}
	return out
}

func TestPutProgram(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()

	if _, ok, err := e.svc.GetProgram(ctx, e.barber, e.biz); err != nil || ok {
		t.Fatalf("no program yet: ok=%v err=%v", ok, err)
	}
	in := application.ProgramInput{StampsRequired: ptr(5), Active: ptr(true), Earn: all(), Reward: only(e.corte)}
	if _, err := e.svc.PutProgram(ctx, e.barber, e.biz, in); !errors.Is(err, identity.ErrForbidden) {
		t.Fatalf("a professional cannot configure it: %v", err)
	}
	if _, err := e.svc.PutProgram(ctx, e.ninja, e.biz, in); !errors.Is(err, identity.ErrNotFound) {
		t.Fatalf("another business's owner: %v", err)
	}
	p, err := e.svc.PutProgram(ctx, e.owner, e.biz, in)
	if err != nil {
		t.Fatal(err)
	}
	now := e.clk.Now()
	if p.StampsRequired != 5 || !p.Active || p.ActivatedAt == nil || !p.ActivatedAt.Equal(now) || p.EarnServiceIDs != nil ||
		!reflect.DeepEqual(p.RewardServiceIDs, []uuid.UUID{e.corte}) || !p.CreatedAt.Equal(now) {
		t.Errorf("created = %+v", p)
	}
	got, ok, err := e.svc.GetProgram(ctx, e.barber, e.biz)
	if err != nil || !ok || !reflect.DeepEqual(got, p) {
		t.Errorf("the staff reads it: %+v ok=%v err=%v", got, ok, err)
	}
	if len(e.store.Audit) != 1 || e.store.Audit[0].Action != application.AuditProgramCreated {
		t.Fatalf("audit = %+v", e.store.Audit)
	}

	// The same request changes nothing and is not audited again.
	e.clk.Advance(time.Hour)
	if _, err := e.svc.PutProgram(ctx, e.owner, e.biz, in); err != nil || len(e.store.Audit) != 1 {
		t.Fatalf("no-op: err=%v audit=%d", err, len(e.store.Audit))
	}

	// Pause it with another N: activatedAt cleared, the creation date kept.
	in.Active, in.StampsRequired, in.Earn = ptr(false), ptr(8), only(e.barba, e.corte)
	p2, err := e.svc.PutProgram(ctx, e.owner, e.biz, in)
	if err != nil {
		t.Fatal(err)
	}
	if p2.Active || p2.ActivatedAt != nil || p2.StampsRequired != 8 || len(p2.EarnServiceIDs) != 2 || !p2.CreatedAt.Equal(now) || !p2.UpdatedAt.Equal(e.clk.Now()) {
		t.Errorf("paused = %+v", p2)
	}
	last := e.store.Audit[len(e.store.Audit)-1]
	if last.Action != application.AuditProgramUpdated || last.Metadata["fields"] != "active,earnServiceIds,stampsRequired" {
		t.Errorf("update audit = %+v", last)
	}
}

func TestPutProgramValidation(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	_, err := e.svc.PutProgram(ctx, e.owner, e.biz, application.ProgramInput{})
	want := map[string]string{"stampsRequired": "REQUIRED", "active": "REQUIRED", "earnServiceIds": "REQUIRED", "rewardServiceIds": "REQUIRED"}
	if got := fieldCodes(t, err); !reflect.DeepEqual(got, want) {
		t.Errorf("empty = %v", got)
	}
	_, err = e.svc.PutProgram(ctx, e.owner, e.biz, application.ProgramInput{StampsRequired: ptr(1), Active: ptr(true), Earn: application.ServiceSet{Set: true, IDs: []uuid.UUID{}}, Reward: only(e.corte, e.corte)})
	want = map[string]string{"stampsRequired": "INVALID_STAMPS_REQUIRED", "earnServiceIds": "INVALID_SERVICES", "rewardServiceIds": "INVALID_SERVICES"}
	if got := fieldCodes(t, err); !reflect.DeepEqual(got, want) {
		t.Errorf("invalid = %v", got)
	}
	// A service of another business is not found.
	_, err = e.svc.PutProgram(ctx, e.owner, e.biz, application.ProgramInput{StampsRequired: ptr(5), Active: ptr(true), Earn: only(e.ajeno), Reward: all()})
	if got := fieldCodes(t, err); !reflect.DeepEqual(got, map[string]string{"earnServiceIds": "SERVICE_NOT_FOUND"}) {
		t.Errorf("foreign service = %v", got)
	}
	if len(e.store.Audit) != 0 {
		t.Errorf("nothing saved or audited: %+v", e.store.Audit)
	}
}
