// Package config loads and validates process configuration from environment variables.
//
// Invalid or missing configuration makes Load return an error that lists every problem, so
// the process fails fast at startup instead of misbehaving later.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/platform/secretbox"
)

// Env identifies the deployment environment.
type Env string

// Supported environments.
const (
	EnvDevelopment Env = "development"
	EnvTest        Env = "test"
	EnvQA          Env = "qa"
	EnvProduction  Env = "production"
)

// IsDeployed reports whether the environment runs on shared infrastructure (QA or PROD),
// where stricter rules apply.
func (e Env) IsDeployed() bool {
	return e == EnvQA || e == EnvProduction
}

// HTTP holds HTTP server settings.
type HTTP struct {
	Addr               string
	ReadHeaderTimeout  time.Duration
	ReadTimeout        time.Duration
	WriteTimeout       time.Duration
	IdleTimeout        time.Duration
	ShutdownTimeout    time.Duration
	MaxBodyBytes       int64
	CORSAllowedOrigins []string
	// TrustedProxies are the reverse proxies (Caddy) whose X-Forwarded-For is believed.
	// Empty: the TCP peer is the client.
	TrustedProxies []netip.Prefix
}

// Database holds PostgreSQL settings. URLs contain credentials: never log them.
type Database struct {
	// URL is used by the runtime (API and worker), with DML-only privileges in QA/PROD.
	URL string
	// MigratorURL is used only by "migrate"; falls back to URL when empty.
	MigratorURL    string
	MaxConns       int32
	ConnectTimeout time.Duration
}

// Worker holds settings for cmd/worker.
type Worker struct {
	// ShutdownTimeout is how long running jobs may finish after SIGTERM before being canceled.
	ShutdownTimeout time.Duration
}

// Argon2 holds password hashing cost (ADR-0006). Bounds match the hasher's accepted limits.
type Argon2 struct {
	MemoryKiB   uint32
	Iterations  uint32
	Parallelism uint8
	// MaxConcurrent caps simultaneous hash computations (each allocates MemoryKiB).
	MaxConcurrent int
}

// RateLimit configures the in-memory limits (security.md §3). Limits are per client key (IPv4
// address or IPv6 /64) except the login backoff, which is per email+client.
type RateLimit struct {
	// APIPerMinute / APIBurst: general limit for every route except health probes.
	APIPerMinute int
	APIBurst     int
	// AuthPerMinute / AuthBurst: strict limit shared by login, register, email verification and
	// password endpoints.
	AuthPerMinute int
	AuthBurst     int
	// MaxKeys bounds each in-memory table (memory DoS protection).
	MaxKeys int
	// LoginBackoffThreshold consecutive failures start the backoff (1 s, doubling) capped at
	// LoginBackoffMax.
	LoginBackoffThreshold int
	LoginBackoffMax       time.Duration
}

// SMTP configures transactional email. QA/PROD must use TLS (starttls or tls).
type SMTP struct {
	Host     string
	Port     int
	From     string
	Username string
	Password string
	TLSMode  string
}

// Notifications switches the delivery channels per environment (notifications.md §3, T7.1).
type Notifications struct {
	// EmailEnabled: false skips every appointment email (T7.6; default true).
	EmailEnabled bool
	// WhatsAppEnabled: false skips every WhatsApp message (default; DEV).
	WhatsAppEnabled bool
	// WhatsAppAllowlist: when set, the only numbers (E.164) WhatsApp may write to (QA).
	WhatsAppAllowlist []string
	// T7.9 (P16, the platform pays WhatsApp): messages a business may send per month unless the
	// platform administrator set its own cap (default 500; 0 = no default cap), and messages the
	// whole platform may send per day (default 0 = no cap).
	WhatsAppMonthlyLimit int
	WhatsAppDailyLimit   int
	// WhatsApp Cloud API (T7.2). Without an access token the simulated sender is used. Outside
	// production a token requires WhatsAppAllowlist, so QA never writes to a synthetic number.
	WhatsAppAccessToken       string // secret: never logged nor echoed in errors
	WhatsAppPhoneNumberID     string
	WhatsAppBusinessAccountID string
	WhatsAppAPIBaseURL        string // https://graph.facebook.com
	WhatsAppGraphVersion      string // v23.0
	// Webhook (T7.5): App Secret of the Meta app (checks X-Hub-Signature-256) and the verify
	// token Meta sends when the URL is registered. Both secret; both or none (none: 404).
	WhatsAppAppSecret          string
	WhatsAppWebhookVerifyToken string
	// WhatsAppProvider picks the delivery (W1): "" (auto: Meta when its token is set, otherwise
	// simulated), "meta", "evolution" or "simulated".
	WhatsAppProvider string
	// Evolution API (W1, ADR-0037): a self-hosted WhatsApp Web gateway used as a bridge while Meta
	// approves the business. Reached only on the internal Docker network. Outside production it
	// also requires WhatsAppAllowlist.
	EvolutionAPIURL   string // http://evolution:8080
	EvolutionAPIKey   string // secret: never logged nor echoed in errors
	EvolutionInstance string
	// EvolutionSendInterval is the minimum pause between two messages (a random part is added) so
	// the number does not look like a bulk sender.
	EvolutionSendInterval time.Duration
	// W2 (ADR-0038, Evolution 2.4): EvolutionButtons sends the customer's actions as reply buttons;
	// their answers come back to the API's internal webhook, authenticated with
	// EvolutionWebhookToken (API: verifies it; worker: configures it in Evolution, pointing at
	// EvolutionWebhookURL).
	EvolutionButtons      bool
	EvolutionWebhookToken string // secret: never logged nor echoed in errors
	EvolutionWebhookURL   string // http://booka-api:8080/webhooks/evolution
}

// WhatsApp providers.
const (
	WhatsAppProviderMeta      = "meta"
	WhatsAppProviderEvolution = "evolution"
	WhatsAppProviderSimulated = "simulated"
)

// Providers of the WhatsApp assistant's new numbers (ASSISTANT_PROVIDER, ADR-0041).
const (
	AssistantProviderEvolution = "evolution"
	AssistantProviderMeta      = "meta"
)

