//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/application/geotest"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/migrate"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

var pool *pgxpool.Pool

func TestMain(m *testing.M) {
	ctx := context.Background()
	c, err := pgtest.Start(ctx)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := func() int {
		defer c.Terminate()
		p, err := pgxpool.New(ctx, c.URL)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		defer p.Close()
		sqlDB := stdlib.OpenDBFromPool(p)
		defer sqlDB.Close()
		mg, err := migrate.New(sqlDB)
		if err == nil {
			_, err = mg.Up(ctx)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		pool = p
		return m.Run()
	}()
	os.Exit(code)
}

var admin = contract.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}

func newService() *application.Service {
	return application.NewService(postgres.NewStore(pool), geotest.Authorizer{}, nil, clock.System{})
}

func ptr[T any](v T) *T { return &v }

func TestSeedDataIsPresent(t *testing.T) {
	ctx := t.Context()
	svc := newService()
	cs, err := svc.ListCountries(ctx)
	if err != nil || len(cs) == 0 || cs[0].Code != "CO" || cs[0].DefaultCurrency != "COP" || cs[0].PhoneCode != "+57" {
		t.Fatalf("countries = %+v, %v", cs, err)
	}
	ds, err := svc.ListDivisions(ctx, "CO")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, d := range ds {
		got[d.Code] = d.Name
	}
	if got["CO-VAC"] != "Valle del Cauca" || got["CO-ANT"] != "Antioquia" || got["CO-DC"] != "Bogotá D.C." || got["CO-SAP"] != "San Andrés, Providencia y Santa Catalina" {
		t.Fatalf("divisions = %+v", ds)
	}
	// G1 (00057): every department and municipality of Colombia (DIVIPOLA), active, with its DANE
	// code; the cities of 00005 keep their identifiers.
	var divisions, municipalities, codes, centers int
	if err := pool.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM administrative_divisions WHERE country_code = 'CO' AND code IS NOT NULL AND active),
		(SELECT count(*) FROM cities WHERE code IS NOT NULL AND active AND time_zone = 'America/Bogota'),
		(SELECT count(DISTINCT code) FROM cities WHERE code ~ '^[0-9]{5}$'),
		(SELECT count(*) FROM cities WHERE code IS NOT NULL
		   AND center_latitude BETWEEN -4.3 AND 13.6 AND center_longitude BETWEEN -82 AND -66.8)`).
		Scan(&divisions, &municipalities, &codes, &centers); err != nil {
		t.Fatal(err)
	}
	if divisions != 33 || municipalities != 1122 || codes != 1122 || centers != 1122 {
		t.Errorf("divisions %d, municipalities %d, DANE codes %d, centers in Colombia %d; want 33 and 1122", divisions, municipalities, codes, centers)
	}
	for div, want := range map[uuid.UUID]struct {
		n     int
		seeds map[string]string // name → DANE code
	}{
		geotest.ValleID:     {42, map[string]string{"Cali": "76001", "Yumbo": "76892"}},
		geotest.AntioquiaID: {125, map[string]string{"Medellín": "05001", "Itagüí": "05360"}},
	} {
		cities, err := svc.ListCities(ctx, div)
		if err != nil || len(cities) != want.n {
			t.Fatalf("cities of %s = %d, %v; want %d", div, len(cities), err, want.n)
		}
		for _, c := range cities {
			if c.TimeZone != "America/Bogota" || !c.Active {
				t.Errorf("city %+v, want active in America/Bogota", c)
			}
			if _, err := domain.ParseTimeZone(c.TimeZone); err != nil {
				t.Errorf("seed time zone %q invalid: %v", c.TimeZone, err)
			}
		}
	}
	for id, code := range map[uuid.UUID]string{
		pgtestCali: "76001", pgtestYumbo: "76892", pgtestMedellin: "05001", pgtestItagui: "05360",
	} {
		var got string
		if err := pool.QueryRow(ctx, `SELECT code FROM cities WHERE id = $1`, id).Scan(&got); err != nil || got != code {
			t.Errorf("city %s code = %q %v, want %s (00005 identifier kept)", id, got, err, code)
		}
	}
	// P-18: the cities of 00005 keep their centers inside their urban area.
	boxes := map[string][4]float64{ // min lat, max lat, min lng, max lng
		"Cali": {3.33, 3.50, -76.60, -76.46}, "Yumbo": {3.54, 3.62, -76.53, -76.47},
		"Medellín": {6.17, 6.32, -75.65, -75.53}, "Itagüí": {6.15, 6.19, -75.64, -75.59},
	}
	for _, div := range []uuid.UUID{geotest.ValleID, geotest.AntioquiaID} {
		cities, _ := svc.ListCities(ctx, div)
		for _, c := range cities {
			b, ok := boxes[c.Name]
			if !ok {
				continue
			}
			if c.Center == nil || c.Center.Latitude < b[0] || c.Center.Latitude > b[1] || c.Center.Longitude < b[2] || c.Center.Longitude > b[3] {
				t.Errorf("center of %s = %+v, want inside %v", c.Name, c.Center, b)
			}
		}
	}
}

// The cities of migration 00005.
var (
	pgtestCali     = uuid.MustParse("01a20aae-7e5d-73d7-b7d3-a11c5afb9655")
	pgtestYumbo    = uuid.MustParse("01a20aae-7e5f-7d08-843b-f2502126e8d7")
	pgtestMedellin = uuid.MustParse("01a20aae-7e61-7c3f-898e-2a023921bf54")
	pgtestItagui   = uuid.MustParse("01a20aae-7e63-7700-a138-6ae738ef0f2f")
)

func TestWritesConflictsAndAuditOnPostgres(t *testing.T) {
	ctx := t.Context()
	svc := newService()
	name := "Cauca " + uuid.NewString()[:8]

	d, err := svc.CreateDivision(ctx, admin, application.DivisionInput{CountryCode: "CO", Name: name, Type: "DEPARTMENT"})
	if err != nil {
		t.Fatal(err)
	}
	c, err := svc.CreateCity(ctx, admin, application.CityInput{DivisionID: d.ID, Name: "Popayán", TimeZone: "America/Bogota"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateCity(ctx, admin, c.ID, application.CityPatch{TimeZone: ptr("UTC"), Active: ptr(false)}); err != nil {
		t.Fatal(err)
	}

	// Unique indexes (case-insensitive names, ISO codes) surface as ErrConflict.
	if _, err := svc.CreateDivision(ctx, admin, application.DivisionInput{CountryCode: "CO", Name: "valle DEL cauca", Type: "DEPARTMENT"}); !errors.Is(err, application.ErrConflict) {
		t.Errorf("duplicate division name err = %v", err)
	}
	if _, err := svc.UpdateDivision(ctx, admin, d.ID, application.DivisionPatch{Code: ptr("CO-VAC")}); !errors.Is(err, application.ErrConflict) {
		t.Errorf("duplicate division code err = %v", err)
	}
	if _, err := svc.CreateCity(ctx, admin, application.CityInput{DivisionID: geotest.ValleID, Name: "CALI", TimeZone: "America/Bogota"}); !errors.Is(err, application.ErrConflict) {
		t.Errorf("duplicate city err = %v", err)
	}
	if _, err := svc.CreateCountry(ctx, admin, application.CountryInput{Code: "CO", Name: "x", PhoneCode: "+57", DefaultCurrency: "COP"}); !errors.Is(err, application.ErrConflict) {
		t.Errorf("duplicate country err = %v", err)
	}

	// Each successful write left exactly one audit row with the admin as actor.
	rows, err := pool.Query(ctx, `SELECT action, resource_id, metadata->>'fields' FROM audit_log
		WHERE actor_user_id = $1 AND resource_id IN ($2, $3) ORDER BY occurred_at, id`, admin.UserID, d.ID.String(), c.ID.String())
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var action, id string
		var fields *string
		if err := rows.Scan(&action, &id, &fields); err != nil {
			t.Fatal(err)
		}
		if fields != nil {
			action += "[" + *fields + "]"
		}
		got = append(got, action)
	}
	want := []string{application.AuditDivisionCreated, application.AuditCityCreated, application.AuditCityUpdated + "[active,timeZone]"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("audit = %v, want %v", got, want)
	}
}

// failingAuditStore makes AppendAudit fail so the write must roll back with it.
type failingAuditStore struct{ *postgres.Store }

func (s failingAuditStore) WithinTx(ctx context.Context, fn func(application.Tx) error) error {
	return s.Store.WithinTx(ctx, func(tx application.Tx) error { return fn(failingAuditTx{tx}) })
}

type failingAuditTx struct{ application.Tx }

func (failingAuditTx) AppendAudit(context.Context, *audit.Entry) error {
	return errors.New("audit unavailable")
}

func TestWriteRollsBackWhenAuditFails(t *testing.T) {
	ctx := t.Context()
	svc := application.NewService(failingAuditStore{postgres.NewStore(pool)}, geotest.Authorizer{}, nil, clock.NewFixed(time.Now()))
	name := "Rollback " + uuid.NewString()[:8]
	if _, err := svc.CreateDivision(ctx, admin, application.DivisionInput{CountryCode: "CO", Name: name, Type: "REGION"}); err == nil {
		t.Fatal("expected the audit failure to fail the write")
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM administrative_divisions WHERE name = $1`, name).Scan(&n); err != nil || n != 0 {
		t.Errorf("division persisted without its audit entry: n=%d err=%v", n, err)
	}
}

