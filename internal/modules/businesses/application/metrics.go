package application

// The administrator's metrics of businesses (task M1, ADR-0027): how many exist now,
// by moderation status, type, country and city. The subscriptions (demo, paid, expired…) are in
// the subscriptions module's metrics.

import (
	"context"
	"sort"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	geography "github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/contract"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
)

// TypeCount counts the businesses of one type (a business counts in each of its types).
type TypeCount struct {
	Key, Name  string
	Active     bool
	Businesses int
}

// CityCount counts the businesses of one city (Active: the ACTIVE ones).
type CityCount struct {
	CountryCode        string
	CityID             uuid.UUID
	Businesses, Active int
}

// BusinessCounts are the counts the store returns.
type BusinessCounts struct {
	ByStatus map[domain.Status]int
	ByType   []TypeCount // in the order of the types
	ByCity   []CityCount // the most businesses first
}

// MetricsTx is the persistence of the metrics.
type MetricsTx interface {
	BusinessCounts(ctx context.Context) (BusinessCounts, error)
}

// CountryCount counts the businesses of one country.
type CountryCount struct {
	Code, Name         string
	Businesses, Active int
}

// NamedCityCount is a CityCount with the names of its places.
type NamedCityCount struct {
	CityCount
	geography.CityName
}

// BusinessesMetrics is the result of BusinessesMetrics.
type BusinessesMetrics struct {
	Total     int
	ByStatus  map[domain.Status]int
	ByType    []TypeCount
	ByCountry []CountryCount
	ByCity    []NamedCityCount
}

// SetCityNames plugs the names of the cities (composition root only, before serving).
func (s *Service) SetCityNames(n geography.CityNames) { s.cityNames = n }

// BusinessesMetrics returns the counts of every business (PLATFORM_ADMIN).
func (s *Service) BusinessesMetrics(ctx context.Context, p identity.Principal) (BusinessesMetrics, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return BusinessesMetrics{}, err
	}
	var c BusinessCounts
	if err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		c, err = tx.BusinessCounts(ctx)
		return err
	}); err != nil {
		return BusinessesMetrics{}, err
	}
	out := BusinessesMetrics{ByStatus: map[domain.Status]int{}, ByType: c.ByType, ByCountry: []CountryCount{}, ByCity: []NamedCityCount{}}
	if out.ByType == nil {
		out.ByType = []TypeCount{}
	}
	for _, st := range []domain.Status{domain.StatusPendingReview, domain.StatusActive, domain.StatusSuspended, domain.StatusInactive} {
		out.ByStatus[st] = c.ByStatus[st]
		out.Total += c.ByStatus[st]
	}
	names := map[uuid.UUID]geography.CityName{}
	if s.cityNames != nil && len(c.ByCity) > 0 {
		ids := make([]uuid.UUID, 0, len(c.ByCity))
		for _, x := range c.ByCity {
			ids = append(ids, x.CityID)
		}
		var err error
		if names, err = s.cityNames.CityNames(ctx, ids); err != nil {
			return BusinessesMetrics{}, err
		}
	}
	countries := map[string]int{} // index in ByCountry, in the order of the cities
	for _, x := range c.ByCity {
		n := names[x.CityID]
		if n.CountryCode == "" {
			n.CountryCode = x.CountryCode
		}
		out.ByCity = append(out.ByCity, NamedCityCount{CityCount: x, CityName: n})
		i, ok := countries[x.CountryCode]
		if !ok {
			i = len(out.ByCountry)
			countries[x.CountryCode] = i
			out.ByCountry = append(out.ByCountry, CountryCount{Code: x.CountryCode, Name: n.Country})
		}
		out.ByCountry[i].Businesses += x.Businesses
		out.ByCountry[i].Active += x.Active
	}
	sort.SliceStable(out.ByCountry, func(i, j int) bool {
		x, y := out.ByCountry[i], out.ByCountry[j]
		return x.Businesses > y.Businesses || (x.Businesses == y.Businesses && x.Code < y.Code)
	})
	return out, nil
}