// CheckAPI adds the checks of the settings only the API receives (the worker runs without them):
// with the assistant on Meta, the customers' messages come back through Meta's webhook, signed
// with WHATSAPP_APP_SECRET. Values are never echoed.
func (c Config) CheckAPI() error {
	a := c.Assistant
	if a.Enabled && a.Provider == AssistantProviderMeta && c.Notifications.WhatsAppAppSecret == "" {
		return errors.New("invalid configuration: WHATSAPP_APP_SECRET: is required when ASSISTANT_PROVIDER is meta (the customers' messages come back through Meta's webhook)")
	}
	return nil
}

// WhatsAppConfigured reports whether the Meta credentials are present.
func (n Notifications) WhatsAppConfigured() bool { return n.WhatsAppAccessToken != "" }

// WhatsAppProviderName is the delivery in use: the explicit choice, or Meta when its token is set
// and the simulated sender otherwise.
func (n Notifications) WhatsAppProviderName() string {
	switch {
	case n.WhatsAppProvider != "":
		return n.WhatsAppProvider
	case n.WhatsAppConfigured():
		return WhatsAppProviderMeta
	}
	return WhatsAppProviderSimulated
}

// Config is the full process configuration.
type Config struct {
	Env       Env
	LogLevel  slog.Level
	HTTP      HTTP
	Database  Database
	Worker    Worker
	Argon2    Argon2
	SMTP      SMTP
	RateLimit RateLimit
	// Notifications switches WhatsApp and push.
	Notifications Notifications
	// Assistant is the WhatsApp assistant of the businesses (ADR-0039, ADR-0040).
	Assistant Assistant
	// AppDownloadURL is where GET /app redirects (store page of the app, P40); empty shows a
	// "coming soon" page.
	AppDownloadURL string
	// PublicAPIURL is the public origin of this API: the links of the appointment emails open its
	// pages (T7.7). AppointmentRescheduleURL, optional, is the frontend's page that picks a new
	// time (it receives ?token=); without it the API's page points to the app.
	PublicAPIURL             string
	AppointmentRescheduleURL string
	// AppointmentReviewURL, optional, is the frontend's page where the customer reviews a
	// completed appointment (it receives ?appointmentId=; 2026-11-28).
	AppointmentReviewURL string
	// PublicAppURL is the base URL of the client app used in email links (/verify-email, …).
	PublicAppURL string
	// MediaDir is the directory of the images of businesses and professionals (server's disk,
	// decision of the user 2026-11-27).
	MediaDir string
	// Payments of the plans (11B.2, ADR-0024).
	Payments Payments
	// ClinicalToken signs the tokens of Booka Clínica (ADR-0034).
	ClinicalToken ClinicalToken
	// Prospecting searches Google Places for businesses that could use Booka (ADR-0045).
	Prospecting Prospecting
}

// Prospecting configures the platform administrator's prospecting (ADR-0045).
type Prospecting struct {
	// GooglePlacesKey (PROSPECTING_GOOGLE_PLACES_KEY) is the server key of Google Places API
	// (New); secret, never logged. Without it the sweeps do not run. "fake" (development and test
	// only) answers with synthetic places, without calling Google.
	GooglePlacesKey string
	// GooglePlacesURL (PROSPECTING_GOOGLE_PLACES_URL) overrides Google's base URL (tests).
	GooglePlacesURL string
	// Cities (PROSPECTING_CITIES, default "cali") are the cities swept: cali, jamundi, yumbo,
	// palmira (D1).
	Cities []string
	// MonthlyBudgetUSD (PROSPECTING_MONTHLY_BUDGET_USD, default 10) caps the estimated Google cost
	// of a month (D6).
	MonthlyBudgetUSD int
}

// ProspectingFakeKey makes prospecting use synthetic places (development and test).
const ProspectingFakeKey = "fake"

// Assistant configures the WhatsApp assistant (BOT1). It uses the Evolution API server of
// Notifications (EVOLUTION_API_URL and EVOLUTION_API_KEY), one instance per business.
type Assistant struct {
	// Enabled is the platform's switch (ASSISTANT_ENABLED, default off).
	Enabled bool
	// Allowlist (E.164) are the only numbers the assistant answers; required outside production.
	Allowlist []string
	// MaxInstances caps the linked numbers (ASSISTANT_MAX_INSTANCES; capacity test of BOT0: 5).
	MaxInstances int
	// WebhookToken authenticates Evolution's calls to the assistant's webhook (API: verifies it;
	// both processes configure it in each instance, pointing at WebhookURL). Secret: never logged.
	WebhookToken string
	WebhookURL   string
	// BOT2 (ADR-0040): with AnthropicAPIKey (ANTHROPIC_API_KEY; secret, never logged) the free text
	// is answered by Claude (Model, ASSISTANT_MODEL, default claude-haiku-5-5; Effort,
	// ASSISTANT_EFFORT, default medium: the user's choice of 2026-12-18 after the evaluation).
	// Without a key the
	// assistant keeps the menu of BOT1. MaxMessagesPerHour (ASSISTANT_MAX_MESSAGES_PER_HOUR) caps
	// what one number gets answered by the model per hour.
	AnthropicAPIKey    string
	Model              string
	Effort             string
	MaxMessagesPerHour int
	// BOT2a: with OpenAIAPIKey (OPENAI_API_KEY; secret, never logged) the worker transcribes voice
	// notes with TranscribeModel (ASSISTANT_TRANSCRIBE_MODEL, default gpt-transcribe). Without a
	// key the customer is asked to write instead.
	OpenAIAPIKey    string
	TranscribeModel string
	// BOT7 (ADR-0041): Provider links the new numbers (ASSISTANT_PROVIDER: evolution, the
	// default, or meta: the WhatsApp Cloud API with the WHATSAPP_* settings of Notifications).
	// Each number keeps the provider it was linked with.
	Provider string
	// BOT7 M4: with MetaAppID (META_APP_ID) and MetaSignupConfigID
	// (META_EMBEDDED_SIGNUP_CONFIG_ID), public values, the owners connect their own number with
	// Meta's Embedded Signup; MetaTokenKey (ASSISTANT_META_TOKEN_KEY, 32 bytes in base64; secret,
	// never logged) seals their business tokens. The API and the worker need the same key.
	MetaAppID          string
	MetaSignupConfigID string
	MetaTokenKey       []byte
}

