// Command worker runs River background jobs (notifications, reminders, maintenance).
//
// It refuses to start while migrations are pending (the job tables may not exist yet); the
// container orchestrator restarts it until `api migrate up` has run.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // embedded IANA database: results must not depend on the host OS (ADR-0005)

	"github.com/jackc/pgx/v5/stdlib"
	"github.com/riverqueue/river"

	"github.com/lhbotero1985/booking-platform-backend/internal/app"
	assistantapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	assistantworker "github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/worker"
	businessesworker "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/infrastructure/worker"
	identityworker "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/infrastructure/worker"
	notificationsworker "github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/worker"
	prospectingapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/application"
	prospectingworker "github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/infrastructure/worker"
	schedulingworker "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/worker"
	subscriptionsworker "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/infrastructure/worker"
	waitlistworker "github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/infrastructure/worker"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/buildinfo"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/config"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/db"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/jobs"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/logging"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/migrate"
)

func main() {
	if err := run(); err != nil {
		slog.New(slog.NewJSONHandler(os.Stderr, nil)).Error("worker stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	logger := logging.New(os.Stdout, cfg.LogLevel)
	info := buildinfo.Get()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.NewPool(ctx, db.PoolConfig{
		URL:             cfg.Database.URL,
		MaxConns:        cfg.Database.MaxConns,
		ConnectTimeout:  cfg.Database.ConnectTimeout,
		ApplicationName: "booking-worker",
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
	if err := migrator.Check(ctx); err != nil {
		if errors.Is(err, migrate.ErrPending) {
			return errors.New("pending migrations: run `api migrate up` before starting the worker")
		}
		return err
	}

	// Use cases enqueue follow-up jobs transactionally through an insert-only client (the worker
	// client cannot exist yet: it needs the registered workers).
	inserter, err := jobs.NewInsertClient(pool, logger)
	if err != nil {
		return err
	}
	identitySvc, err := app.NewIdentityService(cfg, pool, inserter, logger, nil) // the worker checks no passwords
	if err != nil {
		return err
	}

	workers := river.NewWorkers()
	if err := jobs.RegisterPlatformWorkers(workers, logger); err != nil {
		return err
	}
	if err := identityworker.Register(workers, identitySvc); err != nil {
		return err
	}
	subscriptionsSvc := app.NewSubscriptionsService(pool, identitySvc)
	// Messages name the business and the professional (T7.3).
	businessesSvc := app.NewBusinessesService(pool, identitySvc, app.NewGeographyService(pool, identitySvc), subscriptionsSvc)
	professionalsSvc := app.NewProfessionalsService(pool, identitySvc)
	app.LinkPlanLimits(subscriptionsSvc, professionalsSvc)
	// The hourly stamp of the completed setups asks the catalog (task M3).
	catalogSvc := app.NewCatalogService(pool, identitySvc, businessesSvc, professionalsSvc)
	app.LinkPublicCatalog(businessesSvc, catalogSvc, professionalsSvc, businessesSvc)
	if err := businessesworker.Register(workers, businessesSvc, logger); err != nil {
		return err
	}
	// Renewals, notices and retention (ADR-0025).
	notices, err := app.LinkBilling(cfg, pool, subscriptionsSvc, identitySvc, businessesSvc)
	if err != nil {
		return err
	}
	subscriptionsSvc.SetPauses(businessesSvc) // a business its owner paused is not renewed (ADR-0029)
	// Deleted accounts: anonymized after 30 days, with the businesses they owned alone (ADR-0029).
	if err := app.LinkAccountDeletion(cfg, pool, identitySvc, subscriptionsSvc, logger); err != nil {
		return err
	}
	if err := identityworker.RegisterPurge(workers, identitySvc); err != nil {
		return err
	}
	if err := subscriptionsworker.Register(workers, subscriptionsSvc, notices, logger); err != nil {
		return err
	}
	schedulingReader := app.NewSchedulingReader(pool, identitySvc, businessesSvc, professionalsSvc)
	notificationsSvc, err := app.NewNotificationsService(cfg, pool, inserter, schedulingReader, businessesSvc,
		app.NewEmailRecipients(identitySvc, professionalsSvc), identitySvc, logger)
	if err != nil {
		return err
	}
	// A confirmation or cancellation from WhatsApp (T7.5) is recorded like any other change.
	app.LinkNotifications(schedulingReader, notificationsSvc)
	loyaltySvc := app.NewLoyaltyService(pool, identitySvc, catalogSvc, schedulingReader, businessesSvc)
	app.LinkLoyalty(schedulingReader, loyaltySvc)        // FID-2/FID-3: the loyalty cards follow every change
	app.LinkLoyaltyNotices(loyaltySvc, notificationsSvc) // FID-5: the customer hears of each reward
	notificationsSvc.SetPlanFeatures(subscriptionsSvc)   // the WhatsApp cap of each plan (phase PG)
	if err := notificationsworker.Register(workers, notificationsSvc); err != nil {
		return err
	}
	// Evolution API (W1): warn when the phone is no longer linked.
	app.StartWhatsAppMonitor(ctx, cfg, logger)
	// FID-2 (P80): the daily notice of the appointments left open, at 20:00 of each business.
	digestSender, err := app.NewStaffDigestSender(cfg, identitySvc, professionalsSvc, businessesSvc)
	if err != nil {
		return err
	}
	schedulingReader.SetDigestSender(digestSender)
	if err := schedulingworker.Register(workers, schedulingReader, logger); err != nil {
		return err
	}
	periodic := append(append(subscriptionsworker.PeriodicJobs(), businessesworker.PeriodicJobs()...), identityworker.PeriodicJobs()...)
	periodic = append(periodic, schedulingworker.PeriodicJobs()...)
	// The WhatsApp assistant (BOT1): its turns, replies, the check of the numbers and the retention.
	// With ANTHROPIC_API_KEY its model (BOT2) reads the public catalog and availability and the
	// customer who writes, and the customer's buttons book, cancel and reschedule (BOT3); only then
	// the worker builds the full scheduling service, whose changes notify like any other.
	// The full scheduling service also gives the waitlist the public availability (LE-2).
	sched := app.NewSchedulingService(pool, identitySvc, businessesSvc, catalogSvc, professionalsSvc)
	app.LinkNotifications(sched, notificationsSvc)
	app.LinkLoyalty(sched, loyaltySvc)
	sched.SetPlanFeatures(subscriptionsSvc) // the online appointments of each plan (phase PG)
	// LE (ADR-0044): the waitlist offers the freed times and tells the customers.
	waitlistSvc := app.NewWaitlistService(pool, inserter, identitySvc, schedulingReader,
		app.WaitlistAvailability{Businesses: businessesSvc, Offer: catalogSvc, Scheduling: sched})
	app.LinkWaitlist(schedulingReader, waitlistSvc)
	app.LinkWaitlist(sched, waitlistSvc)
	app.LinkWaitlistNotices(waitlistSvc, notificationsSvc)
	if err := waitlistworker.Register(workers, waitlistSvc, logger); err != nil {
		return err
	}
	periodic = append(periodic, waitlistworker.PeriodicJobs()...)
	// PR (ADR-0045): the weekly sweep of Google Places for the administrator's prospecting.
	prospectingSvc := app.NewProspectingService(cfg, pool, inserter, identitySvc)
	if err := prospectingworker.Register(workers, prospectingSvc, logger, prospectingapp.SweepTimeout); err != nil {
		return err
	}
	periodic = append(periodic, prospectingworker.PeriodicJobs()...)
	var knowledge assistantapp.Knowledge
	var booking assistantapp.Booking
	if cfg.Assistant.AnthropicAPIKey != "" {
		knowledge = app.AssistantKnowledge{Businesses: businessesSvc, Offer: catalogSvc, Scheduling: sched}
		booking = app.AssistantBooking{Scheduling: sched}
	}
	// A customer who asks for a person: the team is told by email (BOT4).
	handoffNotifier, err := app.NewAssistantNotifier(cfg, identitySvc)
	if err != nil {
		return err
	}
	assistantSvc := app.NewAssistantService(cfg, pool, inserter, businessesSvc, identitySvc, knowledge, booking, handoffNotifier, logger)
	assistantSvc.SetPlanFeatures(subscriptionsSvc) // the assistant messages of each plan (phase PG)
	if knowledge != nil {
		assistantSvc.SetLoyalty(app.AssistantLoyalty{Loyalty: loyaltySvc})                        // FID-6: the stamp card in the chat
		assistantSvc.SetWaitlist(app.AssistantWaitlist{Scheduling: sched, Waitlist: waitlistSvc}) // LE-5: the waitlist of a full day
	}
	if err := assistantworker.Register(workers, assistantSvc); err != nil {
		return err
	}
	if cfg.Assistant.Enabled {
		periodic = append(periodic, assistantworker.PeriodicJobs(assistantapp.MonitorInterval)...)
	} else {
		periodic = append(periodic, assistantworker.PeriodicJobs(assistantapp.MonitorInterval)[1:]...) // retention only
	}
	client, err := jobs.NewWorkerClient(pool, logger, workers, river.Config{PeriodicJobs: periodic})
	if err != nil {
		return err
	}

	// Start with a context that is not canceled by the signal: shutdown is driven explicitly
	// below so running jobs get a soft stop first.
	if err := client.Start(context.WithoutCancel(ctx)); err != nil {
		return err
	}
	logger.Info("worker started",
		slog.String("env", string(cfg.Env)),
		slog.String("version", info.Version),
		slog.String("commit", info.Commit),
	)

	<-ctx.Done()
	logger.Info("worker shutting down", slog.Duration("timeout", cfg.Worker.ShutdownTimeout))

	softCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), cfg.Worker.ShutdownTimeout)
	defer cancel()
	if err := client.Stop(softCtx); err != nil {
		logger.Warn("soft stop timed out, canceling running jobs", slog.String("error", err.Error()))
		hardCtx, hardCancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer hardCancel()
		if err := client.StopAndCancel(hardCtx); err != nil {
			return err
		}
	}
	logger.Info("worker stopped cleanly")
	return nil
}
