package postgres

// The persistence of the administrator's metrics (ADR-0027).

import (
	"context"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
)

func (t *txStore) BusinessCounts(ctx context.Context) (application.BusinessCounts, error) {
	out := application.BusinessCounts{ByStatus: map[domain.Status]int{}}
	statuses, err := t.q.BusinessesByStatus(ctx)
	if err != nil {
		return out, err
	}
	for _, r := range statuses {
		out.ByStatus[domain.Status(r.Status)] = int(r.Businesses)
	}
	types, err := t.q.BusinessesByType(ctx)
	if err != nil {
		return out, err
	}
	for _, r := range types {
		out.ByType = append(out.ByType, application.TypeCount{Key: r.Key, Name: r.Name, Active: r.Active, Businesses: int(r.Businesses)})
	}
	cities, err := t.q.BusinessesByCity(ctx)
	if err != nil {
		return out, err
	}
	for _, r := range cities {
		out.ByCity = append(out.ByCity, application.CityCount{CountryCode: r.CountryCode, CityID: r.CityID, Businesses: int(r.Businesses), Active: int(r.Active)})
	}
	return out, nil
}
