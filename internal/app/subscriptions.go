package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	bizcontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/contract"
	bizpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/infrastructure/postgres"
	identitycontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	idpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/postgres"
	notifpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/postgres"
	schedpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/notice"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/mail"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/media"

	profcontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	subscontract "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/gateway/fake"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/gateway/wompi"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/postgres"
	subscriptionshttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/interfaces/http"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/config"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
)

// NewSubscriptionsService wires the subscriptions use cases (ADR-0018).
// Its store enqueues the notices to the owners with its own River insert client (ADR-0025).
func NewSubscriptionsService(pool *pgxpool.Pool, authz application.Authorizer) *application.Service {
	inserter, err := jobs.NewInsertClient(pool, slog.New(slog.DiscardHandler))
	if err != nil {
		panic(fmt.Sprintf("subscriptions: River insert client: %v", err)) // static configuration
	}
	svc := application.NewService(postgres.NewStore(pool, inserter), authz, clock.System{})
	// The identity service is also where the gateway's e-mails come from (ADR-0036).
	if e, ok := authz.(application.Emails); ok {
		svc.SetEmails(e)
	}
	return svc
}

// LinkPlanLimits connects plans and professionals (ADR-0023): the professionals module bounds the
// ACTIVE professionals of a business by its plan, and a plan change checks that they fit.
func LinkPlanLimits(
	subs interface {
		subscontract.ProfessionalLimits
		SetProfessionalCounter(profcontract.ActiveCounter)
		SetPlanFitter(profcontract.PlanFitter)
	},
	profs interface {
		profcontract.ActiveCounter
		profcontract.PlanFitter
		SetPlanLimits(subscontract.ProfessionalLimits)
	},
) {
	subs.SetProfessionalCounter(profs)
	subs.SetPlanFitter(profs) // phase PG: down to Booka Gratis, the professionals that do not fit become inactive
	profs.SetPlanLimits(subs)
}

// NewPaymentGateway builds the payment gateway of cfg (ADR-0024, ADR-0036): the simulated one,
// Wompi, or nil when payments are not available.
func NewPaymentGateway(cfg config.Config) application.PaymentGateway {
	switch cfg.Payments.Gateway {
	case fake.Name:
		return fake.New(cfg.Payments.WebhookSecret, cfg.PublicAPIURL)
	case wompi.Name:
		w := cfg.Payments.Wompi
		return wompi.New(wompi.Config{
			BaseURL: w.APIBaseURL(), PublicKey: w.PublicKey, PrivateKey: w.PrivateKey,
			EventsSecret: w.EventsSecret, IntegritySecret: w.IntegritySecret,
		})
	default:
		return nil
	}
}

// NewPaymentsHandler plugs the payment gateway of cfg into the subscriptions service and returns
// the payment endpoints (ADR-0024). The simulated gateway ("fake", never in production) also
// serves its checkout page.
func NewPaymentsHandler(cfg config.Config, svc *application.Service, logger *slog.Logger, requireAuth httpx.Middleware) *subscriptionshttp.Payments {
	var sim subscriptionshttp.Simulator
	if gw := NewPaymentGateway(cfg); gw != nil {
		svc.SetPayments(gw, cfg.Payments.ReturnURL)
		sim, _ = gw.(*fake.Gateway)
	}
	return subscriptionshttp.NewPayments(svc, sim, fake.SignatureHeader, logger, requireAuth)
}

// LinkBilling prepares the billing run of the worker (ADR-0025): the payment gateway (the
// renewal charges), the deletion of businesses whose retention ended (every module's rows in one
// transaction, then the images) and the notices to the owners, which it returns.
func LinkBilling(cfg config.Config, pool *pgxpool.Pool, svc *application.Service, owners identitycontract.OwnerEmails,
	businesses bizcontract.PublicBooking) (*notice.Sender, error) {
	if gw := NewPaymentGateway(cfg); gw != nil {
		svc.SetPayments(gw, cfg.Payments.ReturnURL)
	}
	files, err := media.NewLocal(cfg.MediaDir)
	if err != nil {
		return nil, err
	}
	svc.SetPurger(businessPurger{
		// Order: what references appointments, the appointments, the memberships, the business
		// (its professionals, catalog, subscription and payments go by ON DELETE CASCADE).
		steps: []interface {
			PurgeBusiness(ctx context.Context, businessID uuid.UUID) error
		}{notifpg.NewStore(pool, nil), schedpg.NewStore(pool), idpg.NewStore(pool, nil), bizpg.NewStore(pool)},
		files: files,
	})
	mailer, err := mail.NewSMTP(mail.Config{
		Host: cfg.SMTP.Host, Port: cfg.SMTP.Port, From: cfg.SMTP.From,
		Username: cfg.SMTP.Username, Password: cfg.SMTP.Password, TLSMode: cfg.SMTP.TLSMode,
	})
	if err != nil {
		return nil, err
	}
	return &notice.Sender{
		Owners: owners, Mailer: mailer, PortalURL: cfg.PublicAppURL,
		Businesses: func(ctx context.Context, id uuid.UUID) (notice.Business, bool, error) {
			sums, err := businesses.BusinessSummaries(ctx, []uuid.UUID{id})
			b, ok := sums[id]
			return notice.Business{Name: b.Name, TimeZone: b.TimeZone}, ok, err
		},
	}, nil
}

// businessPurger implements application.BusinessPurger.
type businessPurger struct {
	steps []interface {
		PurgeBusiness(ctx context.Context, businessID uuid.UUID) error
	}
	files interface {
		DeleteBusiness(ctx context.Context, businessID uuid.UUID) error
	}
}

// PurgeBusiness runs every module's deletion in the transaction ctx carries.
func (p businessPurger) PurgeBusiness(ctx context.Context, businessID uuid.UUID) error {
	for _, s := range p.steps {
		if err := s.PurgeBusiness(ctx, businessID); err != nil {
			return err
		}
	}
	return nil
}

// DeleteFiles removes the images of the business (after the deletion commits).
func (p businessPurger) DeleteFiles(ctx context.Context, businessID uuid.UUID) error {
	return p.files.DeleteBusiness(ctx, businessID)
}

// LinkSubscriptionMetrics gives the subscriptions metrics the names of the businesses (ADR-0027).
func LinkSubscriptionMetrics(svc *application.Service, businesses bizcontract.PublicBooking) {
	svc.SetBusinessNames(func(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]string, error) {
		sums, err := businesses.BusinessSummaries(ctx, ids)
		if err != nil {
			return nil, err
		}
		out := make(map[uuid.UUID]string, len(sums))
		for id, s := range sums {
			out[id] = s.Name
		}
		return out, nil
	})
}
