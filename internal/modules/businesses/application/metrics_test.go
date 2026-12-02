package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	geography "github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/authz"
)

type cityNames map[uuid.UUID]geography.CityName

func (c cityNames) CityNames(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]geography.CityName, error) {
	out := map[uuid.UUID]geography.CityName{}
	for _, id := range ids {
		if n, ok := c[id]; ok {
			out[id] = n
		}
	}
	return out, nil
}

func TestBusinessesMetrics(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	if _, err := e.svc.BusinessesMetrics(ctx, someone); !errors.Is(err, authz.ErrForbidden) {
		t.Fatalf("not admin: %v", err)
	}
	m, err := e.svc.BusinessesMetrics(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if m.Total != 0 || len(m.ByStatus) != 4 || len(m.ByCity) != 0 || len(m.ByCountry) != 0 || len(m.ByType) == 0 {
		t.Fatalf("empty %+v", m)
	}
	e.svc.SetCityNames(cityNames{cali: {City: "Cali", Division: "Valle del Cauca", CountryCode: "CO", Country: "Colombia"}})
	for i, types := range [][]string{{"barberia"}, {"barberia", "unas"}, {"spa"}} {
		in := validInput()
		in.Name, in.OwnerEmail, in.Types = []string{"Uno", "Dos", "Tres"}[i]+" Barbería", "d@example.com", types
		b, err := e.svc.CreateBusiness(ctx, admin, in)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			if _, err := e.svc.SuspendBusiness(ctx, admin, b.ID()); err != nil {
				t.Fatal(err)
			}
		}
	}
	if m, err = e.svc.BusinessesMetrics(ctx, admin); err != nil {
		t.Fatal(err)
	}
	if m.Total != 3 || m.ByStatus[domain.StatusActive] != 2 || m.ByStatus[domain.StatusPendingReview] != 0 || m.ByStatus[domain.StatusSuspended] != 1 {
		t.Fatalf("status %+v", m.ByStatus)
	}
	byType := map[string]int{}
	for _, ty := range m.ByType {
		byType[ty.Key] = ty.Businesses
	}
	if byType["barberia"] != 2 || byType["unas"] != 1 || byType["spa"] != 1 || byType["masajes"] != 0 {
		t.Fatalf("types %v", byType)
	}
	if len(m.ByCity) != 1 || m.ByCity[0].City != "Cali" || m.ByCity[0].Businesses != 3 || m.ByCity[0].Active != 2 {
		t.Fatalf("cities %+v", m.ByCity)
	}
	if len(m.ByCountry) != 1 || m.ByCountry[0].Code != "CO" || m.ByCountry[0].Name != "Colombia" || m.ByCountry[0].Businesses != 3 {
		t.Fatalf("countries %+v", m.ByCountry)
	}
}
