package app

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	bizpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/infrastructure/googleplaces"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/config"
)

// NewProspectingService wires the platform administrator's prospecting (ADR-0045): Google Places
// with the server key (synthetic places with the "fake" key, development only), the Booka
// businesses to hide the ones already using Booka, and identity's authorizer. jobs enqueues the
// sweeps (nil where none is started).
func NewProspectingService(cfg config.Config, pool *pgxpool.Pool, jobs postgres.JobInserter, authz application.Authorizer) *application.Service {
	var places application.Places
	switch key := cfg.Prospecting.GooglePlacesKey; key {
	case "":
	case config.ProspectingFakeKey:
		places = googleplaces.Fake{}
	default:
		places = googleplaces.New(key, cfg.Prospecting.GooglePlacesURL)
	}
	loc, err := time.LoadLocation("America/Bogota")
	if err != nil {
		loc = time.FixedZone("America/Bogota", -5*3600) // Colombia has no daylight saving time
	}
	return application.NewService(application.Deps{
		Store: postgres.NewStore(pool, jobs), Places: places, Booka: knownBusinesses{bizpg.NewStore(pool)},
		Authz: authz, Clock: clock.System{},
		Config: application.Config{
			Configured: places != nil, Cities: cfg.Prospecting.Cities,
			BudgetMicros: int64(cfg.Prospecting.MonthlyBudgetUSD) * 1_000_000, Location: loc,
		},
	})
}

// knownBusinesses gives prospecting the phone, name and city of every Booka business.
type knownBusinesses struct {
	store *bizpg.Store
}

// KnownBusinesses implements application.BookaBusinesses.
func (k knownBusinesses) KnownBusinesses(ctx context.Context) ([]application.KnownBusiness, error) {
	list, err := k.store.KnownContacts(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]application.KnownBusiness, 0, len(list))
	for _, b := range list {
		out = append(out, application.KnownBusiness{Phone: b.Phone, Name: b.Name, City: b.City})
	}
	return out, nil
}
