//go:build integration

package app

import (
	"context"
	"errors"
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

// okPasswords accepts "clave" (the identity side is covered by its own tests).
type okPasswords struct{}

func (okPasswords) ConfirmPassword(_ context.Context, _ identitycontract.Principal, pw string) error {
	if pw != "clave" {
		return identitycontract.ErrWrongPassword
	}
	return nil
}

// TestBusinessPauseOnPostgres (ADR-0029, migration 00041): the CHECK accepts INACTIVE, the
// search and the public views leave it out, the subscriptions' renewal sees it paused, and it
// comes back.
func TestBusinessPauseOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), NewSubscriptionsService(pool, identity))
	LinkPause(biz, okPasswords{}, nil)
	userID, _ := activeUser(t, pool, "ACTIVE")
	owner := identitycontract.Principal{UserID: userID}
	b, err := biz.CreateOwnBusiness(ctx, owner, bizapp.BusinessInput{Types: []string{"barberia"}, Name: "Barbería Pausada",
		ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := biz.InactivateBusiness(ctx, owner, b.ID(), "otra"); err == nil {
		t.Fatal("a wrong password paused it")
	}
	res, err := biz.InactivateBusiness(ctx, owner, b.ID(), "clave")
	if err != nil || res.Canceled != 0 {
		t.Fatalf("inactivate: %+v %v", res, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM businesses WHERE id = $1 AND status = 'INACTIVE'`, b.ID()); n != 1 {
		t.Fatalf("stored status: %d", n)
	}
	if paused, err := biz.Inactive(ctx, b.ID()); err != nil || !paused {
		t.Errorf("Inactive: %v %v", paused, err)
	}
	if items, _, err := biz.SearchPublic(ctx, bizapp.SearchQuery{CityID: pgtest.SeedCaliID, Text: "Pausada"}); err != nil || len(items) != 0 {
		t.Errorf("search: %d %v", len(items), err)
	}
	if _, err := biz.GetPublic(ctx, string(b.Slug())); !errors.Is(err, bizapp.ErrNotFound) {
		t.Errorf("public detail: %v", err)
	}
	if _, err := pool.Exec(ctx, `UPDATE businesses SET status = 'CLOSED' WHERE id = $1`, b.ID()); err == nil {
		t.Error("the CHECK accepted an unknown status")
	}
	back, err := biz.ReactivateBusiness(ctx, owner, b.ID(), "clave")
	if err != nil || back.Status() != "ACTIVE" {
		t.Fatalf("reactivate: %v %v", back, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_log WHERE business_id = $1 AND action IN ('business.inactivated', 'business.reactivated')`, b.ID()); n != 2 {
		t.Errorf("audit rows = %d", n)
	}
	if paused, _ := biz.Inactive(ctx, uuid.Must(uuid.NewV7())); paused {
		t.Error("an unknown business is paused")
	}
}
