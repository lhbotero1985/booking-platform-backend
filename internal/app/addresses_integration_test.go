//go:build integration

package app

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"testing"

	"github.com/google/uuid"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestAddressesOnPostgres (ADR-0030): the indexes (one HOME, one WORK, one default) and CHECKs
// of customer_addresses, the default moves and the cascade with the account.
func TestAddressesOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	store := idpg.NewStore(pool, nil)
	identity := idapp.NewService(idapp.Deps{
		Store: store, Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	identity.SetAddresses(store)
	s := func(v string) *string { return &v }
	f := func(v float64) *float64 { return &v }
	anaID, _ := activeUser(t, pool, "ACTIVE")
	bobID, _ := activeUser(t, pool, "ACTIVE")
	ana, bob := identitycontract.Principal{UserID: anaID}, identitycontract.Principal{UserID: bobID}

	home, err := identity.CreateAddress(ctx, ana, idapp.AddressInput{Kind: s("HOME"), Line: s("Calle 5 # 38-25"), Latitude: f(3.4516), Longitude: f(-76.532), PlaceID: s("ChIJ-casa")})
	if err != nil || !home.IsDefault {
		t.Fatalf("home: %+v %v", home, err)
	}
	work, err := identity.CreateAddress(ctx, ana, idapp.AddressInput{Kind: s("WORK"), Line: s("Av. 6N"), Latitude: f(3.46), Longitude: f(-76.53)})
	if err != nil || work.IsDefault {
		t.Fatalf("work: %+v %v", work, err)
	}
	// The unique indexes answer as ADDRESS_KIND_TAKEN (insert and kind change).
	if _, err := identity.CreateAddress(ctx, ana, idapp.AddressInput{Kind: s("HOME"), Line: s("Otra"), Latitude: f(3), Longitude: f(-76)}); !errors.Is(err, idapp.ErrAddressKindTaken) {
		t.Errorf("second HOME: %v", err)
	}
	if _, err := identity.UpdateAddress(ctx, ana, work.ID, idapp.AddressInput{Kind: s("HOME")}); !errors.Is(err, idapp.ErrAddressKindTaken) {
		t.Errorf("WORK to HOME: %v", err)
	}
	// Bob may have his own HOME.
	if _, err := identity.CreateAddress(ctx, bob, idapp.AddressInput{Kind: s("HOME"), Line: s("Calle de Bob"), Latitude: f(4.6), Longitude: f(-74.1)}); err != nil {
		t.Errorf("bob's HOME: %v", err)
	}
	if _, err := identity.SetDefaultAddress(ctx, ana, work.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM customer_addresses WHERE user_id = $1 AND is_default`, anaID); n != 1 {
		t.Errorf("defaults = %d", n)
	}
	if err := identity.DeleteAddress(ctx, ana, work.ID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM customer_addresses WHERE id = $1 AND is_default`, home.ID); n != 1 {
		t.Error("the HOME did not become the default")
	}
	if _, err := identity.UpdateAddress(ctx, bob, home.ID, idapp.AddressInput{Line: s("mía")}); !errors.Is(err, idapp.ErrNotFound) {
		t.Errorf("bob updates ana's: %v", err)
	}
	// Up to 10 (the HOME and 9 more).
	for i := range 9 {
		if _, err := identity.CreateAddress(ctx, ana, idapp.AddressInput{Kind: s("OTHER"), Label: s(fmt.Sprintf("Lugar %d", i)), Line: s("Calle"), Latitude: f(3.4), Longitude: f(-76.5)}); err != nil {
			t.Fatalf("other %d: %v", i, err)
		}
	}
	if _, err := identity.CreateAddress(ctx, ana, idapp.AddressInput{Kind: s("OTHER"), Label: s("Once"), Line: s("Calle"), Latitude: f(3.4), Longitude: f(-76.5)}); !errors.Is(err, idapp.ErrAddressLimit) {
		t.Errorf("11th: %v", err)
	}
	// The CHECKs back the domain rules.
	for name, q := range map[string]string{
		"label on HOME":  `INSERT INTO customer_addresses (id, user_id, kind, label, address_line, latitude, longitude, created_at, updated_at) VALUES ($1, $2, 'WORK', 'x', 'C', 3, -76, now(), now())`,
		"OTHER no label": `INSERT INTO customer_addresses (id, user_id, kind, address_line, latitude, longitude, created_at, updated_at) VALUES ($1, $2, 'OTHER', 'C', 3, -76, now(), now())`,
		"latitude 91":    `INSERT INTO customer_addresses (id, user_id, kind, address_line, latitude, longitude, created_at, updated_at) VALUES ($1, $2, 'WORK', 'C', 91, -76, now(), now())`,
		"unknown kind":   `INSERT INTO customer_addresses (id, user_id, kind, address_line, latitude, longitude, created_at, updated_at) VALUES ($1, $2, 'CASA', 'C', 3, -76, now(), now())`,
		"empty place id": `INSERT INTO customer_addresses (id, user_id, kind, address_line, latitude, longitude, place_id, created_at, updated_at) VALUES ($1, $2, 'WORK', 'C', 3, -76, '', now(), now())`,
		"second default": `INSERT INTO customer_addresses (id, user_id, kind, address_line, latitude, longitude, is_default, created_at, updated_at) VALUES ($1, $2, 'WORK', 'C', 3, -76, true, now(), now())`,
	} {
		if _, err := pool.Exec(ctx, q, uuid.Must(uuid.NewV7()), anaID); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	// Deleted with the account.
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, bobID); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM customer_addresses WHERE user_id = $1`, bobID); n != 0 {
		t.Errorf("bob's addresses left: %d", n)
	}
}

// TestNearSearchOnPostgres (ADR-0030): ST_DWithin / ST_Distance on the GiST index, nearest
// first, pages by (distance, id), businesses without coordinates never near.
func TestNearSearchOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), NewSubscriptionsService(pool, identity))
	const lng = -76.532
	f := func(v float64) *float64 { return &v }
	for _, b := range []struct {
		name string
		lat  *float64
	}{{"Media", f(3.4696)}, {"Cerca", f(3.4525)}, {"Lejos", f(3.6316)}, {"Gemela A", f(3.4606)}, {"Gemela B", f(3.4606)}, {"Sin ubicación", nil}} {
		userID, _ := activeUser(t, pool, "ACTIVE")
		in := bizapp.BusinessInput{Types: []string{"barberia"}, Name: b.name, ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1"}
		if b.lat != nil {
			in.Latitude, in.Longitude = b.lat, f(lng)
		}
		if _, err := biz.CreateOwnBusiness(ctx, identitycontract.Principal{UserID: userID}, in); err != nil {
			t.Fatalf("%s: %v", b.name, err)
		}
	}
	search := func(q bizapp.SearchQuery) ([]string, []float64) {
		t.Helper()
		var names []string
		var dists []float64
		for pages := 0; ; pages++ {
			hits, next, err := biz.SearchHits(ctx, q)
			if err != nil || pages > 10 {
				t.Fatalf("search %+v: %v", q, err)
			}
			for _, h := range hits {
				names, dists = append(names, h.Business.Name()), append(dists, h.Distance)
			}
			if next == "" {
				return names, dists
			}
			q.Cursor = next
		}
	}
	point := bizapp.SearchQuery{Latitude: f(3.4516), Longitude: f(lng)}
	names, dists := search(point)
	// The twins are at the same distance: the id breaks the tie, in creation order (UUIDv7).
	if got := fmt.Sprint(names); got != "[Cerca Gemela A Gemela B Media]" {
		t.Errorf("10 km = %s", got)
	}
	if dists[0] < 90 || dists[0] > 110 || dists[3] < 1950 || dists[3] > 2050 {
		t.Errorf("distances = %v", dists)
	}
	paged := point
	paged.Limit = 1
	if got, _ := search(paged); fmt.Sprint(got) != fmt.Sprint(names) {
		t.Errorf("pages of one = %v, want %v", got, names)
	}
	wide := point
	wide.RadiusKm, wide.Limit = 25, 2
	if got, _ := search(wide); fmt.Sprint(got) != "[Cerca Gemela A Gemela B Media Lejos]" {
		t.Errorf("25 km = %v", got)
	}
	named := point
	named.Text = "gemela"
	if got, _ := search(named); fmt.Sprint(got) != "[Gemela A Gemela B]" {
		t.Errorf("named = %v", got)
	}
}
