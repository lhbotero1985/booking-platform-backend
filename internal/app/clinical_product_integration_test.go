//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	bizpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/infrastructure/postgres"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	notifpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/postgres"
	schedpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/media"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestClinicalProductOnPostgres (C1.5): the product is saved and read with the real SQL; its rows
// cannot be deleted; a business that had it is never deleted, not even with its owner's account (and
// the database refuses to delete it), while a business without it still is.
func TestClinicalProductOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	subs := NewSubscriptionsService(pool, identity)
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), subs)
	files, err := media.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	subs.SetPurger(businessPurger{steps: []interface {
		PurgeBusiness(ctx context.Context, businessID uuid.UUID) error
	}{notifpg.NewStore(pool, nil), schedpg.NewStore(pool), idpg.NewStore(pool, nil), bizpg.NewStore(pool)}, files: files})

	create := func(name string) uuid.UUID {
		t.Helper()
		ownerID, _ := activeUser(t, pool, "ACTIVE")
		b, err := biz.CreateOwnBusiness(ctx, identitycontract.Principal{UserID: ownerID}, bizapp.BusinessInput{
			Types: []string{"estetica"}, Name: name, ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1",
		})
		if err != nil {
			t.Fatal(err)
		}
		return b.ID()
	}
	clinic, plain := create("Consultorio Estético"), create("Spa Sin Clínica")
	admin := identitycontract.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}

	if _, ok, err := subs.ClinicalStatus(ctx, clinic); ok || err != nil {
		t.Fatalf("before = %v %v", ok, err)
	}
	c, err := subs.SetClinicalProduct(ctx, admin, clinic, time.Now().Add(30*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if st, ok, err := subs.ClinicalStatus(ctx, clinic); st != "ACTIVE" || !ok || err != nil {
		t.Fatalf("status = %q %v %v", st, ok, err)
	}
	got, err := subs.ClinicalProduct(ctx, admin, clinic)
	if err != nil || !got.Product.EndsAt.Equal(c.Product.EndsAt.Truncate(time.Microsecond)) || got.Product.UpdatedBy == nil || *got.Product.UpdatedBy != admin.UserID {
		t.Fatalf("read = %+v, %v (saved %+v)", got, err, c)
	}
	// Ended at once: READ_ONLY.
	if _, err := subs.SetClinicalProduct(ctx, admin, clinic, time.Now()); err != nil {
		t.Fatal(err)
	}
	if st, _, _ := subs.ClinicalStatus(ctx, clinic); st != "READ_ONLY" {
		t.Fatalf("ended = %q", st)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE action = 'subscription.clinical_product' AND business_id = $1`, clinic); n != 2 {
		t.Errorf("audit = %d, want 2", n)
	}

	// The rows are never deleted, and the business cannot be deleted under them.
	for _, q := range []string{`DELETE FROM clinical_products WHERE business_id = $1`, `DELETE FROM businesses WHERE id = $1`} {
		if _, err := pool.Exec(ctx, q, clinic); err == nil {
			t.Errorf("%s: accepted", q)
		}
	}
	if _, err := pool.Exec(ctx, `TRUNCATE clinical_products`); err == nil {
		t.Error("TRUNCATE accepted")
	}

	// Both expired 60 days ago (legacy rows): the billing run deletes nothing anymore (phase PG).
	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET status = 'EXPIRED', expired_at = now() - interval '60 days',
		deletion_notice_at = now() - interval '10 days' WHERE business_id = ANY($1)`, []uuid.UUID{clinic, plain}); err != nil {
		t.Fatal(err)
	}
	if err := subs.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM businesses WHERE id = ANY($1)`, []uuid.UUID{clinic, plain}); n != 2 {
		t.Fatalf("businesses after the billing run = %d, want 2", n)
	}
	// The deletion of the owner's account deletes the plain one only.
	if err := subs.PurgeOwnedBusiness(ctx, plain); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM businesses WHERE id = $1`, plain); n != 0 {
		t.Error("the business without Booka Clínica must be deleted")
	}
	if err := subs.PurgeOwnedBusiness(ctx, clinic); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM businesses WHERE id = $1`, clinic); n != 1 {
		t.Error("kept after the owner's account deletion")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE action = 'business.purged' AND business_id = $1 AND outcome = 'DENIED'`, clinic); n != 1 {
		t.Errorf("kept deletion audited %d times, want 1", n)
	}
}