// ClinicalToken configures the Ed25519 key that signs the tokens of Booka Clínica (ADR-0034).
// Without a key the tokens are disabled, except in development and test, where cmd/api uses a
// random key per process.
type ClinicalToken struct {
	// SigningKey is the 32-byte Ed25519 seed (CLINICAL_TOKEN_SIGNING_KEY, base64url). Secret:
	// never logged nor echoed in errors.
	SigningKey []byte
	// KeyID identifies the key in the JWKS and in each token (rotation).
	KeyID string
	// TTL is how long a token is valid (1 to 15 minutes; default 5).
	TTL time.Duration
	// AnchorPublicKey is the 32-byte Ed25519 public key of Booka Clínica that signs the anchors
	// of its access log (CLINICAL_ANCHOR_PUBLIC_KEY, base64url; C3.0, CQ7). Without it the anchor
	// routes answer 404.
	AnchorPublicKey []byte
}

// Payments configures the payment gateway of the plans (ADR-0024).
type Payments struct {
	// Gateway: "fake" (simulated; the default outside production, refused in production),
	// "wompi" (ADR-0036) or "" (payments not available).
	Gateway string
	// WebhookSecret signs the simulated gateway's events; empty with "fake" gets a random one per
	// process.
	WebhookSecret string
	// ReturnURL is the frontend's page the payer comes back to (it receives ?businessId=&paymentId=).
	ReturnURL string
	// Wompi configures the Wompi gateway (only with Gateway "wompi").
	Wompi Wompi
}

// Wompi environments (ADR-0036): each has its API and the prefixes of its keys.
const (
	WompiSandbox    = "sandbox"
	WompiProduction = "production"
)

// Wompi holds the keys and secrets of the Wompi gateway (ADR-0036). The values are never logged
// nor echoed in errors.
type Wompi struct {
	// Env is WompiSandbox or WompiProduction (required in production).
	Env             string
	PublicKey       string
	PrivateKey      string
	EventsSecret    string
	IntegritySecret string
}

// APIBaseURL is the Wompi API of the environment.
func (w Wompi) APIBaseURL() string {
	if w.Env == WompiProduction {
		return "https://production.wompi.co/v1"
	}
	return "https://sandbox.wompi.co/v1"
}

