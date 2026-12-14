package application_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application/biztest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

func keys(types []domain.TypeRef) []string {
	out := []string{}
	for _, t := range types {
		out = append(out, t.Key)
	}
	return out
}

// TestBusinessTypesOnCreation: 1 to 3 active types, no repeats, the main one first; part of the
// Idempotency-Key fingerprint.
func TestBusinessTypesOnCreation(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	for name, c := range map[string]struct {
		types []string
		code  string
	}{
		"none":      {nil, application.CodeRequired},
		"empty":     {[]string{}, application.CodeRequired},
		"four":      {[]string{"barberia", "spa", "unas", "masajes"}, application.CodeTooManyTypes},
		"repeated":  {[]string{"spa", "spa"}, application.CodeDuplicateType},
		"unknown":   {[]string{"panaderia"}, application.CodeUnknownType},
		"malformed": {[]string{"Barbería"}, application.CodeUnknownType},
	} {
		in := validBusiness()
		in.Types = c.types
		_, err := e.svc.CreateOwnBusiness(ctx, identity.Principal{UserID: uuid.Must(uuid.NewV7())}, in)
		if got := fieldCodes(t, err)["types"]; got != c.code {
			t.Errorf("%s: %q, want %q", name, got, c.code)
		}
	}
	in := validBusiness()
	in.Types = []string{"unas", " spa ", "barberia"}
	b, err := e.svc.CreateOwnBusiness(ctx, identity.Principal{UserID: uuid.Must(uuid.NewV7())}, in)
	if err != nil || !slices.Equal(keys(b.Types()), []string{"unas", "spa", "barberia"}) || b.Types()[0].Name != "Uñas (manos y pies)" {
		t.Fatalf("created: %+v %v", b.Types(), err)
	}
	if again, _ := e.svc.GetBusiness(ctx, admin, b.ID()); !slices.Equal(keys(again.Types()), []string{"unas", "spa", "barberia"}) {
		t.Errorf("stored order: %+v", again.Types())
	}
	// The admin's path requires them too.
	ci := validInput()
	ci.Types = nil
	if _, err := e.svc.CreateBusiness(ctx, admin, ci); fieldCodes(t, err)["types"] != application.CodeRequired {
		t.Errorf("admin without types: %v", err)
	}
	// The same key with other types is another request.
	owner := identity.Principal{UserID: uuid.Must(uuid.NewV7())}
	k := validBusiness()
	k.Name, k.IdempotencyKey = "Spa Uno", "tipos-0001"
	if _, err := e.svc.CreateOwnBusiness(ctx, owner, k); err != nil {
		t.Fatal(err)
	}
	k.Types = []string{"spa"}
	if _, err := e.svc.CreateOwnBusiness(ctx, owner, k); !errors.Is(err, application.ErrIdempotencyKeyReused) {
		t.Errorf("same key, other types: %v", err)
	}
}

