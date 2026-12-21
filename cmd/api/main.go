// Command api runs the booking platform HTTP API.
//
// Usage:
//
//	api                      start the HTTP server (same as "api serve")
//	api serve                start the HTTP server
//	api migrate up           apply pending migrations (uses DATABASE_MIGRATOR_URL)
//	api migrate down         revert the last migration (development/test only)
//	api migrate status       list migrations and their state
//	api admin grant-platform-admin EMAIL    make an active account PLATFORM_ADMIN (audited)
//	api admin revoke-platform-admin EMAIL   remove PLATFORM_ADMIN (audited)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	_ "time/tzdata" // embedded IANA database: results must not depend on the host OS (ADR-0005)

	"github.com/jackc/pgx/v5/stdlib"

	"github.com/lhbotero1985/booking-platform-backend/internal/app"
	appversionshttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/interfaces/http"
	assistanthttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/interfaces/http"
	businesseshttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/interfaces/http"
	cataloghttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/interfaces/http"
	geographyhttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/geography/interfaces/http"
	identityhttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/interfaces/http"
	loyaltyhttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/interfaces/http"
	notificationshttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/interfaces/http"
	professionalshttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/interfaces/http"
	prospectinghttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/interfaces/http"
	schedulinghttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/interfaces/http"
	subscriptionshttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/interfaces/http"
	waitlisthttp "github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/interfaces/http"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/buildinfo"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/config"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/logging"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/migrate"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		// The logger may not exist yet (invalid config), so write a minimal JSON line.
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("api stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run(args []string) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	logger := logging.New(os.Stdout, cfg.LogLevel)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch cmd {
	case "serve":
		if err := cfg.CheckAPI(); err != nil {
			return err
		}
		return serve(ctx, cfg, logger)
	case "migrate":
		return runMigrate(ctx, cfg, logger, args[1:])
	case "admin":
		return runAdmin(ctx, cfg, logger, args[1:])
	default:
		return fmt.Errorf("unknown command %q (use: serve | migrate up|down|status | admin ...)", cmd)
	}
}

