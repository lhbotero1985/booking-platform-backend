package application_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application/biztest"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

func ptrF(f float64) *float64 { return &f }

// TestSearchNear (ADR-0030): with a point the search lists the entitled businesses with
// coordinates within the radius, nearest first, with their distance, in any city; pages follow
// the distance; the validation codes.
func TestSearchNear(t *testing.T) {
	ctx := context.Background()
	ent := &biztest.Entitlements{IDs: map[uuid.UUID]bool{}}
	svc := application.NewService(application.Deps{
		Store: biztest.NewStore(), Authz: biztest.Authorizer{}, Members: &biztest.Members{}, Owners: &biztest.Owners{},
		Trials: &biztest.Trials{}, Summaries: biztest.Summaries{}, Entitlements: ent,
		Places: biztest.Places{cali: caliCity}, Clock: clock.NewFixed(time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)),
	})
	const lat, lng = 3.4516, -76.532 // the customer's address
	for _, b := range []struct {
		name     string
		lat, lng *float64
		entitled bool
	}{
		{"Media", ptrF(3.4696), ptrF(lng), true},    // ≈ 2 km north
		{"Cerca", ptrF(3.4525), ptrF(lng), true},    // ≈ 100 m
		{"Lejos", ptrF(3.6316), ptrF(lng), true},    // ≈ 20 km
		{"Sin ubicación", nil, nil, true},           // no coordinates: never near
		{"Vencida", ptrF(3.4520), ptrF(lng), false}, // demo over: hidden
	} {
		in := validBusiness()
		in.Name, in.Latitude, in.Longitude = b.name, b.lat, b.lng
		got, err := svc.CreateOwnBusiness(ctx, identity.Principal{UserID: uuid.Must(uuid.NewV7())}, in)
		if err != nil {
			t.Fatal(err)
		}
		ent.IDs[got.ID()] = b.entitled
	}

	hits, next, err := svc.SearchHits(ctx, application.SearchQuery{Latitude: ptrF(lat), Longitude: ptrF(lng)})
	if err != nil || next != "" || len(hits) != 2 || hits[0].Business.Name() != "Cerca" || hits[1].Business.Name() != "Media" {
		t.Fatalf("10 km: %v %q %v", hitNames(hits), next, err)
	}
	if d := hits[0].Distance; d < 80 || d > 120 {
		t.Errorf("Cerca at %.0f m, want ≈ 100", d)
	}
	if d := hits[1].Distance; d < 1900 || d > 2100 {
		t.Errorf("Media at %.0f m, want ≈ 2000", d)
	}
	if hits, _, _ := svc.SearchHits(ctx, application.SearchQuery{Latitude: ptrF(lat), Longitude: ptrF(lng), RadiusKm: 25}); hitNames(hits) != "Cerca,Media,Lejos" {
		t.Errorf("25 km: %s", hitNames(hits))
	}
	// The city only narrows it; another city has none of them.
	if hits, _, _ := svc.SearchHits(ctx, application.SearchQuery{Latitude: ptrF(lat), Longitude: ptrF(lng), CityID: cali}); hitNames(hits) != "Cerca,Media" {
		t.Errorf("in Cali: %s", hitNames(hits))
	}
	if hits, _, _ := svc.SearchHits(ctx, application.SearchQuery{Latitude: ptrF(lat), Longitude: ptrF(lng), CityID: uuid.Must(uuid.NewV7())}); len(hits) != 0 {
		t.Errorf("another city: %s", hitNames(hits))
	}
	// Pages of one follow the distance.
	var seen []string
	cursor := ""
	for range 5 {
		hits, next, err := svc.SearchHits(ctx, application.SearchQuery{Latitude: ptrF(lat), Longitude: ptrF(lng), RadiusKm: 25, Limit: 1, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		for _, h := range hits {
			seen = append(seen, h.Business.Name())
		}
		if next == "" {
			break
		}
		cursor = next
	}
	if got := join(seen); got != "Cerca,Media,Lejos" {
		t.Errorf("paged: %s", got)
	}
	// The search by city is unchanged (by name, without distances).
	if items, _, _ := svc.SearchPublic(ctx, application.SearchQuery{CityID: cali}); names(items) != "Cerca,Lejos,Media,Sin ubicación" {
		t.Errorf("by city: %s", names(items))
	}

	nameCursor := func() string {
		_, next, _ := svc.SearchHits(ctx, application.SearchQuery{CityID: cali, Limit: 1})
		return next
	}()
	for name, c := range map[string]struct {
		q     application.SearchQuery
		field string
		code  string
	}{
		"lat only":             {application.SearchQuery{Latitude: ptrF(lat)}, "coordinates", application.CodeInvalidCoordinates},
		"lat out of range":     {application.SearchQuery{Latitude: ptrF(91), Longitude: ptrF(lng)}, "coordinates", application.CodeInvalidCoordinates},
		"radius 51":            {application.SearchQuery{Latitude: ptrF(lat), Longitude: ptrF(lng), RadiusKm: 51}, "radiusKm", application.CodeInvalidRadius},
		"radius without point": {application.SearchQuery{CityID: cali, RadiusKm: 5}, "radiusKm", application.CodeInvalidRadius},
		"name cursor":          {application.SearchQuery{Latitude: ptrF(lat), Longitude: ptrF(lng), Cursor: nameCursor}, "cursor", application.CodeInvalidCursor},
		"no city nor point":    {application.SearchQuery{}, "cityId", application.CodeRequired},
	} {
		var verr *application.ValidationError
		_, _, err := svc.SearchHits(ctx, c.q)
		if !errors.As(err, &verr) || len(verr.Fields) != 1 || verr.Fields[0].Field != c.field || verr.Fields[0].Code != c.code {
			t.Errorf("%s: %v, want %s %s", name, err, c.field, c.code)
		}
	}
}

func hitNames(hits []application.SearchHit) string {
	out := make([]string, len(hits))
	for i, h := range hits {
		out[i] = h.Business.Name()
	}
	return join(out)
}

func join(s []string) string {
	out := ""
	for i, x := range s {
		if i > 0 {
			out += ","
		}
		out += x
	}
	return out
}