func TestSchemaConstraintsBackTheDomain(t *testing.T) {
	ctx := t.Context()
	for name, q := range map[string]string{
		"lower-case country":          `INSERT INTO countries VALUES ('co', 'x', '+57', 'COP', true, now(), now())`,
		"bad phone code":              `INSERT INTO countries VALUES ('ZZ', 'x', '57', 'COP', true, now(), now())`,
		"division code of other land": `INSERT INTO administrative_divisions VALUES (gen_random_uuid(), 'CO', 'MX-JAL', 'x', 'STATE', true, now(), now())`,
		"unknown division type":       `INSERT INTO administrative_divisions VALUES (gen_random_uuid(), 'CO', NULL, 'x', 'COUNTY', true, now(), now())`,
		"city of unknown division":    `INSERT INTO cities VALUES (gen_random_uuid(), gen_random_uuid(), 'x', 'UTC', true, now(), now())`,
		"empty city name":             `INSERT INTO cities VALUES (gen_random_uuid(), '01a20aae-7e56-796c-9de9-5409ce51e7d4', '', 'UTC', true, now(), now())`,
		"center without longitude":    `UPDATE cities SET center_longitude = NULL WHERE name = 'Cali'`,
		"center out of range":         `UPDATE cities SET center_latitude = 91 WHERE name = 'Cali'`,
	} {
		if _, err := pool.Exec(ctx, q); err == nil {
			t.Errorf("%s: accepted by the schema", name)
		}
	}
}