func serve(ctx context.Context, cfg config.Config, logger *slog.Logger) error {
	info := buildinfo.Get()

	pool, err := db.NewPool(ctx, db.PoolConfig{
		URL:             cfg.Database.URL,
		MaxConns:        cfg.Database.MaxConns,
		ConnectTimeout:  cfg.Database.ConnectTimeout,
		ApplicationName: "booking-api",
	})
	if err != nil {
		return err
	}
	defer pool.Close()

	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()
	migrator, err := migrate.New(sqlDB)
	if err != nil {
		return err
	}

	if err := pool.Ping(ctx); err != nil {
		// Not fatal: /readyz reports it and the pool reconnects when PostgreSQL is back.
		logger.Warn("database not reachable at startup", slog.String("error", err.Error()))
	}

	jobClient, err := jobs.NewInsertClient(pool, logger)
	if err != nil {
		return err
	}
	limiters := app.NewRateLimiters(cfg.RateLimit, clock.System{})
	identitySvc, err := app.NewIdentityService(cfg, pool, jobClient, logger, limiters.Login)
	if err != nil {
		return err
	}
	identitySvc.SetMemberLookupLimiter(limiters.Members)

	identityHandler := identityhttp.New(identitySvc, logger, identityhttp.Options{AllowedOrigins: cfg.HTTP.CORSAllowedOrigins, AuthLimiter: limiters.Auth})
	geographySvc := app.NewGeographyService(pool, identitySvc)
	appVersionsHandler := appversionshttp.New(app.NewAppVersionsService(pool, identitySvc), logger, identityHandler.RequireAuth)
	subscriptionsSvc := app.NewSubscriptionsService(pool, identitySvc)
	identitySvc.SetMemberAccess(subscriptionsSvc) // phase PG (PG-B6): inactivity of Booka Gratis
	businessesSvc := app.NewBusinessesService(pool, identitySvc, geographySvc, subscriptionsSvc)
	professionalsSvc := app.NewProfessionalsService(pool, identitySvc)
	catalogSvc := app.NewCatalogService(pool, identitySvc, businessesSvc, professionalsSvc)
	app.LinkPublicCatalog(businessesSvc, catalogSvc, professionalsSvc, businessesSvc)
	// Images of businesses and professionals: the server's disk (decision of the user, 2026-11-27).
	mediaStore, err := app.LinkMedia(cfg, businessesSvc, professionalsSvc)
	if err != nil {
		return err
	}
	schedulingSvc := app.NewSchedulingService(pool, identitySvc, businessesSvc, catalogSvc, professionalsSvc)
	schedulingSvc.SetPlanFeatures(subscriptionsSvc) // the online appointments of each plan (phase PG)
	app.LinkAgendaGuard(professionalsSvc, schedulingSvc)
	app.LinkPlanLimits(subscriptionsSvc, professionalsSvc)
	app.LinkSubscriptionMetrics(subscriptionsSvc, businessesSvc)
	// Booka Clinical by business type (CL3): included in the subscription of a business of a clinical type.
	subscriptionsSvc.SetClinicalProfiles(businessesSvc)
	// CL4: a clinical-type business's token carries its kind, name and suggested profession.
	identitySvc.SetClinicalBusinesses(businessesSvc)
	// CL6: the passes to attend an appointment in Booka Clinical.
	identitySvc.SetClinicalAppointments(schedulingSvc)
	app.LinkPatientCustomers(identitySvc, schedulingSvc, subscriptionsSvc) // PC-C17
	app.LinkMembershipBusinesses(identitySvc, businessesSvc, subscriptionsSvc)
	businessesSvc.SetCityNames(geographySvc)
	notificationsSvc, err := app.NewNotificationsService(cfg, pool, jobClient, schedulingSvc, businessesSvc,
		app.NewEmailRecipients(identitySvc, professionalsSvc), identitySvc, logger)
	if err != nil {
		return err
	}
	app.LinkNotifications(schedulingSvc, notificationsSvc)
	loyaltySvc := app.NewLoyaltyService(pool, identitySvc, catalogSvc, schedulingSvc, businessesSvc)
	app.LinkLoyalty(schedulingSvc, loyaltySvc)           // FID-2: completed appointments add stamps
	app.LinkLoyaltyNotices(loyaltySvc, notificationsSvc) // FID-5: the customer hears of each reward
	notificationsSvc.SetPlanFeatures(subscriptionsSvc)   // the WhatsApp cap of each plan (phase PG)
	// LE (ADR-0044): the waitlist; freed times are offered by the worker.
	waitlistSvc := app.NewWaitlistService(pool, jobClient, identitySvc, schedulingSvc,
		app.WaitlistAvailability{Businesses: businessesSvc, Offer: catalogSvc, Scheduling: schedulingSvc})
	app.LinkWaitlist(schedulingSvc, waitlistSvc)
	app.LinkWaitlistNotices(waitlistSvc, notificationsSvc)
	app.LinkPause(businessesSvc, identitySvc, schedulingSvc) // after LinkNotifications: the cancellations tell the customers
	app.LinkAccountDeactivation(identitySvc, schedulingSvc, professionalsSvc, businessesSvc)
	// The WhatsApp assistant of the businesses (BOT1, ADR-0039/0040).
	assistantSvc := app.NewAssistantService(cfg, pool, jobClient, businessesSvc, identitySvc, nil, nil, nil, logger)
	assistantSvc.SetPlanFeatures(subscriptionsSvc) // the assistant messages of each plan (phase PG)

	// Tokens of Booka Clínica, the clinical backend (ADR-0034).
	clinicalTokens, err := app.NewClinicalTokens(cfg, identitySvc, subscriptionsSvc, app.NewClinicalAnchorStore(pool), identityHandler.RequireAuth, logger)
	if err != nil {
		return err
	}

	handler := app.NewHTTPHandler(cfg, logger, app.Deps{
		Readiness: []app.Check{
			{Name: "database", Fn: pool.Ping},
			{Name: "migrations", Fn: migrator.Check},
		},
		Modules: []app.RouteRegistrar{
			identityHandler,
			clinicalTokens,
			geographyhttp.New(geographySvc, logger, identityHandler.RequireAuth),
			appVersionsHandler,
			businesseshttp.New(businessesSvc, logger, identityHandler.RequireAuth, limiters.Auth).WithRatings(schedulingSvc).WithDiscounts(catalogSvc).
				WithPlanFeatures(subscriptionsSvc).WithOnlineBookings(schedulingSvc),
			subscriptionshttp.New(subscriptionsSvc, logger, identityHandler.RequireAuth),
			app.NewPaymentsHandler(cfg, subscriptionsSvc, logger, identityHandler.RequireAuth),
			professionalshttp.New(professionalsSvc, logger, identityHandler.RequireAuth),
			cataloghttp.New(catalogSvc, logger, identityHandler.RequireAuth).WithRatings(schedulingSvc),
			// FID-1 (ADR-0043): the loyalty program (stamp card) of each business.
			loyaltyhttp.New(loyaltySvc, logger, identityHandler.RequireAuth),
			// LE (ADR-0044): the waitlist of the customers and of the staff.
			waitlisthttp.New(waitlistSvc, logger, identityHandler.RequireAuth),
			// PR (ADR-0045): the platform administrator's prospecting; the worker runs the sweeps.
			prospectinghttp.New(app.NewProspectingService(cfg, pool, jobClient, identitySvc), logger, identityHandler.RequireAuth),
			schedulinghttp.New(schedulingSvc, logger, identityHandler.RequireAuth),
			notificationshttp.New(notificationsSvc, logger, identityHandler.RequireAuth),
			// T7.7: the links of the appointment emails (two taps), with the strict limit.
			notificationshttp.NewLinks(notificationsSvc, notificationshttp.LinksConfig{AppDownloadURL: cfg.AppDownloadURL}, limiters.Auth, logger),
			notificationshttp.NewWebhook(notificationsSvc, notificationshttp.WebhookConfig{
				AppSecret: cfg.Notifications.WhatsAppAppSecret, VerifyToken: cfg.Notifications.WhatsAppWebhookVerifyToken,
				// BOT7 (ADR-0041 §3): the only webhook of the Meta app; the businesses' numbers go
				// to the assistant.
				BookaNumberID: cfg.Notifications.WhatsAppPhoneNumberID,
				Numbers:       assistanthttp.NewMetaReceiver(assistantSvc, logger),
			}, logger),
			// W2: the answers to the reply buttons sent through Evolution API (internal).
			notificationshttp.NewEvolutionWebhook(notificationsSvc, notificationshttp.EvolutionWebhookConfig{
				Token: cfg.Notifications.EvolutionWebhookToken, Instance: cfg.Notifications.EvolutionInstance,
			}, logger),
			assistanthttp.New(assistantSvc, logger, identityHandler.RequireAuth),
			// The events of the businesses' instances (internal).
			assistanthttp.NewWebhook(assistantSvc, cfg.Assistant.WebhookToken, logger),
		},
		APILimiter:     limiters.API,
		Media:          mediaStore.Handler(),
		AppVersionGate: appVersionsHandler.Gate,
	})
	srv := app.NewHTTPServer(ctx, cfg, logger, handler)

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("api listening",
			slog.String("addr", cfg.HTTP.Addr),
			slog.String("env", string(cfg.Env)),
			slog.String("version", info.Version),
			slog.String("commit", info.Commit),
		)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
	}

	logger.Info("api shutting down", slog.Duration("timeout", cfg.HTTP.ShutdownTimeout))
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.HTTP.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	logger.Info("api stopped cleanly")
	return nil
}

