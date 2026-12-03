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
// cannot be deleted; a business that had it is neither noticed nor deleted by the retention (and
// the database refuses to delete it), while an expired business without it still is.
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
	if err != nil || !got.EndsAt.Equal(c.EndsAt.Truncate(time.Microsecond)) || got.UpdatedBy == nil || *got.UpdatedBy != admin.UserID {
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

	// Both expired 60 days ago: the retention deletes the plain one only.
	if _, err := pool.Exec(ctx, `UPDATE subscriptions SET status = 'EXPIRED', expired_at = now() - interval '60 days',
		deletion_notice_at = now() - interval '10 days' WHERE business_id = ANY($1)`, []uuid.UUID{clinic, plain}); err != nil {
		t.Fatal(err)
	}
	if err := subs.RunBilling(ctx); err != nil {
		t.Fatal(err)
	}
	if n := count(t, pool, `SELECT count(*) FROM businesses WHERE id = $1`, plain); n != 0 {
		t.Error("the expired business without Booka Clínica must be deleted")
	}
	if n := count(t, pool, `SELECT count(*) FROM businesses WHERE id = $1`, clinic); n != 1 {
		t.Fatal("the business with Booka Clínica must be kept")
	}
	// The deletion of its owner's account leaves it too.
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