// P-18: the center goes through the store (set, read back, removed).
func TestCityCenterOnPostgres(t *testing.T) {
	ctx := t.Context()
	svc := newService()
	d, err := svc.CreateDivision(ctx, admin, application.DivisionInput{CountryCode: "CO", Name: "Cauca " + uuid.NewString()[:8], Type: "DEPARTMENT"})
	if err != nil {
		t.Fatal(err)
	}
	center := &domain.Point{Latitude: 2.4448, Longitude: -76.6147}
	c, err := svc.CreateCity(ctx, admin, application.CityInput{DivisionID: d.ID, Name: "Popayán", TimeZone: "America/Bogota", Center: center})
	if err != nil {
		t.Fatal(err)
	}
	cities, err := svc.AdminListCities(ctx, admin, d.ID)
	if err != nil || len(cities) != 1 || cities[0].Center == nil || *cities[0].Center != *center {
		t.Fatalf("read back = %+v, %v", cities, err)
	}
	if _, err := svc.UpdateCity(ctx, admin, c.ID, application.CityPatch{SetCenter: true}); err != nil {
		t.Fatal(err)
	}
	if cities, _ := svc.AdminListCities(ctx, admin, d.ID); len(cities) != 1 || cities[0].Center != nil {
		t.Errorf("after removing = %+v", cities)
	}
}