// Load reads configuration using getenv (usually os.Getenv) and validates it.
func Load(getenv func(string) string) (Config, error) {
	p := parser{getenv: getenv}

	cfg := Config{
		Env:      p.env("APP_ENV"),
		LogLevel: p.logLevel("LOG_LEVEL", slog.LevelInfo),
		HTTP: HTTP{
			Addr:               p.str("HTTP_ADDR", ":8080"),
			ReadHeaderTimeout:  p.duration("HTTP_READ_HEADER_TIMEOUT", 5*time.Second),
			ReadTimeout:        p.duration("HTTP_READ_TIMEOUT", 15*time.Second),
			WriteTimeout:       p.duration("HTTP_WRITE_TIMEOUT", 30*time.Second),
			IdleTimeout:        p.duration("HTTP_IDLE_TIMEOUT", 120*time.Second),
			ShutdownTimeout:    p.duration("HTTP_SHUTDOWN_TIMEOUT", 20*time.Second),
			MaxBodyBytes:       p.int64("HTTP_MAX_BODY_BYTES", 1<<20),
			CORSAllowedOrigins: p.list("CORS_ALLOWED_ORIGINS"),
			TrustedProxies:     p.prefixes("TRUSTED_PROXIES"),
		},
		Database: Database{
			URL:            p.postgresURL("DATABASE_URL", true),
			MigratorURL:    p.postgresURL("DATABASE_MIGRATOR_URL", false),
			MaxConns:       int32(p.intRange("DB_MAX_CONNS", 10, 1, 100)), //nolint:gosec // bounded to [1,100]
			ConnectTimeout: p.duration("DB_CONNECT_TIMEOUT", 5*time.Second),
		},
		Worker: Worker{
			ShutdownTimeout: p.duration("WORKER_SHUTDOWN_TIMEOUT", 30*time.Second),
		},
		//nolint:gosec // every value is bounded by intRange before the conversion
		Argon2: Argon2{
			MemoryKiB:     uint32(p.intRange("ARGON2_MEMORY_KIB", 64*1024, 19*1024, 256*1024)),
			Iterations:    uint32(p.intRange("ARGON2_ITERATIONS", 3, 2, 10)),
			Parallelism:   uint8(p.intRange("ARGON2_PARALLELISM", 2, 1, 16)),
			MaxConcurrent: int(p.intRange("ARGON2_MAX_CONCURRENT", 4, 1, 64)),
		},
		SMTP: SMTP{
			Host:     p.str("SMTP_HOST", "localhost"),
			Port:     int(p.intRange("SMTP_PORT", 1025, 1, 65535)),
			From:     p.str("SMTP_FROM", "Booka <no-reply@booking.local>"),
			Username: p.str("SMTP_USERNAME", ""),
			Password: p.str("SMTP_PASSWORD", ""),
			TLSMode:  p.str("SMTP_TLS", "none"),
		},
		RateLimit: RateLimit{
			APIPerMinute:          int(p.intRange("RATE_LIMIT_API_PER_MINUTE", 300, 10, 100_000)),
			APIBurst:              int(p.intRange("RATE_LIMIT_API_BURST", 100, 1, 100_000)),
			AuthPerMinute:         int(p.intRange("RATE_LIMIT_AUTH_PER_MINUTE", 10, 1, 1_000)),
			AuthBurst:             int(p.intRange("RATE_LIMIT_AUTH_BURST", 10, 1, 1_000)),
			MaxKeys:               int(p.intRange("RATE_LIMIT_MAX_KEYS", 100_000, 1_000, 10_000_000)),
			LoginBackoffThreshold: int(p.intRange("LOGIN_BACKOFF_THRESHOLD", 5, 1, 100)),
			LoginBackoffMax:       p.duration("LOGIN_BACKOFF_MAX", 15*time.Minute),
		},
		PublicAppURL: p.str("PUBLIC_APP_URL", "http://localhost:3000"),
		MediaDir:     p.str("MEDIA_DIR", "./data/media"),
		Payments: Payments{
			WebhookSecret: strings.TrimSpace(p.getenv("PAYMENT_WEBHOOK_SECRET")),
			ReturnURL:     p.str("PAYMENT_RETURN_URL", ""),
		},
		AppDownloadURL: p.str("APP_DOWNLOAD_URL", ""),
		PublicAPIURL:   strings.TrimRight(p.str("PUBLIC_API_URL", "http://localhost:8080"), "/"),

		AppointmentRescheduleURL: p.str("APPOINTMENT_RESCHEDULE_URL", ""),
		AppointmentReviewURL:     p.str("APPOINTMENT_REVIEW_URL", ""),
		Notifications: Notifications{
			EmailEnabled:               p.boolean("NOTIFICATIONS_EMAIL_ENABLED", true),
			WhatsAppEnabled:            p.boolean("WHATSAPP_ENABLED", false),
			WhatsAppAllowlist:          p.phones("WHATSAPP_ALLOWLIST"),
			WhatsAppMonthlyLimit:       int(p.intRange("WHATSAPP_MONTHLY_LIMIT", 500, 0, 100000)),
			WhatsAppDailyLimit:         int(p.intRange("WHATSAPP_DAILY_LIMIT", 0, 0, 1000000)),
			WhatsAppAccessToken:        strings.TrimSpace(p.getenv("WHATSAPP_ACCESS_TOKEN")),
			WhatsAppPhoneNumberID:      p.str("WHATSAPP_PHONE_NUMBER_ID", ""),
			WhatsAppBusinessAccountID:  p.str("WHATSAPP_BUSINESS_ACCOUNT_ID", ""),
			WhatsAppAPIBaseURL:         strings.TrimRight(p.str("WHATSAPP_API_BASE_URL", "https://graph.facebook.com"), "/"),
			WhatsAppGraphVersion:       p.str("WHATSAPP_GRAPH_VERSION", "v23.0"),
			WhatsAppAppSecret:          strings.TrimSpace(p.getenv("WHATSAPP_APP_SECRET")),
			WhatsAppWebhookVerifyToken: strings.TrimSpace(p.getenv("WHATSAPP_WEBHOOK_VERIFY_TOKEN")),
			WhatsAppProvider:           strings.ToLower(p.str("WHATSAPP_PROVIDER", "")),
			EvolutionAPIURL:            strings.TrimRight(p.str("EVOLUTION_API_URL", ""), "/"),
			EvolutionAPIKey:            strings.TrimSpace(p.getenv("EVOLUTION_API_KEY")),
			EvolutionInstance:          p.str("EVOLUTION_INSTANCE", ""),
			EvolutionSendInterval:      time.Duration(p.intRange("EVOLUTION_SEND_INTERVAL_SECONDS", 4, 0, 120)) * time.Second,
			EvolutionButtons:           p.boolean("EVOLUTION_BUTTONS", false),
			EvolutionWebhookToken:      strings.TrimSpace(p.getenv("EVOLUTION_WEBHOOK_TOKEN")),
			EvolutionWebhookURL:        p.str("EVOLUTION_WEBHOOK_URL", "http://booka-api:8080/webhooks/evolution"),
		},
	}
	cfg.Assistant = Assistant{
		Enabled:      p.boolean("ASSISTANT_ENABLED", false),
		Allowlist:    p.phones("ASSISTANT_ALLOWLIST"),
		MaxInstances: int(p.intRange("ASSISTANT_MAX_INSTANCES", 5, 0, 500)),
		WebhookToken: strings.TrimSpace(p.getenv("EVOLUTION_ASSISTANT_WEBHOOK_TOKEN")),
		WebhookURL:   p.str("EVOLUTION_ASSISTANT_WEBHOOK_URL", "http://booka-api:8080/webhooks/evolution/assistant"),

		AnthropicAPIKey:    strings.TrimSpace(p.getenv("ANTHROPIC_API_KEY")),
		Model:              p.str("ASSISTANT_MODEL", "claude-haiku-5-5"),
		Effort:             p.str("ASSISTANT_EFFORT", "medium"),
		MaxMessagesPerHour: int(p.intRange("ASSISTANT_MAX_MESSAGES_PER_HOUR", 30, 1, 500)),

		OpenAIAPIKey:    strings.TrimSpace(p.getenv("OPENAI_API_KEY")),
		TranscribeModel: p.str("ASSISTANT_TRANSCRIBE_MODEL", "gpt-transcribe"),
		Provider:        strings.ToLower(p.str("ASSISTANT_PROVIDER", AssistantProviderEvolution)),

		MetaAppID:          strings.TrimSpace(p.getenv("META_APP_ID")),
		MetaSignupConfigID: strings.TrimSpace(p.getenv("META_EMBEDDED_SIGNUP_CONFIG_ID")),
	}
	if k := strings.TrimSpace(p.getenv("ASSISTANT_META_TOKEN_KEY")); k != "" {
		key, err := secretbox.ParseKey(k)
		if err != nil {
			p.fail("ASSISTANT_META_TOKEN_KEY", "must be 32 bytes in base64 (openssl rand -base64 32)")
		}
		cfg.Assistant.MetaTokenKey = key
	}
	if cfg.Database.MigratorURL == "" {
		cfg.Database.MigratorURL = cfg.Database.URL
	}
	p.payments(&cfg)
	cfg.ClinicalToken = p.clinicalToken()
	cfg.Prospecting = p.prospecting(cfg.Env)

	p.validateOrigins(cfg.Env, cfg.HTTP.CORSAllowedOrigins)
	p.validateSMTP(cfg.Env, cfg.SMTP)
	p.validatePublicURL(cfg.Env, "PUBLIC_APP_URL", cfg.PublicAppURL)
	p.validatePublicURL(cfg.Env, "PUBLIC_API_URL", cfg.PublicAPIURL)
	for name, u := range map[string]string{"APPOINTMENT_RESCHEDULE_URL": cfg.AppointmentRescheduleURL, "APPOINTMENT_REVIEW_URL": cfg.AppointmentReviewURL} {
		if u == "" {
			continue
		}
		if pu, err := url.Parse(u); err != nil || pu.Scheme != "https" || pu.Host == "" || pu.RawQuery != "" || pu.Fragment != "" {
			p.fail(name, "must be an absolute https URL without query or fragment")
		}
	}
	p.validateWhatsApp(cfg.Env, cfg.Notifications)
	p.validateWebhook(cfg.Notifications)
	p.validateAssistant(cfg.Env, cfg.Assistant, cfg.Notifications)
	if u := cfg.AppDownloadURL; u != "" {
		if pu, err := url.Parse(u); err != nil || pu.Scheme != "https" || pu.Host == "" {
			p.fail("APP_DOWNLOAD_URL", "must be an absolute https URL")
		}
	}
	if m := cfg.RateLimit.LoginBackoffMax; m < time.Second || m > 24*time.Hour {
		p.fail("LOGIN_BACKOFF_MAX", "must be between 1s and 24h")
	}
	if cfg.HTTP.MaxBodyBytes <= 0 {
		p.fail("HTTP_MAX_BODY_BYTES", "must be greater than zero")
	}

	if err := errors.Join(p.errs...); err != nil {
		return Config{}, fmt.Errorf("invalid configuration: %w", err)
	}
	return cfg, nil
}

