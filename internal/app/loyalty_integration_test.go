//go:build integration

package app

import (
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	catapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/application"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	loyaltyapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestLoyaltyProgramOnPostgres (FID-1, ADR-0043): the program and its lists round-trip, a paused
// program clears activated_at, another business's services are refused (by the catalog and by the
// foreign key), the CHECK constraints hold and every change is audited.
func TestLoyaltyProgramOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), NewSubscriptionsService(pool, identity))
	catalog := NewCatalogService(pool, identity, biz, NewProfessionalsService(pool, identity))
	loyalty := NewLoyaltyService(pool, identity, catalog, nil, biz) // the program only: no customers
	newBiz := func(name string) (identitycontract.Principal, uuid.UUID) {
		id, _ := activeUser(t, pool, "ACTIVE")
		p := identitycontract.Principal{UserID: id}
		b, err := biz.CreateOwnBusiness(ctx, p, bizapp.BusinessInput{Types: []string{"barberia"}, Name: name, ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1"})
		if err != nil {
			t.Fatal(err)
		}
		return p, b.ID()
	}
	newService := func(p identitycontract.Principal, b uuid.UUID, name string) uuid.UUID {
		s, err := catalog.CreateService(ctx, p, b, catapp.ServiceInput{Name: name, DurationMinutes: ptrTo(30), PriceMinor: ptrTo(int64(2_500_000))})
		if err != nil {
			t.Fatal(err)
		}
		return s.ID
	}
	owner, b := newBiz("Barbería Sellos")
	corte, barba := newService(owner, b, "Corte"), newService(owner, b, "Barba")
	other, b2 := newBiz("Otra Barbería")
	ajeno := newService(other, b2, "Corte")

	if _, ok, err := loyalty.GetProgram(ctx, owner, b); err != nil || ok {
		t.Fatalf("no program yet: ok=%v err=%v", ok, err)
	}
	created, err := loyalty.PutProgram(ctx, owner, b, loyaltyapp.ProgramInput{
		StampsRequired: ptrTo(5), Active: ptrTo(true), Earn: loyaltyapp.ServiceSet{Set: true}, Reward: loyaltyapp.ServiceSet{Set: true, IDs: []uuid.UUID{corte}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err := loyalty.GetProgram(ctx, owner, b)
	if err != nil || !ok || got.StampsRequired != 5 || !got.Active || got.ActivatedAt == nil || got.EarnServiceIDs != nil ||
		!slices.Equal(got.RewardServiceIDs, []uuid.UUID{corte}) || !got.CreatedAt.Equal(created.CreatedAt.Truncate(time.Microsecond)) {
		t.Fatalf("read back = %+v ok=%v err=%v", got, ok, err)
	}

	// Paused, both lists: the earn list holds both services, the reward list is every service.
	if _, err := loyalty.PutProgram(ctx, owner, b, loyaltyapp.ProgramInput{
		StampsRequired: ptrTo(10), Active: ptrTo(false), Earn: loyaltyapp.ServiceSet{Set: true, IDs: []uuid.UUID{barba, corte}}, Reward: loyaltyapp.ServiceSet{Set: true},
	}); err != nil {
		t.Fatal(err)
	}
	got, _, _ = loyalty.GetProgram(ctx, owner, b)
	if got.Active || got.ActivatedAt != nil || got.StampsRequired != 10 || len(got.EarnServiceIDs) != 2 || got.RewardServiceIDs != nil {
		t.Errorf("paused = %+v", got)
	}

	// Another business's service: refused by the catalog check.
	_, err = loyalty.PutProgram(ctx, owner, b, loyaltyapp.ProgramInput{
		StampsRequired: ptrTo(5), Active: ptrTo(true), Earn: loyaltyapp.ServiceSet{Set: true, IDs: []uuid.UUID{ajeno}}, Reward: loyaltyapp.ServiceSet{Set: true},
	})
	var verr *loyaltyapp.ValidationError
	if !errors.As(err, &verr) || verr.Fields[0].Code != loyaltyapp.CodeUnknownService {
		t.Errorf("foreign service: %v", err)
	}

	// The database refuses it too (composite foreign key), and an out-of-range N.
	var pgErr *pgconn.PgError
	_, err = pool.Exec(ctx, `INSERT INTO loyalty_program_services (business_id, kind, service_id) VALUES ($1, 'EARN', $2)`, b, ajeno)
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "loyalty_program_services_service_fk" {
		t.Errorf("foreign key: %v", err)
	}
	_, err = pool.Exec(ctx, `UPDATE loyalty_programs SET stamps_required = 51 WHERE business_id = $1`, b)
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "loyalty_programs_stamps_range" {
		t.Errorf("stamps range: %v", err)
	}
	_, err = pool.Exec(ctx, `UPDATE loyalty_programs SET active = true WHERE business_id = $1`, b)
	if !errors.As(err, &pgErr) || pgErr.ConstraintName != "loyalty_programs_activated" {
		t.Errorf("active without activated_at: %v", err)
	}

	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE business_id = $1 AND action IN ($2, $3)`, b, loyaltyapp.AuditProgramCreated, loyaltyapp.AuditProgramUpdated); n != 2 {
		t.Errorf("audit rows = %d, want 2", n)
	}
	if _, ok, _ := loyalty.GetProgram(ctx, other, b2); ok {
		t.Error("the other business has no program")
	}
}
