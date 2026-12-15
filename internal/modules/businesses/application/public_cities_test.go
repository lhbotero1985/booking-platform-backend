package application_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application/biztest"
	geography "github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/contract"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

func TestPublicCities(t *testing.T) {
	ctx := context.Background()
	yumbo, jamundi := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	places := biztest.Places{
		cali:    caliCity,
		yumbo:   {CityID: yumbo, DivisionID: valle, CountryCode: "CO", TimeZone: "America/Bogota", Currency: "COP", Active: true},
		jamundi: {CityID: jamundi, DivisionID: valle, CountryCode: "CO", TimeZone: "America/Bogota", Currency: "COP", Active: true},
	}
	clk := clock.NewFixed(time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC))
	ent := &biztest.Entitlements{IDs: map[uuid.UUID]bool{}}
	svc := application.NewService(application.Deps{
		Store: biztest.NewStore(), Authz: biztest.Authorizer{}, Members: &biztest.Members{}, Owners: &biztest.Owners{},
		Trials: &biztest.Trials{}, Summaries: biztest.Summaries{}, Entitlements: ent, Places: places, Clock: clk,
	})
	svc.SetCityNames(cityNames{
		cali: {City: "Cali"}, yumbo: {City: "Yumbo"}, jamundi: {City: "Jamundí"},
	})
	offer := map[uuid.UUID]bool{}
	svc.SetOfferings(offerings{ids: offer})
	create := func(name string, city uuid.UUID, entitled, offered bool) uuid.UUID {
		in := validBusiness()
		in.Name, in.CityID = name, city
		b, err := svc.CreateOwnBusiness(ctx, identity.Principal{UserID: uuid.Must(uuid.NewV7())}, in)
		if err != nil {
			t.Fatal(err)
		}
		ent.IDs[b.ID()], offer[b.ID()] = entitled, offered
		return b.ID()
	}
	create("Cali Uno", cali, true, true)
	create("Cali Dos", cali, true, true)
	create("Cali Vencida", cali, false, true)    // demo expired: hidden
	create("Cali Sin Oferta", cali, true, false) // nothing to book: hidden
	create("Yumbo Uno", yumbo, true, true)
	create("Jamundí Uno", jamundi, true, true)
	create("Jamundí Vencida", jamundi, false, false)

	show := func(cs []application.PublicCity) string {
		out := ""
		for _, c := range cs {
			out += fmt.Sprintf("%s:%d:%v ", c.Name, c.Businesses, c.DivisionID == valle)
		}
		return out
	}
	got, err := svc.PublicCities(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// The most businesses first, then by name.
	if want := "Cali:2:true Jamundí:1:true Yumbo:1:true "; show(got) != want {
		t.Errorf("cities = %q, want %q", show(got), want)
	}

	// Cached for a minute: a new visible business shows after the TTL.
	create("Yumbo Dos", yumbo, true, true)
	places[jamundi] = geography.Place{CityID: jamundi, DivisionID: valle, CountryCode: "CO", TimeZone: "America/Bogota", Currency: "COP", Active: false}
	if got, _ := svc.PublicCities(ctx); show(got) != "Cali:2:true Jamundí:1:true Yumbo:1:true " {
		t.Errorf("within the TTL = %q", show(got))
	}
	clk.Advance(application.PublicCitiesTTL)
	// An inactive city is left out even with businesses.
	if got, _ := svc.PublicCities(ctx); show(got) != "Cali:2:true Yumbo:2:true " {
		t.Errorf("after the TTL = %q", show(got))
	}
}

func TestPublicCitiesEmpty(t *testing.T) {
	e := newPublicEnv(t, []string{"Vencida"})
	got, err := e.svc.PublicCities(context.Background())
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("no visible business: %v %v (want an empty, non-nil list)", got, err)
	}
}