// payments reads PAYMENT_GATEWAY (default "fake" outside production) and validates the payments.
func (p *parser) payments(cfg *Config) {
	def := "fake"
	if cfg.Env == EnvProduction {
		def = ""
	}
	gw := strings.ToLower(strings.TrimSpace(p.getenv("PAYMENT_GATEWAY")))
	if p.getenv("PAYMENT_GATEWAY") == "" {
		gw = def
	}
	switch gw {
	case "none":
		gw = ""
	case "", "fake":
	case "wompi":
		cfg.Payments.Wompi = p.wompi(cfg.Env)
	default:
		p.fail("PAYMENT_GATEWAY", `must be "fake", "wompi" or "none"`)
	}
	if gw == "fake" && cfg.Env == EnvProduction {
		p.fail("PAYMENT_GATEWAY", "the simulated gateway is not allowed in production")
	}
	cfg.Payments.Gateway = gw
	if cfg.Payments.ReturnURL == "" {
		cfg.Payments.ReturnURL = strings.TrimRight(cfg.PublicAppURL, "/") + "/pagos/resultado"
	}
	if u, err := url.Parse(cfg.Payments.ReturnURL); err != nil || u.Host == "" || u.RawQuery != "" || u.Fragment != "" ||
		(u.Scheme != "https" && (cfg.Env.IsDeployed() || u.Scheme != "http")) {
		p.fail("PAYMENT_RETURN_URL", "must be an absolute URL (https when deployed) without query or fragment")
	}
}

// wompi reads WOMPI_* (ADR-0036): all four keys are required and their prefixes must belong to
// WOMPI_ENV, so a sandbox key never reaches production nor the other way round. Values are never
// echoed.
func (p *parser) wompi(env Env) Wompi {
	w := Wompi{
		Env:             strings.ToLower(p.str("WOMPI_ENV", WompiSandbox)),
		PublicKey:       p.str("WOMPI_PUBLIC_KEY", ""),
		PrivateKey:      p.str("WOMPI_PRIVATE_KEY", ""),
		EventsSecret:    p.str("WOMPI_EVENTS_SECRET", ""),
		IntegritySecret: p.str("WOMPI_INTEGRITY_SECRET", ""),
	}
	var stage string
	switch w.Env {
	case WompiSandbox:
		stage = "test"
		if env == EnvProduction {
			p.fail("WOMPI_ENV", "must be production in production")
		}
	case WompiProduction:
		stage = "prod"
	default:
		p.fail("WOMPI_ENV", `must be "sandbox" or "production"`)
		return w
	}
	for _, k := range []struct{ key, value, prefix string }{
		{"WOMPI_PUBLIC_KEY", w.PublicKey, "pub_" + stage + "_"},
		{"WOMPI_PRIVATE_KEY", w.PrivateKey, "prv_" + stage + "_"},
		{"WOMPI_EVENTS_SECRET", w.EventsSecret, stage + "_events_"},
		{"WOMPI_INTEGRITY_SECRET", w.IntegritySecret, stage + "_integrity_"},
	} {
		switch {
		case k.value == "":
			p.fail(k.key, "is required with PAYMENT_GATEWAY=wompi")
		case !strings.HasPrefix(k.value, k.prefix) || len(k.value) == len(k.prefix):
			p.fail(k.key, "must start with "+k.prefix+" (WOMPI_ENV="+w.Env+")")
		}
	}
	return w
}

// clinicalToken reads CLINICAL_TOKEN_*; the key's value is never echoed.
func (p *parser) clinicalToken() ClinicalToken {
	ct := ClinicalToken{
		KeyID: p.str("CLINICAL_TOKEN_KEY_ID", ""),
		TTL:   p.duration("CLINICAL_TOKEN_TTL", 5*time.Minute),
	}
	if ct.TTL < time.Minute || ct.TTL > 15*time.Minute {
		p.fail("CLINICAL_TOKEN_TTL", "must be between 1m and 15m")
	}
	if pub := strings.TrimRight(strings.TrimSpace(p.getenv("CLINICAL_ANCHOR_PUBLIC_KEY")), "="); pub != "" {
		key, err := base64.RawURLEncoding.DecodeString(pub)
		if err != nil || len(key) != 32 {
			p.fail("CLINICAL_ANCHOR_PUBLIC_KEY", "must be a 32-byte Ed25519 public key in base64url")
		} else {
			ct.AnchorPublicKey = key
		}
	}
	raw := strings.TrimRight(strings.TrimSpace(p.getenv("CLINICAL_TOKEN_SIGNING_KEY")), "=")
	if raw == "" {
		if ct.KeyID != "" {
			p.fail("CLINICAL_TOKEN_SIGNING_KEY", "is required when CLINICAL_TOKEN_KEY_ID is set")
		}
		return ct
	}
	key, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(key) != 32 {
		p.fail("CLINICAL_TOKEN_SIGNING_KEY", "must be a 32-byte Ed25519 seed in base64url (value not shown)")
		return ct
	}
	if !clinicalKeyID.MatchString(ct.KeyID) {
		p.fail("CLINICAL_TOKEN_KEY_ID", "is required with the key: 1-64 letters, digits, '.', '_' or '-'")
	}
	ct.SigningKey = key
	return ct
}

var clinicalKeyID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

type parser struct {
	getenv func(string) string
	errs   []error
}

// prospectingCities are the city keys prospecting knows (domain.Cities).
var prospectingCities = map[string]bool{"cali": true, "jamundi": true, "yumbo": true, "palmira": true}

var googleKey = regexp.MustCompile(`^[A-Za-z0-9_-]{20,100}$`)

