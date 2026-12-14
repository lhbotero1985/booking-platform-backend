package app

import (
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// NewAppVersionsService wires the app versions use cases (G-17). authz is the identity module's
// authorizer (contract), which also audits denied attempts.
func NewAppVersionsService(pool *pgxpool.Pool, authz application.Authorizer) *application.Service {
	return application.NewService(postgres.NewStore(pool), authz, clock.System{})
}
