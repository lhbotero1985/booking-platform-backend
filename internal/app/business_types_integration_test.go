//go:build integration

package app

import (
	"slices"
	"testing"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

// TestBusinessTypesOnPostgres (2026-11-28): the seeded list, the types of a business through the
// real SQL (order kept, names joined, inactive ones hidden), the search filter (GIN index) and
// the constraints.
func TestBusinessTypesOnPostgres(t *testing.T) {
	ctx := t.Context()
	w := newBookingWorld(t)
	adminID, _ := activeUser(t, w.pool, "ACTIVE")
	admin := identitycontract.Principal{UserID: adminID, IsPlatformAdmin: true}

	active, err := w.bizSvc.ActiveBusinessTypes(ctx)
	if err != nil || len(active) != 16 || active[0].Key != "barberia" || active[2].Name != "Uñas (manos y pies)" || active[9].Key != "tatuajes-piercing" || active[11].Key != "medicina-estetica" || active[15].Key != "nutricion" {
		t.Fatalf("seeded list: %+v %v", active, err)
	}
	keys := func() []string {
		b, err := w.bizSvc.GetPublic(ctx, w.slug)
		if err != nil {
			t.Fatal(err)
		}
		out := []string{}
		for _, ty := range b.Types() {
			out = append(out, ty.Key)
		}
		return out
	}
	if got := keys(); !slices.Equal(got, []string{"barberia"}) {
		t.Errorf("created with: %v", got)
	}
	listed := func(typ string) bool {
		items, _, err := w.bizSvc.SearchPublic(ctx, bizapp.SearchQuery{CityID: w.cityID(t), Type: typ})
		if err != nil {
			t.Fatal(err)
		}
		for _, b := range items {
			if b.ID() == w.biz {
				return true
			}
		}
		return false
	}
	if !listed("barberia") || listed("spa") || listed("panaderia") || !listed("") {
		t.Errorf("filter before: barberia %v spa %v", listed("barberia"), listed("spa"))
	}
	types := []string{"spa", "unas", "barberia"}
	if _, err := w.bizSvc.UpdateBusiness(ctx, w.owner, w.biz, bizapp.UpdateInput{Types: &types}); err != nil {
		t.Fatal(err)
	}
	if got := keys(); !slices.Equal(got, types) {
		t.Errorf("order kept: %v", got)
	}
	if !listed("spa") || !listed("unas") {
		t.Error("filter after the change")
	}

	off, on := false, true
	if _, err := w.bizSvc.UpdateBusinessType(ctx, admin, "spa", bizapp.BusinessTypePatch{Active: &off}); err != nil {
		t.Fatal(err)
	}
	if got := keys(); !slices.Equal(got, []string{"unas", "barberia"}) || listed("spa") {
		t.Errorf("inactive spa: %v, listed %v", got, listed("spa"))
	}
	if n := count(t, w.pool, `SELECT count(*) FROM businesses WHERE id = $1 AND type_keys = ARRAY['spa','unas','barberia']`, w.biz); n != 1 {
		t.Error("the business keeps the inactive type")
	}
	if _, err := w.bizSvc.UpdateBusinessType(ctx, admin, "spa", bizapp.BusinessTypePatch{Active: &on}); err != nil {
		t.Fatal(err)
	}
	if got := keys(); !slices.Equal(got, types) {
		t.Errorf("reactivated: %v", got)
	}
	if _, err := w.bizSvc.CreateBusinessType(ctx, admin, bizapp.BusinessTypeInput{Key: "podologia", Name: "Podología", SortOrder: 35}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.bizSvc.CreateBusinessType(ctx, admin, bizapp.BusinessTypeInput{Key: "otro-spa", Name: "SPA"}); err == nil {
		t.Error("a name taken in another case accepted")
	}
	if all, _ := w.bizSvc.AllBusinessTypes(ctx, admin); len(all) != 17 || all[3].Key != "podologia" {
		t.Errorf("admin list: %+v", all)
	}

	// The constraints are the safety net.
	for name, q := range map[string]string{
		"four types":        `UPDATE businesses SET type_keys = ARRAY['spa','unas','barberia','masajes'] WHERE id = $1`,
		"a malformed key":   `INSERT INTO business_types (key, name, created_at, updated_at) SELECT 'Mala Clave', 'Mala', now(), now() WHERE $1::uuid IS NOT NULL`,
		"sort out of range": `UPDATE business_types SET sort_order = 5000 WHERE key = 'spa' AND $1::uuid IS NOT NULL`,
	} {
		if _, err := w.pool.Exec(ctx, q, w.biz); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// A business created before the types has none (and is still searchable without a filter).
	if _, err := w.pool.Exec(ctx, `UPDATE businesses SET type_keys = '{}' WHERE id = $1`, w.biz); err != nil {
		t.Fatal(err)
	}
	if got := keys(); len(got) != 0 || !listed("") || listed("barberia") {
		t.Errorf("without types: %v", got)
	}
}

// cityID is the city of the world's business.
func (w bookingWorld) cityID(t *testing.T) (id [16]byte) {
	t.Helper()
	if err := w.pool.QueryRow(t.Context(), `SELECT city_id FROM businesses WHERE id = $1`, w.biz).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