func (p *parser) prospecting(env Env) Prospecting {
	out := Prospecting{
		GooglePlacesKey:  strings.TrimSpace(p.getenv("PROSPECTING_GOOGLE_PLACES_KEY")),
		GooglePlacesURL:  strings.TrimRight(p.str("PROSPECTING_GOOGLE_PLACES_URL", ""), "/"),
		Cities:           p.list("PROSPECTING_CITIES"),
		MonthlyBudgetUSD: int(p.intRange("PROSPECTING_MONTHLY_BUDGET_USD", 10, 0, 500)),
	}
	switch k := out.GooglePlacesKey; {
	case k == "":
	case k == ProspectingFakeKey:
		if env.IsDeployed() {
			p.fail("PROSPECTING_GOOGLE_PLACES_KEY", "the fake key is only for development and test")
		}
	case !googleKey.MatchString(k):
		p.fail("PROSPECTING_GOOGLE_PLACES_KEY", "must be 20-100 letters, digits, - or _")
	}
	if len(out.Cities) == 0 {
		out.Cities = []string{"cali"}
	}
	for i, c := range out.Cities {
		out.Cities[i] = strings.ToLower(c)
		if !prospectingCities[out.Cities[i]] {
			p.fail("PROSPECTING_CITIES", "unknown city (cali, jamundi, yumbo, palmira)")
		}
	}
	if u := out.GooglePlacesURL; u != "" {
		if pu, err := url.Parse(u); err != nil || pu.Host == "" || (pu.Scheme != "https" && (env.IsDeployed() || pu.Scheme != "http")) {
			p.fail("PROSPECTING_GOOGLE_PLACES_URL", "must be an absolute https URL")
		}
	}
	return out
}

func (p *parser) fail(key, msg string) {
	p.errs = append(p.errs, fmt.Errorf("%s: %s", key, msg))
}

func (p *parser) str(key, def string) string {
	if v := strings.TrimSpace(p.getenv(key)); v != "" {
		return v
	}
	return def
}

func (p *parser) env(key string) Env {
	v := Env(strings.TrimSpace(p.getenv(key)))
	switch v {
	case EnvDevelopment, EnvTest, EnvQA, EnvProduction:
		return v
	case "":
		p.fail(key, "is required (development, test, qa, production)")
	default:
		p.fail(key, fmt.Sprintf("unsupported value %q (development, test, qa, production)", v))
	}
	return ""
}

func (p *parser) logLevel(key string, def slog.Level) slog.Level {
	v := strings.TrimSpace(p.getenv(key))
	if v == "" {
		return def
	}
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(v)); err != nil {
		p.fail(key, fmt.Sprintf("invalid level %q (debug, info, warn, error)", v))
		return def
	}
	return lvl
}

func (p *parser) duration(key string, def time.Duration) time.Duration {
	v := strings.TrimSpace(p.getenv(key))
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		p.fail(key, fmt.Sprintf("invalid positive duration %q (e.g. 15s)", v))
		return def
	}
	return d
}

func (p *parser) int64(key string, def int64) int64 {
	v := strings.TrimSpace(p.getenv(key))
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil {
		p.fail(key, fmt.Sprintf("invalid integer %q", v))
		return def
	}
	return n
}

func (p *parser) intRange(key string, def, minV, maxV int64) int64 {
	n := p.int64(key, def)
	if n < minV || n > maxV {
		p.fail(key, fmt.Sprintf("must be between %d and %d", minV, maxV))
		return def
	}
	return n
}

// postgresURL validates a connection URL without ever echoing it (it carries a password).
func (p *parser) postgresURL(key string, required bool) string {
	v := strings.TrimSpace(p.getenv(key))
	if v == "" {
		if required {
			p.fail(key, "is required (postgres://user:password@host:port/db)")
		}
		return ""
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "postgres" && u.Scheme != "postgresql") || u.Host == "" || strings.Trim(u.Path, "/") == "" {
		p.fail(key, "must be a postgres:// URL with host and database name (value not shown)")
		return ""
	}
	return v
}

func (p *parser) list(key string) []string {
	var out []string
	for item := range strings.SplitSeq(p.getenv(key), ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func (p *parser) boolean(key string, def bool) bool {
	switch v := strings.ToLower(strings.TrimSpace(p.getenv(key))); v {
	case "":
		return def
	case "true", "1", "yes":
		return true
	case "false", "0", "no":
		return false
	default:
		p.fail(key, fmt.Sprintf("invalid boolean %q (true or false)", v))
		return def
	}
}

// e164 is an international phone number: + and 8 to 15 digits.
var e164 = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

// phones parses a comma-separated list of E.164 numbers; the values are never echoed in errors.
func (p *parser) phones(key string) []string {
	out := p.list(key)
	for i, n := range out {
		if !e164.MatchString(n) {
			p.fail(key, fmt.Sprintf("entry %d is not an E.164 number (+ and 8 to 15 digits)", i+1))
		}
	}
	return out
}

// validateOrigins accepts only exact origins (scheme://host[:port]). Wildcards are rejected
// everywhere because the API uses credentials; plain http is only allowed outside QA/PROD.
func (p *parser) validateOrigins(env Env, origins []string) {
	const key = "CORS_ALLOWED_ORIGINS"
	for _, o := range origins {
		if o == "*" {
			p.fail(key, "wildcard origin is not allowed")
			continue
		}
		u, err := url.Parse(o)
		if err != nil || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
			p.fail(key, fmt.Sprintf("invalid origin %q (expected scheme://host[:port])", o))
			continue
		}
		switch u.Scheme {
		case "https":
		case "http":
			if env.IsDeployed() {
				p.fail(key, fmt.Sprintf("origin %q must use https in %s", o, env))
			}
		default:
			p.fail(key, fmt.Sprintf("origin %q has unsupported scheme", o))
		}
	}
}

func (p *parser) validateSMTP(env Env, s SMTP) {
	switch s.TLSMode {
	case "none", "starttls", "tls":
	default:
		p.fail("SMTP_TLS", fmt.Sprintf("unsupported value %q (none, starttls, tls)", s.TLSMode))
	}
	// QA delivers to Mailpit on the private compose network (no real email leaves QA, decision of
	// 2026-11-19); production must reach a real provider over TLS.
	if env == EnvProduction && s.TLSMode == "none" {
		p.fail("SMTP_TLS", "must be starttls or tls in production")
	}
	if (s.Username == "") != (s.Password == "") {
		p.fail("SMTP_USERNAME", "SMTP_USERNAME and SMTP_PASSWORD must be set together")
	}
}

func (p *parser) validatePublicURL(env Env, key, raw string) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.RawQuery != "" || u.Fragment != "" {
		p.fail(key, "must be an absolute http(s) URL without query or fragment")
		return
	}
	if env.IsDeployed() && u.Scheme != "https" {
		p.fail(key, fmt.Sprintf("must use https in %s", env))
	}
}

