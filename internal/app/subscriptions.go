package app

import (
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	profcontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	subscontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/gateway/fake"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/postgres"
	subscriptionshttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/interfaces/http"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/config"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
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

// NewPaymentsHandler plugs the payment gateway of cfg into the subscriptions service and returns
// the payment endpoints (ADR-0024). The simulated gateway ("fake", never in production) also
// serves its checkout page.
func NewPaymentsHandler(cfg config.Config, svc *application.Service, logger *slog.Logger, requireAuth httpx.Middleware) *subscriptionshttp.Payments {
	var sim subscriptionshttp.Simulator
	if cfg.Payments.Gateway == fake.Name {
		gw := fake.New(cfg.Payments.WebhookSecret, cfg.PublicAPIURL)
		svc.SetPayments(gw, cfg.Payments.ReturnURL)
		sim = gw
	}
	return subscriptionshttp.NewPayments(svc, sim, fake.SignatureHeader, logger, requireAuth)
}
