package app

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	businesses "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/contract"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/email"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/evolution"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/simulated"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/infrastructure/whatsapp"
	professionals "github.com/lhbotero1985/booking-platform-backend/internal/modules/professionals/contract"
	schedapp "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
	schedpg "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/infrastructure/postgres"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/config"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/mail"
)

// NewNotificationsService wires the notification use cases (T7.1). WhatsApp goes through the
// Cloud API of Meta when its credentials are configured (T7.2); otherwise through the simulated
// sender, and nothing leaves the server. Emails (T7.6) go through the SMTP server of the
// environment (Mailpit in QA).
func NewNotificationsService(cfg config.Config, pool *pgxpool.Pool, jobs postgres.JobInserter, appointments SchedulingForNotifications,
	reminders application.ReminderSettings, recipients application.Recipients, authz identity.Authorizer, logger *slog.Logger,
) (*application.Service, error) {
	n := cfg.Notifications
	wa := WhatsAppSender(cfg, logger)
	mailer, err := mail.NewSMTP(mail.Config{
		Host: cfg.SMTP.Host, Port: cfg.SMTP.Port, From: cfg.SMTP.From,
		Username: cfg.SMTP.Username, Password: cfg.SMTP.Password, TLSMode: cfg.SMTP.TLSMode,
	})
	if err != nil {
		return nil, err
	}
	return application.NewService(application.Deps{
		Store:        postgres.NewStore(pool, jobs),
		Appointments: appointments,
		Replies:      appointments,
		TextSender:   wa,
		Reminders:    reminders,
		Recipients:   recipients,
		Senders: map[domain.Channel]application.Sender{
			domain.ChannelWhatsApp: wa,
			domain.ChannelEmail: email.New(mailer, email.Config{
				AppDownloadURL: cfg.AppDownloadURL, LinksBaseURL: cfg.PublicAPIURL, RescheduleURL: cfg.AppointmentRescheduleURL,
				ReviewURL: cfg.AppointmentReviewURL, BusinessPageBaseURL: cfg.PublicAppURL,
			}),
		},
		// Evolution API: its messages carry the single-use codes, as links (W1) or reply buttons (W2).
		WhatsAppLinks:  n.WhatsAppProviderName() == config.WhatsAppProviderEvolution,
		RescheduleLink: rescheduleLink(cfg),
		Policy: application.Policy{
			EmailEnabled: n.EmailEnabled, WhatsAppEnabled: n.WhatsAppEnabled, WhatsAppAllowlist: n.WhatsAppAllowlist,
			WhatsAppMonthlyLimit: n.WhatsAppMonthlyLimit, WhatsAppDailyLimit: n.WhatsAppDailyLimit,
		},
		Clock: clock.System{},
		Authz: authz,
	}), nil
}

// rescheduleLink answers the "Cambiar hora" button (W2); nil without Evolution's buttons.
func rescheduleLink(c config.Config) func(string) string {
	n := c.Notifications
	if n.WhatsAppProviderName() != config.WhatsAppProviderEvolution || !n.EvolutionButtons {
		return nil
	}
	ec := evolution.Config{LinksBaseURL: c.PublicAPIURL, RescheduleURL: c.AppointmentRescheduleURL}
	return func(tok string) string { return evolution.RescheduleLink(ec, tok) }
}

// NewEmailRecipients resolves the addresses of the appointment emails (T7.6): an account's email
// in identity, a professional's account in professionals.
func NewEmailRecipients(accounts identity.Accounts, profs professionals.Agenda) application.Recipients {
	return emailRecipients{accounts: accounts, profs: profs}
}

type emailRecipients struct {
	accounts identity.Accounts
	profs    professionals.Agenda
}

func (r emailRecipients) AccountEmail(ctx context.Context, userID uuid.UUID) (string, error) {
	return r.accounts.AccountEmail(ctx, userID)
}

