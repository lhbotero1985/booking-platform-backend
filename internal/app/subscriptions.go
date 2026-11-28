package app

import (
	"github.com/jackc/pgx/v5/pgxpool"

	profcontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	subscontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// NewSubscriptionsService wires the subscriptions use cases (ADR-0018).
func NewSubscriptionsService(pool *pgxpool.Pool, authz application.Authorizer) *application.Service {
	return application.NewService(postgres.NewStore(pool), authz, clock.System{})
}

// LinkPlanLimits connects plans and professionals (ADR-0023): the professionals module bounds the
// ACTIVE professionals of a business by its plan, and a plan change checks that they fit.
func LinkPlanLimits(
	subs interface {
		subscontract.ProfessionalLimits
		SetProfessionalCounter(profcontract.ActiveCounter)
	},
	profs interface {
		profcontract.ActiveCounter
		SetPlanLimits(subscontract.ProfessionalLimits)
	},
) {
	subs.SetProfessionalCounter(profs)
	profs.SetPlanLimits(subs)
}
