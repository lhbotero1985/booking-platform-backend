package app

import (
	"github.com/jackc/pgx/v5/pgxpool"

	catalog "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/infrastructure/postgres"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// NewLoyaltyService wires the loyalty use cases (ADR-0043) with identity (authorization) and the
// catalog (the services of each business).
func NewLoyaltyService(pool *pgxpool.Pool, identity application.Identity, services catalog.Services) *application.Service {
	return application.NewService(postgres.NewStore(pool), identity, services, clock.System{})
}

// LinkLoyalty makes every completed appointment add its stamp or spend its reward, and every
// canceled one or no-show return its reward, in the same transaction (FID-2); and lets the
// bookings ask for the free service of a reward (FID-3). Call on every scheduling service that
// changes appointments, before serving.
func LinkLoyalty(sched interface {
	AddEventListener(scheduling.EventListener)
	SetLoyaltyRewards(scheduling.LoyaltyRewards)
}, loyalty interface {
	scheduling.EventListener
	scheduling.LoyaltyRewards
}) {
	sched.AddEventListener(loyalty)
	sched.SetLoyaltyRewards(loyalty)
}