// TestClinicalIncludedOnPostgres (CL3): the clinical profile of a business by its types (a health
// type first), Booka Clinical included in its demo and stored at its first use only (idempotent,
// audited once), the row's constraint, and a clinical-type business never used is still deleted
// with its owner's account.
func TestClinicalIncludedOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	subs := NewSubscriptionsService(pool, identity)
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), subs)
	subs.SetClinicalProfiles(biz)
	files, err := media.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	subs.SetPurger(businessPurger{steps: []interface {
		PurgeBusiness(ctx context.Context, businessID uuid.UUID) error
	}{notifpg.NewStore(pool, nil), schedpg.NewStore(pool), idpg.NewStore(pool, nil), bizpg.NewStore(pool)}, files: files})
	create := func(name string, types ...string) uuid.UUID {
		t.Helper()
		ownerID, _ := activeUser(t, pool, "ACTIVE")
		b, err := biz.CreateOwnBusiness(ctx, identitycontract.Principal{UserID: ownerID}, bizapp.BusinessInput{
			Types: types, Name: name, ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1",
		})
		if err != nil {
			t.Fatal(err)
		}
		return b.ID()
	}
	dental, mixed, plain, unused := create("Odontología Uno", "odontologia"), create("Estética y Medicina", "estetica", "medicina-estetica"),
		create("Spa Uno", "spa"), create("Nutrición Sin Uso", "nutricion")

	for id, want := range map[uuid.UUID][2]string{dental: {"HEALTH", "DENTISTRY"}, mixed: {"HEALTH", "MEDICINE"}, plain: {"", ""}, unused: {"HEALTH", "NUTRITION"}} {
		if p, err := biz.ClinicalProfile(ctx, id); err != nil || p.Kind != want[0] || p.Profession != want[1] {
			t.Errorf("profile of %s = %+v, %v; want %v", id, p, err, want)
		}
	}
	// Included in the demo, stored at the first token only, audited once.
	if n := count(t, pool, `SELECT count(*) FROM clinical_products WHERE business_id = $1`, dental); n != 0 {
		t.Fatal("stored before its use")
	}
	for range 2 {
		if st, ok, err := subs.ClinicalStatus(ctx, dental); st != "ACTIVE" || !ok || err != nil {
			t.Fatalf("status = %q %v %v", st, ok, err)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM clinical_products WHERE business_id = $1 AND included AND ends_at IS NULL`, dental); n != 1 {
		t.Errorf("included rows = %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE action = 'subscription.clinical_included' AND business_id = $1`, dental); n != 1 {
		t.Errorf("first use audited %d times", n)
	}
	if _, ok, err := subs.ClinicalStatus(ctx, plain); ok || err != nil {
		t.Errorf("plain business = %v %v", ok, err)
	}
	// A row is either included or has a manual end.
	if _, err := pool.Exec(ctx, `INSERT INTO clinical_products (business_id, since, ends_at, included, created_at, updated_at)
		VALUES ($1, now(), NULL, false, now(), now())`, plain); err == nil {
		t.Error("a row with neither grant accepted")
	}
	// Expired 60 days ago: with the owners' accounts the clinical-type business never used is deleted;
	// the used one is kept.
	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET status = 'EXPIRED', expired_at = now() - interval '60 days',
		deletion_notice_at = now() - interval '10 days' WHERE business_id = ANY($1)`, []uuid.UUID{dental, unused}); err != nil {
		t.Fatal(err)
	}
	if st, _, _ := subs.ClinicalStatus(ctx, dental); st != "READ_ONLY" {
		t.Errorf("expired = %q", st)
	}
	for _, id := range []uuid.UUID{unused, dental} { // their owners' accounts are deleted
		if err := subs.PurgeOwnedBusiness(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM businesses WHERE id = $1`, unused); n != 0 {
		t.Error("a clinical-type business never used must be deleted")
	}
	if n := count(t, pool, `SELECT count(*) FROM businesses WHERE id = $1`, dental); n != 1 {
		t.Error("the business that used Booka Clinical must be kept")
	}
}
