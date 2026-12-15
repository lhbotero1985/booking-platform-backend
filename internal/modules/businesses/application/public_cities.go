package application

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
)

// PublicCitiesTTL is how long the list of public cities is served from memory: a crawler (the
// sitemap) cannot make every request walk all the businesses.
const PublicCitiesTTL = time.Minute

// publicCitiesBatch bounds how many businesses one entitlement or offering check covers.
const publicCitiesBatch = 500

// BusinessCity is the city of an ACTIVE business.
type BusinessCity struct {
	BusinessID, CityID uuid.UUID
}

// PublicCitiesTx is the persistence of the public cities.
type PublicCitiesTx interface {
	// ActiveBusinessCities returns the city of every ACTIVE business.
	ActiveBusinessCities(ctx context.Context) ([]BusinessCity, error)
}

// PublicCity is a city where the public search finds businesses, and how many.
type PublicCity struct {
	ID, DivisionID uuid.UUID
	Name           string
	Businesses     int
}

// publicCitiesCache keeps the last list of public cities.
type publicCitiesCache struct {
	mu     sync.Mutex
	at     time.Time
	cities []PublicCity
}

// PublicCities lists the active cities with at least one business the public search shows
// (ACTIVE, entitled and with something to book, as SearchPublic), the most businesses first,
// then by name. With thousands of cities, it is how the sitemap and the QA helpers find the
// businesses without walking the whole geography. Cached for PublicCitiesTTL.
func (s *Service) PublicCities(ctx context.Context) ([]PublicCity, error) {
	c := &s.publicCities
	c.mu.Lock()
	defer c.mu.Unlock()
	now := s.clock.Now()
	if c.cities != nil && now.Sub(c.at) < PublicCitiesTTL {
		return c.cities, nil
	}
	cities, err := s.publicCitiesNow(ctx)
	if err != nil {
		return nil, err
	}
	c.at, c.cities = now, cities
	return cities, nil
}

func (s *Service) publicCitiesNow(ctx context.Context) ([]PublicCity, error) {
	var all []BusinessCity
	if err := s.store.WithinTx(ctx, func(ctx context.Context, tx Tx) (err error) {
		all, err = tx.ActiveBusinessCities(ctx)
		return err
	}); err != nil {
		return nil, err
	}
	counts := map[uuid.UUID]int{}
	for start := 0; start < len(all); start += publicCitiesBatch {
		batch := all[start:min(start+publicCitiesBatch, len(all))]
		ids := make([]uuid.UUID, len(batch))
		for i, b := range batch {
			ids[i] = b.BusinessID
		}
		entitled, err := s.entitlements.EntitledAmong(ctx, ids)
		if err != nil {
			return nil, err
		}
		offered, err := s.offered(ctx, ids)
		if err != nil {
			return nil, err
		}
		for _, b := range batch {
			if entitled[b.BusinessID] && offered(b.BusinessID) {
				counts[b.CityID]++
			}
		}
	}
	ids := make([]uuid.UUID, 0, len(counts))
	for id := range counts {
		ids = append(ids, id)
	}
	names := map[uuid.UUID]string{}
	if s.cityNames != nil && len(ids) > 0 {
		n, err := s.cityNames.CityNames(ctx, ids)
		if err != nil {
			return nil, err
		}
		for id, cn := range n {
			names[id] = cn.City
		}
	}
	out := make([]PublicCity, 0, len(ids))
	for _, id := range ids {
		place, err := s.places.PlaceOfCity(ctx, id)
		if err != nil || !place.Active {
			continue // unknown or inactive city (or its division or country): not offered
		}
		out = append(out, PublicCity{ID: id, DivisionID: place.DivisionID, Name: names[id], Businesses: counts[id]})
	}
	sort.Slice(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if x.Businesses != y.Businesses {
			return x.Businesses > y.Businesses
		}
		if x.Name != y.Name {
			return x.Name < y.Name
		}
		return x.ID.String() < y.ID.String()
	})
	return out, nil
}