func runMigrate(ctx context.Context, cfg config.Config, logger *slog.Logger, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: api migrate up|down|status")
	}
	action := args[0]
	if action == "down" && cfg.Env.IsDeployed() {
		// QA/PROD are forward-only; reverting there requires a backup restore (rollback.md).
		return fmt.Errorf("migrate down is not allowed in %s", cfg.Env)
	}

	pool, err := db.NewPool(ctx, db.PoolConfig{
		URL:             cfg.Database.MigratorURL,
		MaxConns:        2,
		ConnectTimeout:  cfg.Database.ConnectTimeout,
		ApplicationName: "booking-migrate",
	})
	if err != nil {
		return err
	}
	defer pool.Close()
	sqlDB := stdlib.OpenDBFromPool(pool)
	defer sqlDB.Close()

	m, err := migrate.New(sqlDB)
	if err != nil {
		return err
	}

	switch action {
	case "up":
		res, err := m.Up(ctx)
		for _, r := range res {
			logger.Info("migration applied", slog.Int64("version", r.Version), slog.String("file", r.Path))
		}
		if err != nil {
			return err
		}
		logger.Info("migrations up to date", slog.Int("applied", len(res)))
	case "down":
		r, err := m.Down(ctx)
		if err != nil {
			return err
		}
		logger.Info("migration reverted", slog.Int64("version", r.Version), slog.String("file", r.Path))
	case "status":
		st, err := m.Status(ctx)
		if err != nil {
			return err
		}
		for _, s := range st {
			logger.Info("migration", slog.Int64("version", s.Version), slog.String("file", s.Path), slog.Bool("applied", s.Applied))
		}
	default:
		return fmt.Errorf("unknown migrate action %q (use: up | down | status)", action)
	}
	return nil
}