var (
	metaID       = regexp.MustCompile(`^[0-9]{5,30}$`)
	graphVersion = regexp.MustCompile(`^v[0-9]{1,3}\.[0-9]$`)
	metaToken    = regexp.MustCompile(`^[A-Za-z0-9_-]{20,1000}$`)
)

var (
	appSecret   = regexp.MustCompile(`^[0-9a-f]{32}$`)
	verifyToken = regexp.MustCompile(`^[A-Za-z0-9_-]{16,200}$`)
)

// validateWebhook: the webhook's secrets go together; values are never echoed.
func (p *parser) validateWebhook(n Notifications) {
	switch {
	case n.WhatsAppAppSecret == "" && n.WhatsAppWebhookVerifyToken == "":
		return
	case !appSecret.MatchString(n.WhatsAppAppSecret):
		p.fail("WHATSAPP_APP_SECRET", "must be the 32-character App Secret of the Meta app (and is required with WHATSAPP_WEBHOOK_VERIFY_TOKEN)")
	}
	if !verifyToken.MatchString(n.WhatsAppWebhookVerifyToken) {
		p.fail("WHATSAPP_WEBHOOK_VERIFY_TOKEN", "must be 16-200 letters, digits, - or _ (and is required with WHATSAPP_APP_SECRET)")
	}
}

// validateWhatsApp checks the provider and its settings; values are never echoed.
func (p *parser) validateWhatsApp(env Env, n Notifications) {
	switch n.WhatsAppProvider {
	case "", WhatsAppProviderMeta, WhatsAppProviderSimulated:
	case WhatsAppProviderEvolution:
		p.validateEvolution(env, n)
	default:
		p.fail("WHATSAPP_PROVIDER", "must be meta, evolution or simulated (or empty)")
	}
	if n.EvolutionWebhookToken != "" && !evolutionKey.MatchString(n.EvolutionWebhookToken) {
		p.fail("EVOLUTION_WEBHOOK_TOKEN", "must be 32-200 letters, digits, - or _")
	}
	if n.WhatsAppProvider == WhatsAppProviderMeta && !n.WhatsAppConfigured() {
		p.fail("WHATSAPP_ACCESS_TOKEN", "is required when WHATSAPP_PROVIDER is meta")
	}
	if !n.WhatsAppConfigured() {
		if n.WhatsAppPhoneNumberID != "" {
			p.fail("WHATSAPP_ACCESS_TOKEN", "is required when WHATSAPP_PHONE_NUMBER_ID is set")
		}
		return
	}
	if !metaToken.MatchString(n.WhatsAppAccessToken) {
		p.fail("WHATSAPP_ACCESS_TOKEN", "has an invalid format")
	}
	if !metaID.MatchString(n.WhatsAppPhoneNumberID) {
		p.fail("WHATSAPP_PHONE_NUMBER_ID", "must be the numeric phone number id from Meta (not the phone number)")
	}
	if n.WhatsAppBusinessAccountID != "" && !metaID.MatchString(n.WhatsAppBusinessAccountID) {
		p.fail("WHATSAPP_BUSINESS_ACCOUNT_ID", "must be numeric")
	}
	if !graphVersion.MatchString(n.WhatsAppGraphVersion) {
		p.fail("WHATSAPP_GRAPH_VERSION", "must look like v23.0")
	}
	if u, err := url.Parse(n.WhatsAppAPIBaseURL); err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" ||
		(u.Scheme != "https" && (env.IsDeployed() || u.Scheme != "http")) {
		p.fail("WHATSAPP_API_BASE_URL", "must be an https origin (http only outside QA/PROD)")
	}
	if env != EnvProduction && len(n.WhatsAppAllowlist) == 0 {
		p.fail("WHATSAPP_ALLOWLIST", fmt.Sprintf("is required in %s when WhatsApp credentials are set", env))
	}
}

var (
	evolutionInstance = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
	evolutionKey      = regexp.MustCompile(`^[A-Za-z0-9_-]{32,200}$`)
)

// validateEvolution checks the Evolution API settings (W1); values are never echoed. Its URL is
// an internal origin (http allowed: the service is only on the Docker network).
func (p *parser) validateEvolution(env Env, n Notifications) {
	if u, err := url.Parse(n.EvolutionAPIURL); err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil ||
		(u.Scheme != "http" && u.Scheme != "https") {
		p.fail("EVOLUTION_API_URL", "must be an http(s) origin, e.g. http://evolution:8080")
	}
	if !evolutionKey.MatchString(n.EvolutionAPIKey) {
		p.fail("EVOLUTION_API_KEY", "must be 32-200 letters, digits, - or _")
	}
	if !evolutionInstance.MatchString(n.EvolutionInstance) {
		p.fail("EVOLUTION_INSTANCE", "must be 1-64 letters, digits, - or _")
	}
	if env != EnvProduction && len(n.WhatsAppAllowlist) == 0 {
		p.fail("WHATSAPP_ALLOWLIST", fmt.Sprintf("is required in %s when WHATSAPP_PROVIDER is evolution", env))
	}
	if !n.EvolutionButtons {
		return
	}
	if n.EvolutionWebhookToken == "" {
		p.fail("EVOLUTION_WEBHOOK_TOKEN", "is required when EVOLUTION_BUTTONS is true (the answers come back through it)")
	}
	if u, err := url.Parse(n.EvolutionWebhookURL); err != nil || u.Host == "" || u.RawQuery != "" || u.User != nil ||
		(u.Scheme != "http" && u.Scheme != "https") {
		p.fail("EVOLUTION_WEBHOOK_URL", "must be an http(s) URL, e.g. http://booka-api:8080/webhooks/evolution")
	}
}