func (r emailRecipients) ProfessionalEmail(ctx context.Context, businessID, professionalID uuid.UUID) (string, error) {
	userID, err := r.profs.ProfessionalUserID(ctx, businessID, professionalID)
	if errors.Is(err, professionals.ErrProfessionalNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return r.accounts.AccountEmail(ctx, userID)
}

func (r emailRecipients) ProfessionalAccount(ctx context.Context, businessID, professionalID uuid.UUID) (uuid.UUID, error) {
	userID, err := r.profs.ProfessionalUserID(ctx, businessID, professionalID)
	if errors.Is(err, professionals.ErrProfessionalNotFound) {
		return uuid.Nil, nil
	}
	return userID, err
}

// SchedulingForNotifications is what notifications reads and does in scheduling.
type SchedulingForNotifications interface {
	scheduling.Appointments
	scheduling.CustomerReplies
}

// WhatsAppDelivery sends templates and free-text answers.
type WhatsAppDelivery interface {
	application.Sender
	application.TextSender
}

// WhatsAppSender is the configured provider (W1): Evolution API, Meta when its credentials are set,
// the simulated sender otherwise. Only the choice is logged, never a token or key.
func WhatsAppSender(c config.Config, logger *slog.Logger) WhatsAppDelivery {
	cfg := c.Notifications
	switch cfg.WhatsAppProviderName() {
	case config.WhatsAppProviderEvolution:
		logger.Info("whatsapp sender", slog.String("provider", "evolution"), slog.Bool("enabled", cfg.WhatsAppEnabled),
			slog.String("instance", cfg.EvolutionInstance), slog.Duration("interval", cfg.EvolutionSendInterval),
			slog.Bool("buttons", cfg.EvolutionButtons), slog.Int("allowlist", len(cfg.WhatsAppAllowlist)))
		return evolution.New(evolution.Config{
			BaseURL: cfg.EvolutionAPIURL, APIKey: cfg.EvolutionAPIKey, Instance: cfg.EvolutionInstance,
			Interval: cfg.EvolutionSendInterval, LinksBaseURL: c.PublicAPIURL, RescheduleURL: c.AppointmentRescheduleURL,
			Buttons: cfg.EvolutionButtons, BusinessPageBaseURL: c.PublicAppURL,
		})
	case config.WhatsAppProviderSimulated:
		logger.Info("whatsapp sender", slog.String("provider", "simulated"), slog.Bool("enabled", cfg.WhatsAppEnabled))
		return simulated.New(logger)
	}
	logger.Info("whatsapp sender", slog.String("provider", "meta"), slog.Bool("enabled", cfg.WhatsAppEnabled),
		slog.String("graph_version", cfg.WhatsAppGraphVersion), slog.Int("allowlist", len(cfg.WhatsAppAllowlist)))
	return whatsapp.New(whatsapp.Config{
		BaseURL: cfg.WhatsAppAPIBaseURL, GraphVersion: cfg.WhatsAppGraphVersion,
		PhoneNumberID: cfg.WhatsAppPhoneNumberID, AccessToken: cfg.WhatsAppAccessToken,
	})
}

// LinkNotifications makes every recorded change of an appointment queue its messages, in the
// same transaction. Call once, before serving.
func LinkNotifications(sched interface {
	AddEventListener(scheduling.EventListener)
}, l scheduling.EventListener) {
	sched.AddEventListener(l)
}

// NewSchedulingReader is the part of scheduling the worker needs: the current state of an
// appointment with the names of its business and professional (T7.3), and the customer's answers
// to the reminder's buttons (T7.5).
func NewSchedulingReader(pool *pgxpool.Pool, authz identity.Authorizer, biz businesses.PublicBooking, profs professionals.Agenda) *schedapp.Service {
	return schedapp.NewService(schedapp.Deps{Store: schedpg.NewStore(pool), Authz: authz, Businesses: biz, Professionals: profs, Clock: clock.System{}})
}

// WhatsAppStateChecker reads the connection state of the WhatsApp gateway (Evolution API, W1).
type WhatsAppStateChecker interface {
	State(ctx context.Context) (string, error)
}

// EvolutionCheckInterval is how often the worker checks that the phone is still linked.
const EvolutionCheckInterval = 15 * time.Minute

// StartWhatsAppMonitor checks the Evolution instance at start and every interval until ctx ends
// (W1). A phone that is not linked (state other than "open") is logged as an error: messages wait
// and are retried meanwhile, so someone has to scan the QR again. With reply buttons (W2) each
// check also points the instance's webhook at the API (idempotent: it survives a recreated
// instance). Nothing to do for other providers.
func StartWhatsAppMonitor(ctx context.Context, cfg config.Config, logger *slog.Logger) {
	n := cfg.Notifications
	if n.WhatsAppProviderName() != config.WhatsAppProviderEvolution || !n.WhatsAppEnabled {
		return
	}
	c := evolution.New(evolution.Config{BaseURL: n.EvolutionAPIURL, APIKey: n.EvolutionAPIKey, Instance: n.EvolutionInstance})
	var gw WhatsAppStateChecker = c
	if n.EvolutionButtons {
		gw = evolutionGateway{Client: c, url: n.EvolutionWebhookURL, token: n.EvolutionWebhookToken}
	}
	go MonitorWhatsApp(ctx, gw, EvolutionCheckInterval, logger)
}

// evolutionGateway is the client plus the webhook it keeps configured (W2).
type evolutionGateway struct {
	*evolution.Client
	url, token string
}

func (g evolutionGateway) EnsureWebhook(ctx context.Context) error {
	return g.SetWebhook(ctx, g.url, g.token)
}

// webhookKeeper keeps the gateway's webhook pointed at the API (W2).
type webhookKeeper interface {
	EnsureWebhook(ctx context.Context) error
}

// MonitorWhatsApp runs the checks of StartWhatsAppMonitor.
func MonitorWhatsApp(ctx context.Context, c WhatsAppStateChecker, every time.Duration, logger *slog.Logger) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		checkWhatsApp(ctx, c, logger)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func checkWhatsApp(ctx context.Context, c WhatsAppStateChecker, logger *slog.Logger) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	state, err := c.State(cctx)
	switch {
	case ctx.Err() != nil:
	case err != nil:
		logger.ErrorContext(ctx, "whatsapp gateway unreachable", slog.String("provider", "evolution"), slog.String("error", err.Error()))
	case state != "open":
		logger.ErrorContext(ctx, "whatsapp phone not linked: scan the QR again", slog.String("provider", "evolution"), slog.String("state", state))
	default:
		logger.InfoContext(ctx, "whatsapp phone linked", slog.String("provider", "evolution"))
	}
	if k, ok := c.(webhookKeeper); ok && err == nil && ctx.Err() == nil {
		if err := k.EnsureWebhook(cctx); err != nil {
			logger.ErrorContext(ctx, "whatsapp webhook not configured: button answers will not arrive",
				slog.String("provider", "evolution"), slog.String("error", err.Error()))
		}
	}
}