// runAdmin runs operator commands. They need server access (they run inside the api container)
// and are never exposed over HTTP.
func runAdmin(ctx context.Context, cfg config.Config, logger *slog.Logger, args []string) error {
	if len(args) >= 1 && args[0] == "convert-to-free" {
		return runConvertToFree(ctx, cfg, logger, args[1:])
	}
	if len(args) != 2 || (args[0] != "grant-platform-admin" && args[0] != "revoke-platform-admin") {
		return errors.New("usage: api admin grant-platform-admin|revoke-platform-admin EMAIL | api admin convert-to-free [--apply]")
	}
	pool, err := db.NewPool(ctx, db.PoolConfig{
		URL:             cfg.Database.URL,
		MaxConns:        2,
		ConnectTimeout:  cfg.Database.ConnectTimeout,
		ApplicationName: "booking-admin",
	})
	if err != nil {
		return err
	}
	defer pool.Close()
	svc, err := app.NewIdentityService(cfg, pool, nil, logger, nil)
	if err != nil {
		return err
	}
	grant := args[0] == "grant-platform-admin"
	if err := svc.SetPlatformAdmin(ctx, args[1], grant); err != nil {
		return err
	}
	logger.Info("platform admin updated", slog.Bool("platform_admin", grant))
	return nil
}

// runConvertToFree is the one-off command of phase PG (PG-B3): the businesses left EXPIRED or
// PENDING_PAYMENT go down to Booka Gratis with their professionals fitted. Without --apply it only
// counts them (dry run).
func runConvertToFree(ctx context.Context, cfg config.Config, logger *slog.Logger, args []string) error {
	apply := len(args) == 1 && args[0] == "--apply"
	if len(args) > 1 || (len(args) == 1 && !apply) {
		return errors.New("usage: api admin convert-to-free [--apply]")
	}
	pool, err := db.NewPool(ctx, db.PoolConfig{
		URL:             cfg.Database.URL,
		MaxConns:        2,
		ConnectTimeout:  cfg.Database.ConnectTimeout,
		ApplicationName: "booking-admin",
	})
	if err != nil {
		return err
	}
	defer pool.Close()
	identity, err := app.NewIdentityService(cfg, pool, nil, logger, nil)
	if err != nil {
		return err
	}
	subs := app.NewSubscriptionsService(pool, identity)
	app.LinkPlanLimits(subs, app.NewProfessionalsService(pool, identity))
	n, err := subs.ConvertLegacyToFree(ctx, apply)
	logger.Info("convert to Booka Gratis", slog.Bool("apply", apply), slog.Int("businesses", n))
	return err
}
