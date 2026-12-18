package app

import (
	"context"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/claude"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/cloudapi"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/gateway"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/notice"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/openai"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/assistant/infrastructure/postgres"
	businesses "github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/contract"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/config"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/evolution"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/mail"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/meta"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/secretbox"
)

// AssistantIdentity is what the assistant uses of identity: the authorization of the team's
// endpoints and the names of its members (the inbox, BOT4).
type AssistantIdentity interface {
	identity.Authorizer
	identity.Team
}

// AssistantBusinesses is what the assistant reads of the businesses.
type AssistantBusinesses interface {
	businesses.PublicBooking
	businesses.Pauses
}

// NewAssistantService wires the WhatsApp assistant (BOT1, ADR-0039, ADR-0040): one Evolution
// instance per business on the server of the reminders; its events come back through the
// assistant's own webhook. With knowledge and booking (the worker: it runs the turns) and
// ANTHROPIC_API_KEY, Claude answers the free text (BOT2) and proposes bookings, cancellations and
// reschedules the customer accepts with a button (BOT3); with OPENAI_API_KEY the voice notes are
// transcribed first (BOT2a). Only the switches are logged, never a key
// or token. With notifier (the worker) the team is told by email when a customer asks for a person.
func NewAssistantService(cfg config.Config, pool *pgxpool.Pool, jobs postgres.JobInserter, biz AssistantBusinesses,
	ids AssistantIdentity, knowledge application.Knowledge, booking application.Booking, notifier application.TeamNotifier,
	logger *slog.Logger,
) *application.Service {
	a := cfg.Assistant
	var model application.Model
	if knowledge != nil && booking != nil && a.AnthropicAPIKey != "" {
		model = claude.New(claude.Config{APIKey: a.AnthropicAPIKey, Model: a.Model, Effort: a.Effort})
	}
	var transcriber application.Transcriber
	if knowledge != nil && a.OpenAIAPIKey != "" {
		transcriber = openai.New(openai.Config{APIKey: a.OpenAIAPIKey, Model: a.TranscribeModel})
	}
	// BOT7 (ADR-0041): the numbers served by Meta send with Booka's token (WHATSAPP_ACCESS_TOKEN),
	// and those a business connected itself (Embedded Signup, M4) with their own token, sealed
	// with ASSISTANT_META_TOKEN_KEY; without either their messages are not sent (PROVIDER_OFF).
	store := postgres.NewStore(pool, jobs)
	var sealer application.Sealer
	if len(a.MetaTokenKey) > 0 {
		box, err := secretbox.New(a.MetaTokenKey)
		if err != nil {
			panic("assistant: ASSISTANT_META_TOKEN_KEY passed validation but is unusable") // config.Load checks its size
		}
		sealer = box
	}
	var metaMessenger *cloudapi.Messenger
	var signup application.MetaSignup
	if n := cfg.Notifications; n.WhatsAppConfigured() || sealer != nil {
		client := meta.New(meta.Config{BaseURL: n.WhatsAppAPIBaseURL, GraphVersion: n.WhatsAppGraphVersion, AccessToken: n.WhatsAppAccessToken})
		metaMessenger = cloudapi.New(client).WithTokens(application.NewMetaTokens(store, sealer))
		if sealer != nil {
			// The worker only checks the numbers (the business token): the API also exchanges
			// codes, with META_APP_ID and WHATSAPP_APP_SECRET (config.Load requires both there).
			signup = cloudapi.NewSignup(client, a.MetaAppID, n.WhatsAppAppSecret)
		}
	}
	logger.Info("whatsapp assistant", slog.Bool("enabled", a.Enabled), slog.Int("max_instances", a.MaxInstances),
		slog.Int("allowlist", len(a.Allowlist)), slog.Bool("ai", model != nil), slog.String("model", a.Model),
		slog.String("effort", a.Effort), slog.Bool("voice", transcriber != nil), slog.String("transcribe_model", a.TranscribeModel),
		slog.String("provider", a.Provider), slog.Bool("meta", metaMessenger != nil), slog.Bool("meta_signup", signup != nil && a.MetaSignupConfigID != ""))
	gw := gateway.New(
		evolution.New(evolution.Config{BaseURL: cfg.Notifications.EvolutionAPIURL, APIKey: cfg.Notifications.EvolutionAPIKey}),
		gateway.Config{WebhookURL: a.WebhookURL, WebhookToken: a.WebhookToken},
	)
	return application.NewService(application.Deps{
		Store:       store,
		Gateway:     gw,
		Meta:        messenger(metaMessenger),
		MetaNumbers: metaNumbers(metaMessenger),
		Signup:      signup,
		Sealer:      sealer,
		Model:       model,
		Knowledge:   knowledge,
		Booking:     booking,
		Businesses:  assistantBusinesses{biz},
		Authz:       ids,
		Team:        ids,
		Notifier:    notifier,
		Transcriber: transcriber,
		Clock:       clock.System{},
		Logger:      logger,
		Config: application.Config{
			Enabled: a.Enabled, Allowlist: a.Allowlist, MaxInstances: a.MaxInstances, PublicAppURL: cfg.PublicAppURL,
			MaxMessagesPerHour: a.MaxMessagesPerHour, Provider: domain.Provider(a.Provider),
			MetaSignup:    application.MetaSignupConfig{AppID: a.MetaAppID, ConfigID: a.MetaSignupConfigID},
			BookaNumberID: cfg.Notifications.WhatsAppPhoneNumberID,
		},
	})
}

// NewAssistantNotifier emails the team of a business when a customer of its assistant asks for a
// person (BOT4), through the platform's SMTP.
func NewAssistantNotifier(cfg config.Config, team notice.Team) (*notice.Sender, error) {
	mailer, err := mail.NewSMTP(mail.Config{
		Host: cfg.SMTP.Host, Port: cfg.SMTP.Port, From: cfg.SMTP.From,
		Username: cfg.SMTP.Username, Password: cfg.SMTP.Password, TLSMode: cfg.SMTP.TLSMode,
	})
	if err != nil {
		return nil, err
	}
	return &notice.Sender{Team: team, Mailer: mailer, PortalURL: cfg.PublicAppURL}, nil
}

type assistantBusinesses struct{ biz AssistantBusinesses }

// BusinessInfo implements application.Businesses: a business answers while it is ACTIVE and its
// owner has not paused it.
func (a assistantBusinesses) BusinessInfo(ctx context.Context, businessID uuid.UUID) (application.BusinessInfo, error) {
	sums, err := a.biz.BusinessSummaries(ctx, []uuid.UUID{businessID})
	if err != nil {
		return application.BusinessInfo{}, err
	}
	s, ok := sums[businessID]
	if !ok {
		return application.BusinessInfo{}, application.ErrNotFound
	}
	paused, err := a.biz.Inactive(ctx, businessID)
	if err != nil {
		return application.BusinessInfo{}, err
	}
	return application.BusinessInfo{Name: s.Name, Slug: s.Slug, Open: s.Status == "ACTIVE" && !paused}, nil
}

// messenger and metaNumbers keep a missing Meta messenger nil as an interface.
func messenger(m *cloudapi.Messenger) application.Messenger {
	if m == nil {
		return nil
	}
	return m
}

func metaNumbers(m *cloudapi.Messenger) application.MetaNumbers {
	if m == nil {
		return nil
	}
	return m
}
