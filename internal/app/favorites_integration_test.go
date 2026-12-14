//go:build integration

package app

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"

	"github.com/google/uuid"

	bizapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	bizpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/infrastructure/postgres"
	idapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application/apptest"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/pgtest"
)

// TestFavoritesOnPostgres (ADR-0031, migration 00045): the list with the business, a paused
// business not available, the OWNER's count, the limit under concurrency (advisory lock), and the
// favorites leaving with the business (retention) and with the anonymized account.
func TestFavoritesOnPostgres(t *testing.T) {
	ctx := t.Context()
	pool := migratedPool(t)
	identity := idapp.NewService(idapp.Deps{
		Store: idpg.NewStore(pool, nil), Hasher: &apptest.Hasher{}, Mailer: &apptest.Mailer{}, Clock: clock.System{},
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	biz := NewBusinessesService(pool, identity, NewGeographyService(pool, identity), NewSubscriptionsService(pool, identity))
	LinkPause(biz, okPasswords{}, nil)
	n := 0
	newBusiness := func() (uuid.UUID, identitycontract.Principal) {
		t.Helper()
		n++
		ownerID, _ := activeUser(t, pool, "ACTIVE")
		owner := identitycontract.Principal{UserID: ownerID}
		b, err := biz.CreateOwnBusiness(ctx, owner, bizapp.BusinessInput{Types: []string{"spa"}, Name: fmt.Sprintf("Spa %d", n),
			ContactPhone: "3001234567", CityID: pgtest.SeedCaliID, AddressLine: "Calle 1"})
		if err != nil {
			t.Fatal(err)
		}
		return b.ID(), owner
	}
	anaID, _ := activeUser(t, pool, "ACTIVE")
	ana := identitycontract.Principal{UserID: anaID}
	spa, owner := newBusiness()

	if err := biz.AddFavorite(ctx, ana, spa); err != nil {
		t.Fatal(err)
	}
	if err := biz.AddFavorite(ctx, ana, spa); err != nil {
		t.Fatalf("again: %v", err)
	}
	favs, err := biz.ListFavorites(ctx, ana)
	if err != nil || len(favs) != 1 || favs[0].Business.Name() != "Spa 1" || len(favs[0].Business.Types()) != 1 || !favs[0].Available {
		t.Fatalf("list = %+v, %v", favs, err)
	}
	if m, err := biz.GetManaged(ctx, owner, spa); err != nil || m.FavoritesCount == nil || *m.FavoritesCount != 1 {
		t.Errorf("owner's count = %v, %v", m.FavoritesCount, err)
	}
	// Paused by its owner: still in the list, not available; it cannot be marked meanwhile.
	if _, err := biz.InactivateBusiness(ctx, owner, spa, "clave"); err != nil {
		t.Fatal(err)
	}
	if favs, _ := biz.ListFavorites(ctx, ana); len(favs) != 1 || favs[0].Available {
		t.Errorf("paused = %+v", favs)
	}
	bobID, _ := activeUser(t, pool, "ACTIVE")
	if err := biz.AddFavorite(ctx, identitycontract.Principal{UserID: bobID}, spa); !errors.Is(err, bizapp.ErrNotFound) {
		t.Errorf("mark a paused business: %v", err)
	}

	// The limit under concurrency: at 99, two different businesses at once, only one gets in.
	for range bizapp.MaxFavorites - 2 {
		id, _ := newBusiness()
		if err := biz.AddFavorite(ctx, ana, id); err != nil {
			t.Fatal(err)
		}
	}
	a, _ := newBusiness()
	b, _ := newBusiness()
	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i, id := range []uuid.UUID{a, b} {
		wg.Go(func() { errs[i] = biz.AddFavorite(ctx, ana, id) })
	}
	wg.Wait()
	if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), bizapp.ErrFavoriteLimit) {
		t.Errorf("concurrent adds at 99: %v", errs)
	}
	if got := count(t, pool, `SELECT count(*) FROM business_favorites WHERE user_id = $1`, anaID); got != bizapp.MaxFavorites {
		t.Errorf("stored favorites = %d", got)
	}

	// The business leaves (retention, ADR-0025) and the account is anonymized (ADR-0029).
	store := bizpg.NewStore(pool)
	if _, err := pool.Exec(ctx, `DELETE FROM memberships WHERE business_id = $1`, spa); err != nil { // identity's part of the purge
		t.Fatal(err)
	}
	if err := store.PurgeBusiness(ctx, spa); err != nil {
		t.Fatal(err)
	}
	if got := count(t, pool, `SELECT count(*) FROM business_favorites WHERE business_id = $1`, spa); got != 0 {
		t.Errorf("favorites of a deleted business = %d", got)
	}
	if err := store.AnonymizeAccount(ctx, anaID); err != nil {
		t.Fatal(err)
	}
	if got := count(t, pool, `SELECT count(*) FROM business_favorites WHERE user_id = $1`, anaID); got != 0 {
		t.Errorf("favorites of an anonymized account = %d", got)
	}
}