// validateAssistant checks the WhatsApp assistant's settings (BOT1); values are never echoed.
var (
	anthropicKey  = regexp.MustCompile(`^[A-Za-z0-9_-]{20,300}$`)
	modelName     = regexp.MustCompile(`^claude-[a-z0-9-]{1,60}$`)
	openAIKey     = regexp.MustCompile(`^sk-[A-Za-z0-9_-]{20,300}$`)
	transcriber   = regexp.MustCompile(`^(gpt|whisper)-[a-z0-9.-]{1,60}$`)
	metaNumericID = regexp.MustCompile(`^[0-9]{1,30}$`)
)

func (p *parser) validateAssistant(env Env, a Assistant, n Notifications) {
	if a.WebhookToken != "" && !evolutionKey.MatchString(a.WebhookToken) {
		p.fail("EVOLUTION_ASSISTANT_WEBHOOK_TOKEN", "must be 32-200 letters, digits, - or _")
	}
	if a.AnthropicAPIKey != "" && !anthropicKey.MatchString(a.AnthropicAPIKey) {
		p.fail("ANTHROPIC_API_KEY", "must be 20-300 letters, digits, - or _")
	}
	if a.OpenAIAPIKey != "" && !openAIKey.MatchString(a.OpenAIAPIKey) {
		p.fail("OPENAI_API_KEY", "must start with sk- and have 20-300 letters, digits, - or _")
	}
	if !transcriber.MatchString(a.TranscribeModel) {
		p.fail("ASSISTANT_TRANSCRIBE_MODEL", "must be an OpenAI transcription model id, e.g. gpt-transcribe")
	}
	if !modelName.MatchString(a.Model) {
		p.fail("ASSISTANT_MODEL", "must be a Claude model id, e.g. claude-haiku-5-5")
	}
	switch a.Effort {
	case "low", "medium", "high":
	default:
		p.fail("ASSISTANT_EFFORT", "must be low, medium or high")
	}
	switch a.Provider {
	case AssistantProviderEvolution, AssistantProviderMeta:
	default:
		p.fail("ASSISTANT_PROVIDER", "must be evolution or meta")
	}
	if a.MetaAppID != "" || a.MetaSignupConfigID != "" {
		// Embedded Signup (BOT7 M4): the code is exchanged with the app secret and the business
		// tokens are sealed with the key.
		if !metaNumericID.MatchString(a.MetaAppID) {
			p.fail("META_APP_ID", "must be the numeric app id (required with META_EMBEDDED_SIGNUP_CONFIG_ID)")
		}
		if !metaNumericID.MatchString(a.MetaSignupConfigID) {
			p.fail("META_EMBEDDED_SIGNUP_CONFIG_ID", "must be the numeric configuration id (required with META_APP_ID)")
		}
		if len(a.MetaTokenKey) == 0 {
			p.fail("ASSISTANT_META_TOKEN_KEY", "is required with META_APP_ID")
		}
		if n.WhatsAppAppSecret == "" {
			p.fail("WHATSAPP_APP_SECRET", "is required with META_APP_ID (the signup code is exchanged with it)")
		}
	}
	if !a.Enabled {
		return
	}
	if a.Provider == AssistantProviderMeta && !n.WhatsAppConfigured() {
		// Meta's numbers are sent with the access token and report back through the signed
		// webhook of Meta (ADR-0041 §3), checked by CheckAPI: only the API receives the app
		// secret. The Evolution settings below are still required: the numbers linked before
		// keep their instances.
		p.fail("WHATSAPP_ACCESS_TOKEN", "is required when ASSISTANT_PROVIDER is meta")
	}
	if u, err := url.Parse(n.EvolutionAPIURL); err != nil || u.Host == "" || u.Path != "" || u.RawQuery != "" || u.User != nil ||
		(u.Scheme != "http" && u.Scheme != "https") {
		p.fail("EVOLUTION_API_URL", "must be an http(s) origin when ASSISTANT_ENABLED is true, e.g. http://evolution:8080")
	}
	if !evolutionKey.MatchString(n.EvolutionAPIKey) {
		p.fail("EVOLUTION_API_KEY", "must be 32-200 letters, digits, - or _ when ASSISTANT_ENABLED is true")
	}
	if a.WebhookToken == "" {
		p.fail("EVOLUTION_ASSISTANT_WEBHOOK_TOKEN", "is required when ASSISTANT_ENABLED is true (the customers' messages come back through it)")
	}
	if a.WebhookToken != "" && a.WebhookToken == n.EvolutionWebhookToken {
		p.fail("EVOLUTION_ASSISTANT_WEBHOOK_TOKEN", "must differ from EVOLUTION_WEBHOOK_TOKEN")
	}
	if u, err := url.Parse(a.WebhookURL); err != nil || u.Host == "" || u.RawQuery != "" || u.User != nil ||
		(u.Scheme != "http" && u.Scheme != "https") {
		p.fail("EVOLUTION_ASSISTANT_WEBHOOK_URL", "must be an http(s) URL, e.g. http://booka-api:8080/webhooks/evolution/assistant")
	}
	if env != EnvProduction && len(a.Allowlist) == 0 {
		p.fail("ASSISTANT_ALLOWLIST", fmt.Sprintf("is required in %s when ASSISTANT_ENABLED is true", env))
	}
}

// prefixes parses a comma-separated list of IP addresses or CIDR prefixes. Catch-all prefixes
// are rejected: trusting every peer would let any client choose its own IP.
func (p *parser) prefixes(key string) []netip.Prefix {
	var out []netip.Prefix
	for _, v := range p.list(key) {
		var pfx netip.Prefix
		if strings.Contains(v, "/") {
			parsed, err := netip.ParsePrefix(v)
			if err != nil {
				p.fail(key, fmt.Sprintf("invalid prefix %q", v))
				continue
			}
			pfx = parsed.Masked()
		} else {
			ip, err := netip.ParseAddr(v)
			if err != nil {
				p.fail(key, fmt.Sprintf("invalid address %q", v))
				continue
			}
			pfx = netip.PrefixFrom(ip.Unmap(), ip.Unmap().BitLen())
		}
		if pfx.Bits() == 0 {
			p.fail(key, fmt.Sprintf("%q would trust every client", v))
			continue
		}
		out = append(out, pfx)
	}
	return out
}
