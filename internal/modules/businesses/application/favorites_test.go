package application_test

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application/biztest"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// TestFavorites (ADR-0031): an account marks visible businesses (idempotent, up to 100), sees
// them newest first with whether they can be booked, unmarks them; only the OWNER of a business
// sees how many accounts marked it.
func TestFavorites(t *testing.T) {
	ctx := context.Background()
	ana, beto := identity.Principal{UserID: uuid.Must(uuid.NewV7())}, identity.Principal{UserID: uuid.Must(uuid.NewV7())}
	owner, barber := identity.Principal{UserID: uuid.Must(uuid.NewV7())}, identity.Principal{UserID: uuid.Must(uuid.NewV7())}
	admin := identity.Principal{UserID: uuid.Must(uuid.NewV7()), IsPlatformAdmin: true}
	store, ent := biztest.NewStore(), &biztest.Entitlements{IDs: map[uuid.UUID]bool{}}
	az := biztest.Authorizer{Memberships: map[uuid.UUID][]identity.Membership{}}
	clk := clock.NewFixed(time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC))
	svc := application.NewService(application.Deps{
		Store: store, Authz: az, Members: &biztest.Members{}, Owners: &biztest.Owners{}, Trials: &biztest.Trials{},
		Summaries: biztest.Summaries{}, Entitlements: ent, Places: biztest.Places{cali: caliCity}, Clock: clk,
	})
	n := 0
	newBusiness := func() uuid.UUID {
		t.Helper()
		n++
		in := validBusiness()
		in.Name = "Negocio " + strconv.Itoa(n)
		b, err := svc.CreateOwnBusiness(ctx, identity.Principal{UserID: uuid.Must(uuid.NewV7())}, in)
		if err != nil {
			t.Fatal(err)
		}
		ent.IDs[b.ID()] = true
		return b.ID()
	}
	first, second := newBusiness(), newBusiness()
	az.Memberships[owner.UserID] = []identity.Membership{{BusinessID: first, Role: identity.RoleOwner}}
	az.Memberships[barber.UserID] = []identity.Membership{{BusinessID: first, Role: identity.RoleProfessional}}

	// Marking: idempotent; an unknown or not entitled business is 404; no account is 401.
	for _, id := range []uuid.UUID{first, first} {
		if err := svc.AddFavorite(ctx, ana, id); err != nil {
			t.Fatalf("add: %v", err)
		}
	}
	clk.Advance(time.Minute)
	if err := svc.AddFavorite(ctx, ana, second); err != nil {
		t.Fatal(err)
	}
	if err := svc.AddFavorite(ctx, ana, uuid.Must(uuid.NewV7())); !errors.Is(err, application.ErrNotFound) {
		t.Errorf("unknown business: %v", err)
	}
	unpaid := newBusiness()
	ent.IDs[unpaid] = false
	if err := svc.AddFavorite(ctx, ana, unpaid); !errors.Is(err, application.ErrNotFound) {
		t.Errorf("business customers cannot see: %v", err)
	}
	if err := svc.AddFavorite(ctx, identity.Principal{}, first); !errors.Is(err, application.ErrUnauthenticated) {
		t.Errorf("no account: %v", err)
	}
	if _, err := svc.ListFavorites(ctx, identity.Principal{}); !errors.Is(err, application.ErrUnauthenticated) {
		t.Errorf("list without account: %v", err)
	}

	// The list: newest first; a business that stops being entitled stays, not available.
	favs, err := svc.ListFavorites(ctx, ana)
	if err != nil || len(favs) != 2 || favs[0].Business.ID() != second || favs[1].Business.ID() != first {
		t.Fatalf("list = %+v, %v", favs, err)
	}
	if !favs[0].Available || !favs[1].FavoritedAt.Equal(time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("list = %+v", favs)
	}
	ent.IDs[second] = false
	if favs, _ = svc.ListFavorites(ctx, ana); len(favs) != 2 || favs[0].Available || !favs[1].Available {
		t.Errorf("unpaid business in the list = %+v", favs)
	}
	ent.IDs[second] = true
	if favs, _ := svc.ListFavorites(ctx, beto); len(favs) != 0 {
		t.Errorf("another account's list = %+v", favs)
	}

	// Only the OWNER sees how many accounts marked the business.
	if err := svc.AddFavorite(ctx, beto, first); err != nil {
		t.Fatal(err)
	}
	m, err := svc.GetManaged(ctx, owner, first)
	if err != nil || m.FavoritesCount == nil || *m.FavoritesCount != 2 {
		t.Errorf("owner's count = %v, %v", m.FavoritesCount, err)
	}
	if m, err := svc.GetManaged(ctx, barber, first); err != nil || m.FavoritesCount != nil {
		t.Errorf("professional's count = %v, %v", m.FavoritesCount, err)
	}
	if m, err := svc.GetManaged(ctx, admin, second); err != nil || m.FavoritesCount == nil || *m.FavoritesCount != 1 {
		t.Errorf("administrator's count = %v, %v", m.FavoritesCount, err)
	}

	// Unmarking: idempotent, whatever the business's state.
	for range 2 {
		if err := svc.RemoveFavorite(ctx, ana, second); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.RemoveFavorite(ctx, ana, unpaid); err != nil {
		t.Errorf("remove one never marked: %v", err)
	}
	if favs, _ := svc.ListFavorites(ctx, ana); len(favs) != 1 || favs[0].Business.ID() != first {
		t.Errorf("after removing = %+v", favs)
	}

	// The limit: 100 per account; marking one already marked still answers.
	for len(mustList(t, svc, ana)) < application.MaxFavorites {
		if err := svc.AddFavorite(ctx, ana, newBusiness()); err != nil {
			t.Fatal(err)
		}
	}
	if err := svc.AddFavorite(ctx, ana, second); !errors.Is(err, application.ErrFavoriteLimit) {
		t.Errorf("the 101st: %v", err)
	}
	if err := svc.AddFavorite(ctx, ana, first); err != nil {
		t.Errorf("one already marked at the limit: %v", err)
	}
}

func mustList(t *testing.T, svc *application.Service, p identity.Principal) []application.Favorite {
	t.Helper()
	favs, err := svc.ListFavorites(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	return favs
}