// TestBusinessTypesUpdateAndList: the OWNER changes them; the administrator manages the list;
// an inactive type cannot be chosen and leaves the views and the filter until it is reactivated.
func TestBusinessTypesUpdateAndList(t *testing.T) {
	ctx := context.Background()
	store := biztest.NewStore()
	owner, barber := identity.Principal{UserID: uuid.Must(uuid.NewV7())}, identity.Principal{UserID: uuid.Must(uuid.NewV7())}
	az := biztest.Authorizer{Memberships: map[uuid.UUID][]identity.Membership{}}
	ent := &biztest.Entitlements{IDs: map[uuid.UUID]bool{}}
	svc := application.NewService(application.Deps{
		Store: store, Authz: az, Members: &biztest.Members{}, Owners: &biztest.Owners{}, Trials: &biztest.Trials{},
		Summaries: biztest.Summaries{}, Entitlements: ent, Places: biztest.Places{cali: caliCity},
		Clock: clock.NewFixed(time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)),
	})
	b, err := svc.CreateOwnBusiness(ctx, owner, validBusiness())
	if err != nil {
		t.Fatal(err)
	}
	other := validBusiness()
	other.Name, other.Types = "Spa Zen", []string{"spa", "masajes"}
	o, err := svc.CreateOwnBusiness(ctx, identity.Principal{UserID: uuid.Must(uuid.NewV7())}, other)
	if err != nil {
		t.Fatal(err)
	}
	ent.IDs[b.ID()], ent.IDs[o.ID()] = true, true
	az.Memberships[owner.UserID] = []identity.Membership{{BusinessID: b.ID(), Role: identity.RoleOwner}}
	az.Memberships[barber.UserID] = []identity.Membership{{BusinessID: b.ID(), Role: identity.RoleProfessional}}

	two := []string{"peluqueria", "barberia"}
	if _, err := svc.UpdateBusiness(ctx, barber, b.ID(), application.UpdateInput{Types: &two}); !errors.Is(err, authz.ErrForbidden) {
		t.Errorf("a professional changes them: %v", err)
	}
	none := []string{}
	if _, err := svc.UpdateBusiness(ctx, owner, b.ID(), application.UpdateInput{Types: &none}); fieldCodes(t, err)["types"] != application.CodeRequired {
		t.Errorf("removing every type: %v", err)
	}
	bad := "x"
	_, err = svc.UpdateBusiness(ctx, owner, b.ID(), application.UpdateInput{Types: &none, Name: &bad})
	if codes := fieldCodes(t, err); codes["types"] == "" || codes["name"] == "" {
		t.Errorf("both errors together: %v", codes)
	}
	u, err := svc.UpdateBusiness(ctx, owner, b.ID(), application.UpdateInput{Types: &two})
	if err != nil || !slices.Equal(keys(u.Types()), two) {
		t.Fatalf("update: %+v %v", u.Types(), err)
	}
	n := len(store.AuditActions())
	if _, err := svc.UpdateBusiness(ctx, owner, b.ID(), application.UpdateInput{Types: &two}); err != nil || len(store.AuditActions()) != n {
		t.Errorf("the same types again is a no-op: %v", err)
	}

	// The filter of the search.
	search := func(typ string) []string {
		items, _, err := svc.SearchPublic(ctx, application.SearchQuery{CityID: cali, Type: typ})
		if err != nil {
			t.Fatalf("search %q: %v", typ, err)
		}
		out := []string{}
		for _, it := range items {
			out = append(out, it.Name())
		}
		return out
	}
	if got := search("barberia"); !slices.Equal(got, []string{"Barbería El Paisa"}) {
		t.Errorf("barberia: %v", got)
	}
	if got := search("masajes"); !slices.Equal(got, []string{"Spa Zen"}) {
		t.Errorf("masajes: %v", got)
	}
	if got := search("panaderia"); len(got) != 0 {
		t.Errorf("unknown type: %v", got)
	}
	if got := search(""); len(got) != 2 {
		t.Errorf("no filter: %v", got)
	}
	if _, _, err := svc.SearchPublic(ctx, application.SearchQuery{CityID: cali, Type: "Spa!"}); fieldCodes(t, err)["type"] != application.CodeInvalidType {
		t.Errorf("malformed type: %v", err)
	}

	// The list: public (active) and the administrator's.
	if _, err := svc.AllBusinessTypes(ctx, owner); !errors.Is(err, authz.ErrForbidden) {
		t.Errorf("an owner reads the admin list: %v", err)
	}
	if _, err := svc.CreateBusinessType(ctx, owner, application.BusinessTypeInput{Key: "x1", Name: "Xx"}); !errors.Is(err, authz.ErrForbidden) {
		t.Errorf("an owner creates a type: %v", err)
	}
	if _, err := svc.CreateBusinessType(ctx, admin, application.BusinessTypeInput{Key: "Bad Key", Name: "x", SortOrder: 5000}); len(fieldCodes(t, err)) != 3 {
		t.Errorf("invalid type: %v", err)
	}
	if _, err := svc.CreateBusinessType(ctx, admin, application.BusinessTypeInput{Key: "spa", Name: "Otro spa"}); !errors.Is(err, application.ErrTypeExists) {
		t.Errorf("taken key: %v", err)
	}
	if _, err := svc.CreateBusinessType(ctx, admin, application.BusinessTypeInput{Key: "spa-2", Name: "SPA"}); !errors.Is(err, application.ErrTypeExists) {
		t.Errorf("taken name (any case): %v", err)
	}
	nt, err := svc.CreateBusinessType(ctx, admin, application.BusinessTypeInput{Key: "podologia", Name: "  Podología  ", SortOrder: 35})
	if err != nil || nt.Name != "Podología" || !nt.Active {
		t.Fatalf("create type: %+v %v", nt, err)
	}
	active, _ := svc.ActiveBusinessTypes(ctx)
	if len(active) != 11 || active[0].Key != "barberia" || active[3].Key != "podologia" {
		t.Errorf("active list: %v", active)
	}

	// Deactivating "barberia": not choosable, out of the views and the filter; back when reactivated.
	off, on := false, true
	if _, err := svc.UpdateBusinessType(ctx, admin, "barberia", application.BusinessTypePatch{Active: &off}); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.GetPublic(ctx, string(b.Slug())); !slices.Equal(keys(got.Types()), []string{"peluqueria"}) {
		t.Errorf("view without the inactive type: %+v", got.Types())
	}
	if got := search("barberia"); len(got) != 0 {
		t.Errorf("filter by an inactive type: %v", got)
	}
	in := validBusiness()
	if _, err := svc.CreateOwnBusiness(ctx, identity.Principal{UserID: uuid.Must(uuid.NewV7())}, in); fieldCodes(t, err)["types"] != application.CodeUnknownType {
		t.Errorf("choosing an inactive type: %v", err)
	}
	if all, _ := svc.AllBusinessTypes(ctx, admin); len(all) != 11 {
		t.Errorf("admin list keeps the inactive one: %d", len(all))
	}
	if _, err := svc.UpdateBusinessType(ctx, admin, "barberia", application.BusinessTypePatch{Active: &on}); err != nil {
		t.Fatal(err)
	}
	if got, _ := svc.GetPublic(ctx, string(b.Slug())); !slices.Equal(keys(got.Types()), two) {
		t.Errorf("reactivated: %+v", got.Types())
	}
	newName := "Barbería clásica"
	if r, err := svc.UpdateBusinessType(ctx, admin, "barberia", application.BusinessTypePatch{Name: &newName}); err != nil || r.Name != newName {
		t.Errorf("rename: %+v %v", r, err)
	}
	if _, err := svc.UpdateBusinessType(ctx, admin, "no-existe", application.BusinessTypePatch{Active: &on}); !errors.Is(err, application.ErrNotFound) {
		t.Errorf("unknown key: %v", err)
	}
	if countActions(store.AuditActions(), application.AuditBusinessTypeUpdated) != 3 || countActions(store.AuditActions(), application.AuditBusinessTypeCreated) != 1 {
		t.Errorf("audit: %v", store.AuditActions())
	}
}
