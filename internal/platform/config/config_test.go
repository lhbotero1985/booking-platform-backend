package config

import (
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

const testDBURL = "postgres://app:s3cr3t-pass@localhost:5432/booking?sslmode=disable"

// envFrom returns a getenv backed by m. DATABASE_URL defaults to a valid value unless the
// map sets the key (an empty string means "unset").
func envFrom(m map[string]string) func(string) string {
	return func(k string) string {
		if v, ok := m[k]; ok {
			return v
		}
		if k == "DATABASE_URL" {
			return testDBURL
		}
		return ""
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{"APP_ENV": "development"}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.Env != EnvDevelopment {
		t.Errorf("Env = %q", cfg.Env)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v", cfg.LogLevel)
	}
	if cfg.HTTP.Addr != ":8080" {
		t.Errorf("Addr = %q", cfg.HTTP.Addr)
	}
	if cfg.HTTP.ReadHeaderTimeout != 5*time.Second {
		t.Errorf("ReadHeaderTimeout = %v", cfg.HTTP.ReadHeaderTimeout)
	}
	if cfg.HTTP.MaxBodyBytes != 1<<20 {
		t.Errorf("MaxBodyBytes = %d", cfg.HTTP.MaxBodyBytes)
	}
	if len(cfg.HTTP.CORSAllowedOrigins) != 0 {
		t.Errorf("CORSAllowedOrigins = %v", cfg.HTTP.CORSAllowedOrigins)
	}
	if cfg.Database.URL != testDBURL || cfg.Database.MigratorURL != testDBURL {
		t.Errorf("Database URLs not loaded / migrator fallback not applied")
	}
	if cfg.Database.MaxConns != 10 || cfg.Database.ConnectTimeout != 5*time.Second {
		t.Errorf("Database pool defaults = %d, %v", cfg.Database.MaxConns, cfg.Database.ConnectTimeout)
	}
}

func TestLoadOverrides(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{
		"APP_ENV":                  "qa",
		"LOG_LEVEL":                "debug",
		"HTTP_ADDR":                "127.0.0.1:9000",
		"HTTP_READ_TIMEOUT":        "3s",
		"HTTP_MAX_BODY_BYTES":      "2048",
		"CORS_ALLOWED_ORIGINS":     " https://business.example.com , https://admin.example.com:8443 ",
		"HTTP_SHUTDOWN_TIMEOUT":    "1m",
		"HTTP_READ_HEADER_TIMEOUT": "2s",
		"DATABASE_MIGRATOR_URL":    "postgresql://migrator:x@db:5432/booking",
		"DB_MAX_CONNS":             "25",
		"DB_CONNECT_TIMEOUT":       "2s",
		"SMTP_TLS":                 "starttls",
		"PUBLIC_APP_URL":           "https://qa.example.com",
		"PUBLIC_API_URL":           "https://api.qa.example.com",
	}))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if cfg.LogLevel != slog.LevelDebug || cfg.HTTP.Addr != "127.0.0.1:9000" ||
		cfg.HTTP.ReadTimeout != 3*time.Second || cfg.HTTP.MaxBodyBytes != 2048 ||
		cfg.HTTP.ShutdownTimeout != time.Minute || cfg.HTTP.ReadHeaderTimeout != 2*time.Second {
		t.Errorf("unexpected HTTP config: %+v", cfg.HTTP)
	}
	want := []string{"https://business.example.com", "https://admin.example.com:8443"}
	if strings.Join(cfg.HTTP.CORSAllowedOrigins, "|") != strings.Join(want, "|") {
		t.Errorf("CORSAllowedOrigins = %v, want %v", cfg.HTTP.CORSAllowedOrigins, want)
	}
	if cfg.Database.MigratorURL != "postgresql://migrator:x@db:5432/booking" ||
		cfg.Database.MaxConns != 25 || cfg.Database.ConnectTimeout != 2*time.Second {
		t.Errorf("unexpected database config (MaxConns=%d)", cfg.Database.MaxConns)
	}
}

func TestLoadInvalid(t *testing.T) {
	tests := []struct {
		name    string
		env     map[string]string
		wantErr string
	}{
		{"missing APP_ENV", map[string]string{}, "APP_ENV: is required"},
		{"unknown APP_ENV", map[string]string{"APP_ENV": "staging"}, "unsupported value"},
		{"bad log level", map[string]string{"APP_ENV": "test", "LOG_LEVEL": "loud"}, "LOG_LEVEL"},
		{"bad duration", map[string]string{"APP_ENV": "test", "HTTP_READ_TIMEOUT": "fast"}, "HTTP_READ_TIMEOUT"},
		{"negative duration", map[string]string{"APP_ENV": "test", "HTTP_IDLE_TIMEOUT": "-1s"}, "HTTP_IDLE_TIMEOUT"},
		{"bad body size", map[string]string{"APP_ENV": "test", "HTTP_MAX_BODY_BYTES": "1MB"}, "HTTP_MAX_BODY_BYTES"},
		{"zero body size", map[string]string{"APP_ENV": "test", "HTTP_MAX_BODY_BYTES": "0"}, "greater than zero"},
		{"wildcard origin", map[string]string{"APP_ENV": "development", "CORS_ALLOWED_ORIGINS": "*"}, "wildcard"},
		{"origin with path", map[string]string{"APP_ENV": "development", "CORS_ALLOWED_ORIGINS": "https://a.com/app"}, "invalid origin"},
		{"origin without scheme", map[string]string{"APP_ENV": "development", "CORS_ALLOWED_ORIGINS": "a.com"}, "invalid origin"},
		{"http origin in production", map[string]string{"APP_ENV": "production", "CORS_ALLOWED_ORIGINS": "http://a.com"}, "must use https"},
		{"missing DATABASE_URL", map[string]string{"APP_ENV": "test", "DATABASE_URL": ""}, "DATABASE_URL: is required"},
		{"non-postgres DATABASE_URL", map[string]string{"APP_ENV": "test", "DATABASE_URL": "mysql://u:p@h/db"}, "DATABASE_URL: must be a postgres"},
		{"DATABASE_URL without db name", map[string]string{"APP_ENV": "test", "DATABASE_URL": "postgres://u:p@h:5432"}, "DATABASE_URL: must be a postgres"},
		{"bad migrator URL", map[string]string{"APP_ENV": "test", "DATABASE_MIGRATOR_URL": "nope"}, "DATABASE_MIGRATOR_URL"},
		{"pool too large", map[string]string{"APP_ENV": "test", "DB_MAX_CONNS": "500"}, "DB_MAX_CONNS: must be between"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(envFrom(tt.env))
			if err == nil {
				t.Fatal("Load() error = nil, want error")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error %q does not contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadNeverLeaksDatabaseCredentials(t *testing.T) {
	_, err := Load(envFrom(map[string]string{
		"APP_ENV":               "test",
		"DATABASE_URL":          "mysql://admin:topsecret@h/db",
		"DATABASE_MIGRATOR_URL": "postgres://mig:alsosecret@h", // no db name
	}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, secret := range []string{"topsecret", "alsosecret"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("error leaks credentials: %q", err)
		}
	}
}

func TestLoadReportsAllErrors(t *testing.T) {
	_, err := Load(envFrom(map[string]string{"LOG_LEVEL": "loud", "HTTP_READ_TIMEOUT": "x", "DATABASE_URL": ""}))
	if err == nil {
		t.Fatal("expected error")
	}
	for _, key := range []string{"APP_ENV", "LOG_LEVEL", "HTTP_READ_TIMEOUT", "DATABASE_URL"} {
		if !strings.Contains(err.Error(), key) {
			t.Errorf("error %q missing %s", err, key)
		}
	}
}

func TestHTTPOriginAllowedInDevelopment(t *testing.T) {
	if _, err := Load(envFrom(map[string]string{
		"APP_ENV": "development", "CORS_ALLOWED_ORIGINS": "http://localhost:3000",
	})); err != nil {
		t.Fatalf("Load() error = %v", err)
	}
}

func TestArgon2Config(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{"APP_ENV": "test"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Argon2.MemoryKiB != 64*1024 || cfg.Argon2.Iterations != 3 || cfg.Argon2.Parallelism != 2 || cfg.Argon2.MaxConcurrent != 4 {
		t.Errorf("argon2 defaults = %+v", cfg.Argon2)
	}
	for key, val := range map[string]string{
		"ARGON2_MEMORY_KIB":     "1024", // below OWASP minimum
		"ARGON2_ITERATIONS":     "1",
		"ARGON2_PARALLELISM":    "0",
		"ARGON2_MAX_CONCURRENT": "1000",
	} {
		if _, err := Load(envFrom(map[string]string{"APP_ENV": "test", key: val})); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s=%s accepted (err %v)", key, val, err)
		}
	}
}

func TestSMTPAndPublicURLConfig(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{"APP_ENV": "development"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.SMTP.Port != 1025 || cfg.SMTP.TLSMode != "none" || cfg.PublicAppURL != "http://localhost:3000" {
		t.Errorf("dev defaults = %+v %q", cfg.SMTP, cfg.PublicAppURL)
	}
	if _, err := Load(envFrom(map[string]string{
		"APP_ENV": "qa", "SMTP_TLS": "starttls", "PUBLIC_APP_URL": "https://qa.example.com", "PUBLIC_API_URL": "https://api.example.com",
	})); err != nil {
		t.Errorf("valid QA config rejected: %v", err)
	}
	// QA uses Mailpit on the internal network without TLS.
	if _, err := Load(envFrom(map[string]string{
		"APP_ENV": "qa", "SMTP_HOST": "mailpit", "SMTP_TLS": "none", "PUBLIC_APP_URL": "https://qa.example.com", "PUBLIC_API_URL": "https://api.example.com",
	})); err != nil {
		t.Errorf("QA with Mailpit rejected: %v", err)
	}
	for name, env := range map[string]map[string]string{
		"prod without TLS":   {"APP_ENV": "production", "PUBLIC_APP_URL": "https://app.example.com", "PUBLIC_API_URL": "https://api.example.com"},
		"prod http app url":  {"APP_ENV": "production", "SMTP_TLS": "tls", "PUBLIC_APP_URL": "http://app.example.com"},
		"unknown TLS":        {"APP_ENV": "test", "SMTP_TLS": "ssl"},
		"user without pass":  {"APP_ENV": "test", "SMTP_USERNAME": "u"},
		"relative app url":   {"APP_ENV": "test", "PUBLIC_APP_URL": "/app"},
		"app url with query": {"APP_ENV": "test", "PUBLIC_APP_URL": "https://a.com/?x=1", "PUBLIC_API_URL": "https://api.example.com"},
		"port out of range":  {"APP_ENV": "test", "SMTP_PORT": "70000"},
	} {
		if _, err := Load(envFrom(env)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestRateLimitConfig(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{"APP_ENV": "test"}))
	if err != nil {
		t.Fatal(err)
	}
	want := RateLimit{APIPerMinute: 300, APIBurst: 100, AuthPerMinute: 10, AuthBurst: 10, MaxKeys: 100_000, LoginBackoffThreshold: 5, LoginBackoffMax: 15 * time.Minute}
	if cfg.RateLimit != want {
		t.Errorf("defaults = %+v", cfg.RateLimit)
	}
	cfg, err = Load(envFrom(map[string]string{"APP_ENV": "test", "RATE_LIMIT_AUTH_PER_MINUTE": "20", "LOGIN_BACKOFF_MAX": "1h"}))
	if err != nil || cfg.RateLimit.AuthPerMinute != 20 || cfg.RateLimit.LoginBackoffMax != time.Hour {
		t.Errorf("overrides = %+v, %v", cfg.RateLimit, err)
	}
	for key, val := range map[string]string{
		"RATE_LIMIT_API_PER_MINUTE":  "0",
		"RATE_LIMIT_AUTH_PER_MINUTE": "100000",
		"RATE_LIMIT_AUTH_BURST":      "0",
		"RATE_LIMIT_MAX_KEYS":        "10",
		"LOGIN_BACKOFF_THRESHOLD":    "0",
		"LOGIN_BACKOFF_MAX":          "100ms",
	} {
		if _, err := Load(envFrom(map[string]string{"APP_ENV": "test", key: val})); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s=%s accepted (err %v)", key, val, err)
		}
	}
}

func TestTrustedProxiesConfig(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{"APP_ENV": "test"}))
	if err != nil || len(cfg.HTTP.TrustedProxies) != 0 {
		t.Fatalf("default must trust nobody: %v %v", cfg.HTTP.TrustedProxies, err)
	}
	cfg, err = Load(envFrom(map[string]string{"APP_ENV": "test", "TRUSTED_PROXIES": "172.30.0.10, 10.0.0.0/8,fd00::1"}))
	if err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for _, p := range cfg.HTTP.TrustedProxies {
		got = append(got, p.String())
	}
	if strings.Join(got, " ") != "172.30.0.10/32 10.0.0.0/8 fd00::1/128" {
		t.Fatalf("prefixes = %v", got)
	}
	for _, bad := range []string{"0.0.0.0/0", "::/0", "not-an-ip", "10.0.0.0/33"} {
		if _, err := Load(envFrom(map[string]string{"APP_ENV": "test", "TRUSTED_PROXIES": bad})); err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXIES") {
			t.Errorf("%q accepted (err %v)", bad, err)
		}
	}
}

func TestNotificationsConfig(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{"APP_ENV": "development"}))
	if err != nil || cfg.Notifications.WhatsAppEnabled || len(cfg.Notifications.WhatsAppAllowlist) != 0 {
		t.Fatalf("defaults: %+v %v", cfg.Notifications, err)
	}
	// T7.6: the appointment emails are on unless turned off.
	if !cfg.Notifications.EmailEnabled {
		t.Error("emails off by default")
	}
	if cfg, err := Load(envFrom(map[string]string{"APP_ENV": "development", "NOTIFICATIONS_EMAIL_ENABLED": "false"})); err != nil || cfg.Notifications.EmailEnabled {
		t.Errorf("emails off: %v %v", cfg.Notifications.EmailEnabled, err)
	}
	cfg, err = Load(envFrom(map[string]string{"APP_ENV": "qa", "PUBLIC_APP_URL": "https://app.example.com", "PUBLIC_API_URL": "https://api.example.com", "SMTP_TLS": "starttls",
		"WHATSAPP_ENABLED": "true", "WHATSAPP_ALLOWLIST": " +573001234567, +12125550100 "}))
	if err != nil {
		t.Fatal(err)
	}
	if n := cfg.Notifications; !n.WhatsAppEnabled || len(n.WhatsAppAllowlist) != 2 || n.WhatsAppAllowlist[0] != "+573001234567" {
		t.Errorf("qa: %+v", n)
	}
	for _, v := range []string{"0", "false", "no", "FALSE"} {
		if cfg, err := Load(envFrom(map[string]string{"APP_ENV": "development", "WHATSAPP_ENABLED": v})); err != nil || cfg.Notifications.WhatsAppEnabled {
			t.Errorf("%q: %v %v", v, cfg.Notifications.WhatsAppEnabled, err)
		}
	}
	_, err = Load(envFrom(map[string]string{"APP_ENV": "development", "WHATSAPP_ENABLED": "maybe", "WHATSAPP_ALLOWLIST": "3001234567,+573001234567"}))
	if err == nil || !strings.Contains(err.Error(), "WHATSAPP_ENABLED") || !strings.Contains(err.Error(), "WHATSAPP_ALLOWLIST: entry 1") {
		t.Fatalf("invalid values: %v", err)
	}
	if strings.Contains(err.Error(), "3001234567") {
		t.Errorf("the numbers must not be echoed: %v", err)
	}
}

func TestWhatsAppCloudAPIConfig(t *testing.T) {
	const token = "EAAsecretTOKEN1234567890abc"
	qa := func(extra map[string]string) map[string]string {
		m := map[string]string{"APP_ENV": "qa", "PUBLIC_APP_URL": "https://app.example.com", "PUBLIC_API_URL": "https://api.example.com", "SMTP_TLS": "starttls"}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	cfg, err := Load(envFrom(qa(map[string]string{"WHATSAPP_ENABLED": "true", "WHATSAPP_ACCESS_TOKEN": token,
		"WHATSAPP_PHONE_NUMBER_ID": "106540352242922", "WHATSAPP_BUSINESS_ACCOUNT_ID": "102290129340398", "WHATSAPP_ALLOWLIST": "+573001234567"})))
	if err != nil {
		t.Fatal(err)
	}
	n := cfg.Notifications
	if !n.WhatsAppConfigured() || n.WhatsAppAPIBaseURL != "https://graph.facebook.com" || n.WhatsAppGraphVersion != "v23.0" ||
		n.WhatsAppPhoneNumberID != "106540352242922" || n.WhatsAppBusinessAccountID != "102290129340398" {
		t.Errorf("%+v", n)
	}

	// Outside production a token needs the allowlist; the token is never echoed.
	_, err = Load(envFrom(qa(map[string]string{"WHATSAPP_ACCESS_TOKEN": token, "WHATSAPP_PHONE_NUMBER_ID": "106540352242922"})))
	if err == nil || !strings.Contains(err.Error(), "WHATSAPP_ALLOWLIST: is required in qa") || strings.Contains(err.Error(), token) {
		t.Errorf("qa without allowlist: %v", err)
	}
	if _, err := Load(envFrom(map[string]string{"APP_ENV": "production", "PUBLIC_APP_URL": "https://app.example.com", "PUBLIC_API_URL": "https://api.example.com", "SMTP_TLS": "tls",
		"WHATSAPP_ACCESS_TOKEN": token, "WHATSAPP_PHONE_NUMBER_ID": "106540352242922"})); err != nil {
		t.Errorf("production writes to anyone: %v", err)
	}

	bad := map[string]string{
		"WHATSAPP_ACCESS_TOKEN":        "not a token!",
		"WHATSAPP_PHONE_NUMBER_ID":     "+573001234567",
		"WHATSAPP_BUSINESS_ACCOUNT_ID": "abc",
		"WHATSAPP_GRAPH_VERSION":       "latest",
		"WHATSAPP_API_BASE_URL":        "http://graph.facebook.com",
		"WHATSAPP_ALLOWLIST":           "+573001234567",
	}
	_, err = Load(envFrom(qa(bad)))
	for _, key := range []string{"WHATSAPP_ACCESS_TOKEN", "WHATSAPP_PHONE_NUMBER_ID", "WHATSAPP_BUSINESS_ACCOUNT_ID", "WHATSAPP_GRAPH_VERSION", "WHATSAPP_API_BASE_URL"} {
		if err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("%s not reported: %v", key, err)
		}
	}
	if err != nil && strings.Contains(err.Error(), "not a token") {
		t.Errorf("the token is echoed: %v", err)
	}
	// http to a local fake is fine in development; a phone number id needs a token.
	if _, err := Load(envFrom(map[string]string{"APP_ENV": "development", "WHATSAPP_ACCESS_TOKEN": token, "WHATSAPP_PHONE_NUMBER_ID": "1065403522",
		"WHATSAPP_API_BASE_URL": "http://127.0.0.1:9999", "WHATSAPP_ALLOWLIST": "+573001234567"})); err != nil {
		t.Errorf("development fake: %v", err)
	}
	if _, err := Load(envFrom(map[string]string{"APP_ENV": "development", "WHATSAPP_PHONE_NUMBER_ID": "1065403522"})); err == nil {
		t.Error("an id without a token must fail")
	}
}

func TestAppDownloadURLConfig(t *testing.T) {
	if cfg, err := Load(envFrom(map[string]string{"APP_ENV": "development"})); err != nil || cfg.AppDownloadURL != "" {
		t.Fatalf("default: %q %v", cfg.AppDownloadURL, err)
	}
	if cfg, err := Load(envFrom(map[string]string{"APP_ENV": "development", "APP_DOWNLOAD_URL": "https://apps.apple.com/app/id1"})); err != nil ||
		cfg.AppDownloadURL != "https://apps.apple.com/app/id1" {
		t.Errorf("set: %q %v", cfg.AppDownloadURL, err)
	}
	for _, bad := range []string{"http://example.com/app", "/app", "javascript:alert(1)"} {
		if _, err := Load(envFrom(map[string]string{"APP_ENV": "development", "APP_DOWNLOAD_URL": bad})); err == nil || !strings.Contains(err.Error(), "APP_DOWNLOAD_URL") {
			t.Errorf("%q accepted: %v", bad, err)
		}
	}
}

func TestWhatsAppWebhookConfig(t *testing.T) {
	secret, token := strings.Repeat("ab", 16), strings.Repeat("v", 20)
	cfg, err := Load(envFrom(map[string]string{"APP_ENV": "development", "WHATSAPP_APP_SECRET": secret, "WHATSAPP_WEBHOOK_VERIFY_TOKEN": token}))
	if err != nil || cfg.Notifications.WhatsAppAppSecret != secret || cfg.Notifications.WhatsAppWebhookVerifyToken != token {
		t.Fatalf("%v", err)
	}
	for name, env := range map[string]map[string]string{
		"secret only":  {"WHATSAPP_APP_SECRET": secret},
		"token only":   {"WHATSAPP_WEBHOOK_VERIFY_TOKEN": token},
		"bad secret":   {"WHATSAPP_APP_SECRET": "NOT-A-SECRET-but-long-enough-1234", "WHATSAPP_WEBHOOK_VERIFY_TOKEN": token},
		"short token":  {"WHATSAPP_APP_SECRET": secret, "WHATSAPP_WEBHOOK_VERIFY_TOKEN": "short"},
		"token spaces": {"WHATSAPP_APP_SECRET": secret, "WHATSAPP_WEBHOOK_VERIFY_TOKEN": "has spaces in the token"},
	} {
		env["APP_ENV"] = "development"
		_, err := Load(envFrom(env))
		if err == nil || !strings.Contains(err.Error(), "WHATSAPP_") {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if strings.Contains(err.Error(), "NOT-A-SECRET") || strings.Contains(err.Error(), "has spaces") {
			t.Errorf("%s: value echoed: %v", name, err)
		}
	}
}

// TestEmailLinksConfig (T7.7): the public origin of the API (https when deployed) and the
// optional page of the frontend that picks a new time.
func TestEmailLinksConfig(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{"APP_ENV": "development"}))
	if err != nil || cfg.PublicAPIURL != "http://localhost:8080" || cfg.AppointmentRescheduleURL != "" {
		t.Fatalf("defaults: %q %q %v", cfg.PublicAPIURL, cfg.AppointmentRescheduleURL, err)
	}
	cfg, err = Load(envFrom(map[string]string{"APP_ENV": "development", "PUBLIC_API_URL": "https://api.example.com/",
		"APPOINTMENT_RESCHEDULE_URL": "https://app.example.com/reagendar"}))
	if err != nil || cfg.PublicAPIURL != "https://api.example.com" || cfg.AppointmentRescheduleURL != "https://app.example.com/reagendar" {
		t.Errorf("set: %q %q %v", cfg.PublicAPIURL, cfg.AppointmentRescheduleURL, err)
	}
	for name, env := range map[string]map[string]string{
		"http in qa":           {"APP_ENV": "qa", "PUBLIC_APP_URL": "https://app.example.com", "SMTP_TLS": "starttls", "PUBLIC_API_URL": "http://api.example.com"},
		"not a URL":            {"APP_ENV": "development", "PUBLIC_API_URL": "api"},
		"reschedule over http": {"APP_ENV": "development", "APPOINTMENT_RESCHEDULE_URL": "http://app.example.com/r"},
		"reschedule w/ query":  {"APP_ENV": "development", "APPOINTMENT_RESCHEDULE_URL": "https://app.example.com/r?x=1"},
	} {
		if _, err := Load(envFrom(env)); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

// TestWhatsAppLimitsConfig (T7.9): 500 a month per business and no daily cap by default.
func TestWhatsAppLimitsConfig(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{"APP_ENV": "development"}))
	if err != nil || cfg.Notifications.WhatsAppMonthlyLimit != 500 || cfg.Notifications.WhatsAppDailyLimit != 0 {
		t.Fatalf("defaults: %+v %v", cfg.Notifications, err)
	}
	cfg, err = Load(envFrom(map[string]string{"APP_ENV": "development", "WHATSAPP_MONTHLY_LIMIT": "0", "WHATSAPP_DAILY_LIMIT": "2000"}))
	if err != nil || cfg.Notifications.WhatsAppMonthlyLimit != 0 || cfg.Notifications.WhatsAppDailyLimit != 2000 {
		t.Errorf("set: %+v %v", cfg.Notifications, err)
	}
	for _, env := range []map[string]string{
		{"APP_ENV": "development", "WHATSAPP_MONTHLY_LIMIT": "-1"},
		{"APP_ENV": "development", "WHATSAPP_MONTHLY_LIMIT": "100001"},
		{"APP_ENV": "development", "WHATSAPP_DAILY_LIMIT": "muchos"},
	} {
		if _, err := Load(envFrom(env)); err == nil {
			t.Errorf("%v accepted", env)
		}
	}
}

// Payments (ADR-0024): the simulated gateway by default outside production, refused in it; the
// return URL derives from PUBLIC_APP_URL.
func TestLoadPayments(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{"APP_ENV": "development", "PUBLIC_APP_URL": "http://localhost:3000/"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Payments.Gateway != "fake" || cfg.Payments.ReturnURL != "http://localhost:3000/pagos/resultado" || cfg.Payments.WebhookSecret != "" {
		t.Errorf("development payments = %+v", cfg.Payments)
	}
	cfg, err = Load(envFrom(map[string]string{"APP_ENV": "development", "PAYMENT_GATEWAY": "none", "PAYMENT_RETURN_URL": "https://app.test/pago", "PAYMENT_WEBHOOK_SECRET": " s3 "}))
	if err != nil || cfg.Payments.Gateway != "" || cfg.Payments.ReturnURL != "https://app.test/pago" || cfg.Payments.WebhookSecret != "s3" {
		t.Errorf("overrides = %+v %v", cfg.Payments, err)
	}
	for name, tc := range map[string]struct {
		env  map[string]string
		want string
	}{
		"fake in production":       {map[string]string{"APP_ENV": "production", "PAYMENT_GATEWAY": "fake"}, "not allowed in production"},
		"unknown gateway":          {map[string]string{"APP_ENV": "development", "PAYMENT_GATEWAY": "payu"}, "PAYMENT_GATEWAY"},
		"return URL with query":    {map[string]string{"APP_ENV": "development", "PAYMENT_RETURN_URL": "https://a.test/p?x=1"}, "PAYMENT_RETURN_URL"},
		"http return URL deployed": {map[string]string{"APP_ENV": "qa", "PAYMENT_RETURN_URL": "http://a.test/p"}, "PAYMENT_RETURN_URL"},
	} {
		if _, err := Load(envFrom(tc.env)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
		}
	}
	// Production without PAYMENT_GATEWAY: no payments (no simulated gateway).
	g := &parser{getenv: envFrom(map[string]string{"PUBLIC_APP_URL": "https://app.test"})}
	c := Config{Env: EnvProduction, PublicAppURL: "https://app.test"}
	g.payments(&c)
	if c.Payments.Gateway != "" || len(g.errs) != 0 {
		t.Errorf("production default = %+v %v", c.Payments, g.errs)
	}
}

// Wompi (ADR-0036): the four keys are required and their prefixes must match WOMPI_ENV; production
// only takes production keys. The values are synthetic (never real keys in tests).
func TestLoadWompi(t *testing.T) {
	sandbox := map[string]string{
		"APP_ENV": "development", "PAYMENT_GATEWAY": "wompi",
		"WOMPI_PUBLIC_KEY": "pub_test_x1", "WOMPI_PRIVATE_KEY": "prv_test_x2",
		"WOMPI_EVENTS_SECRET": "test_events_x3", "WOMPI_INTEGRITY_SECRET": "test_integrity_x4",
	}
	with := func(base map[string]string, kv ...string) map[string]string {
		out := map[string]string{}
		for k, v := range base {
			out[k] = v
		}
		for i := 0; i+1 < len(kv); i += 2 {
			out[kv[i]] = kv[i+1]
		}
		return out
	}
	cfg, err := Load(envFrom(sandbox))
	if err != nil {
		t.Fatal(err)
	}
	w := cfg.Payments.Wompi
	if cfg.Payments.Gateway != "wompi" || w.Env != WompiSandbox || w.PublicKey != "pub_test_x1" || w.PrivateKey != "prv_test_x2" ||
		w.EventsSecret != "test_events_x3" || w.IntegritySecret != "test_integrity_x4" || w.APIBaseURL() != "https://sandbox.wompi.co/v1" {
		t.Errorf("sandbox = %+v", cfg.Payments)
	}
	prod := with(sandbox, "WOMPI_ENV", "production", "WOMPI_PUBLIC_KEY", "pub_prod_x1", "WOMPI_PRIVATE_KEY", "prv_prod_x2",
		"WOMPI_EVENTS_SECRET", "prod_events_"+"x3", "WOMPI_INTEGRITY_SECRET", "prod_integrity_"+"x4")
	if cfg, err = Load(envFrom(prod)); err != nil || cfg.Payments.Wompi.APIBaseURL() != "https://production.wompi.co/v1" {
		t.Errorf("production keys = %+v %v", cfg.Payments.Wompi, err)
	}
	for name, tc := range map[string]struct {
		env  map[string]string
		want string
	}{
		"missing private key":     {with(sandbox, "WOMPI_PRIVATE_KEY", ""), "WOMPI_PRIVATE_KEY: is required"},
		"production key, sandbox": {with(sandbox, "WOMPI_PRIVATE_KEY", "prv_prod_x2"), "WOMPI_PRIVATE_KEY: must start with prv_test_"},
		"bare prefix":             {with(sandbox, "WOMPI_EVENTS_SECRET", "test_events_"), "WOMPI_EVENTS_SECRET"},
		"unknown env":             {with(sandbox, "WOMPI_ENV", "staging"), "WOMPI_ENV"},
		"sandbox key, production": {with(prod, "WOMPI_INTEGRITY_SECRET", "test_integrity_x4"), "WOMPI_INTEGRITY_SECRET"},
	} {
		_, err := Load(envFrom(tc.env))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want %q", name, err, tc.want)
			continue
		}
		for _, secret := range []string{"x2", "x3", "x4"} {
			if strings.Contains(err.Error(), secret) {
				t.Errorf("%s: the error echoes a value: %v", name, err)
			}
		}
	}
	// Sandbox keys are refused in production (a production deploy with test keys).
	g := &parser{getenv: envFrom(sandbox)}
	g.wompi(EnvProduction)
	if len(g.errs) == 0 || !strings.Contains(errors.Join(g.errs...).Error(), "must be production in production") {
		t.Errorf("sandbox in production = %v", g.errs)
	}
}

func TestClinicalTokenConfig(t *testing.T) {
	cfg, err := Load(envFrom(map[string]string{"APP_ENV": "test"}))
	if err != nil || cfg.ClinicalToken.SigningKey != nil || cfg.ClinicalToken.TTL != 5*time.Minute {
		t.Fatalf("defaults = %+v, %v", cfg.ClinicalToken, err)
	}
	// 32 zero bytes in base64url (synthetic, test only).
	const seed = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	cfg, err = Load(envFrom(map[string]string{"APP_ENV": "qa", "PUBLIC_API_URL": "https://api.qa.example.com", "PUBLIC_APP_URL": "https://qa.example.com",
		"SMTP_TLS": "starttls", "CLINICAL_TOKEN_SIGNING_KEY": seed + "=", "CLINICAL_TOKEN_KEY_ID": "qa-2026-11", "CLINICAL_TOKEN_TTL": "10m"}))
	if err != nil || len(cfg.ClinicalToken.SigningKey) != 32 || cfg.ClinicalToken.KeyID != "qa-2026-11" || cfg.ClinicalToken.TTL != 10*time.Minute {
		t.Fatalf("configured = %+v, %v", cfg.ClinicalToken, err)
	}
	for name, env := range map[string]map[string]string{
		"short key":        {"CLINICAL_TOKEN_SIGNING_KEY": "c2hvcnQ", "CLINICAL_TOKEN_KEY_ID": "k1"},
		"key without kid":  {"CLINICAL_TOKEN_SIGNING_KEY": seed},
		"kid without key":  {"CLINICAL_TOKEN_KEY_ID": "k1"},
		"bad kid":          {"CLINICAL_TOKEN_SIGNING_KEY": seed, "CLINICAL_TOKEN_KEY_ID": "bad kid!"},
		"ttl out of range": {"CLINICAL_TOKEN_TTL": "1h"},
	} {
		env["APP_ENV"] = "test"
		_, err := Load(envFrom(env))
		if err == nil || !strings.Contains(err.Error(), "CLINICAL_TOKEN") {
			t.Errorf("%s accepted (err %v)", name, err)
		}
		if err != nil && strings.Contains(err.Error(), seed) {
			t.Errorf("%s: error leaks the key", name)
		}
	}
}

func TestWhatsAppEvolutionConfig(t *testing.T) {
	key := strings.Repeat("k", 40)
	qa := func(extra map[string]string) map[string]string {
		m := map[string]string{"APP_ENV": "qa", "PUBLIC_APP_URL": "https://app.example.com", "PUBLIC_API_URL": "https://api.example.com", "SMTP_TLS": "starttls",
			"WHATSAPP_PROVIDER": "evolution", "EVOLUTION_API_URL": "http://evolution:8080/", "EVOLUTION_API_KEY": key, "EVOLUTION_INSTANCE": "booka-qa",
			"WHATSAPP_ALLOWLIST": "+573001234567"}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	cfg, err := Load(envFrom(qa(nil)))
	if err != nil {
		t.Fatal(err)
	}
	n := cfg.Notifications
	if n.WhatsAppProviderName() != WhatsAppProviderEvolution || n.EvolutionAPIURL != "http://evolution:8080" || n.EvolutionAPIKey != key ||
		n.EvolutionInstance != "booka-qa" || n.EvolutionSendInterval != 4*time.Second {
		t.Errorf("%+v", n)
	}
	if cfg, err := Load(envFrom(qa(map[string]string{"EVOLUTION_SEND_INTERVAL_SECONDS": "0"}))); err != nil || cfg.Notifications.EvolutionSendInterval != 0 {
		t.Errorf("interval 0: %v", err)
	}

	// Outside production the allowlist is required.
	_, err = Load(envFrom(qa(map[string]string{"WHATSAPP_ALLOWLIST": ""})))
	if err == nil || !strings.Contains(err.Error(), "WHATSAPP_ALLOWLIST: is required in qa when WHATSAPP_PROVIDER is evolution") {
		t.Errorf("qa without allowlist: %v", err)
	}
	if _, err := Load(envFrom(map[string]string{"APP_ENV": "production", "PUBLIC_APP_URL": "https://app.example.com", "PUBLIC_API_URL": "https://api.example.com", "SMTP_TLS": "tls",
		"WHATSAPP_PROVIDER": "evolution", "EVOLUTION_API_URL": "http://evolution:8080", "EVOLUTION_API_KEY": key, "EVOLUTION_INSTANCE": "booka"})); err != nil {
		t.Errorf("production writes to anyone: %v", err)
	}

	// Bad values are reported without echoing the key.
	_, err = Load(envFrom(qa(map[string]string{"EVOLUTION_API_URL": "ftp://evolution", "EVOLUTION_API_KEY": "short secret!", "EVOLUTION_INSTANCE": "a b",
		"EVOLUTION_SEND_INTERVAL_SECONDS": "500"})))
	for _, k := range []string{"EVOLUTION_API_URL", "EVOLUTION_API_KEY", "EVOLUTION_INSTANCE", "EVOLUTION_SEND_INTERVAL_SECONDS"} {
		if err == nil || !strings.Contains(err.Error(), k) {
			t.Errorf("%s not reported: %v", k, err)
		}
	}
	if err != nil && strings.Contains(err.Error(), "short secret") {
		t.Errorf("the key is echoed: %v", err)
	}
	for _, u := range []string{"http://evolution:8080/path", "http://user:pw@evolution:8080", "evolution:8080", ""} {
		if _, err := Load(envFrom(qa(map[string]string{"EVOLUTION_API_URL": u}))); err == nil || !strings.Contains(err.Error(), "EVOLUTION_API_URL") {
			t.Errorf("%q accepted: %v", u, err)
		}
	}

	// W2: reply buttons need the webhook's secret; the secret alone (the API) is fine.
	hook := strings.Repeat("h", 40)
	if cfg, err := Load(envFrom(qa(map[string]string{"EVOLUTION_BUTTONS": "true", "EVOLUTION_WEBHOOK_TOKEN": hook}))); err != nil ||
		!cfg.Notifications.EvolutionButtons || cfg.Notifications.EvolutionWebhookToken != hook ||
		cfg.Notifications.EvolutionWebhookURL != "http://booka-api:8080/webhooks/evolution" {
		t.Errorf("buttons: %v", err)
	}
	if n.EvolutionButtons {
		t.Error("buttons are off by default")
	}
	_, err = Load(envFrom(qa(map[string]string{"EVOLUTION_BUTTONS": "true"})))
	if err == nil || !strings.Contains(err.Error(), "EVOLUTION_WEBHOOK_TOKEN: is required when EVOLUTION_BUTTONS is true") {
		t.Errorf("buttons without token: %v", err)
	}
	_, err = Load(envFrom(qa(map[string]string{"EVOLUTION_BUTTONS": "true", "EVOLUTION_WEBHOOK_TOKEN": hook, "EVOLUTION_WEBHOOK_URL": "api:8080"})))
	if err == nil || !strings.Contains(err.Error(), "EVOLUTION_WEBHOOK_URL") {
		t.Errorf("bad webhook url: %v", err)
	}
	if _, err := Load(envFrom(map[string]string{"APP_ENV": "development", "EVOLUTION_WEBHOOK_TOKEN": hook})); err != nil {
		t.Errorf("api with the token: %v", err)
	}
	_, err = Load(envFrom(map[string]string{"APP_ENV": "development", "EVOLUTION_WEBHOOK_TOKEN": "short secret!"}))
	if err == nil || !strings.Contains(err.Error(), "EVOLUTION_WEBHOOK_TOKEN") || strings.Contains(err.Error(), "short secret") {
		t.Errorf("bad token: %v", err)
	}

	// Provider names.
	if _, err := Load(envFrom(qa(map[string]string{"WHATSAPP_PROVIDER": "twilio"}))); err == nil || !strings.Contains(err.Error(), "WHATSAPP_PROVIDER") {
		t.Errorf("unknown provider: %v", err)
	}
	if _, err := Load(envFrom(map[string]string{"APP_ENV": "development", "WHATSAPP_PROVIDER": "meta"})); err == nil || !strings.Contains(err.Error(), "WHATSAPP_ACCESS_TOKEN") {
		t.Errorf("meta without token: %v", err)
	}
	for env, want := range map[string]string{
		"":          WhatsAppProviderSimulated,
		"simulated": WhatsAppProviderSimulated,
	} {
		cfg, err := Load(envFrom(map[string]string{"APP_ENV": "development", "WHATSAPP_PROVIDER": env}))
		if err != nil || cfg.Notifications.WhatsAppProviderName() != want {
			t.Errorf("%q: %q %v", env, cfg.Notifications.WhatsAppProviderName(), err)
		}
	}
	cfg, err = Load(envFrom(map[string]string{"APP_ENV": "development", "WHATSAPP_ACCESS_TOKEN": "EAAsecretTOKEN1234567890abc", "WHATSAPP_PHONE_NUMBER_ID": "1065403522",
		"WHATSAPP_ALLOWLIST": "+573001234567"}))
	if err != nil || cfg.Notifications.WhatsAppProviderName() != WhatsAppProviderMeta {
		t.Errorf("auto meta: %v", err)
	}
}

func TestAssistantConfig(t *testing.T) {
	key, token := strings.Repeat("k", 40), strings.Repeat("a", 40)
	qa := func(extra map[string]string) map[string]string {
		m := map[string]string{"APP_ENV": "qa", "PUBLIC_APP_URL": "https://app.example.com", "PUBLIC_API_URL": "https://api.example.com", "SMTP_TLS": "starttls",
			"EVOLUTION_API_URL": "http://evolution:8080", "EVOLUTION_API_KEY": key,
			"ASSISTANT_ENABLED": "true", "ASSISTANT_ALLOWLIST": "+573001234567", "EVOLUTION_ASSISTANT_WEBHOOK_TOKEN": token}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	// Off by default; nothing else is required then.
	cfg, err := Load(envFrom(map[string]string{"APP_ENV": "development"}))
	if err != nil || cfg.Assistant.Enabled || cfg.Assistant.MaxInstances != 5 ||
		cfg.Assistant.WebhookURL != "http://booka-api:8080/webhooks/evolution/assistant" || cfg.Assistant.AnthropicAPIKey != "" ||
		cfg.Assistant.Model != "claude-haiku-5-5" || cfg.Assistant.Effort != "medium" || cfg.Assistant.MaxMessagesPerHour != 30 ||
		cfg.Assistant.OpenAIAPIKey != "" || cfg.Assistant.TranscribeModel != "gpt-transcribe" ||
		cfg.Assistant.Provider != AssistantProviderEvolution {
		t.Fatalf("defaults: %+v %v", cfg.Assistant, err)
	}
	aiKey, voiceKey := "sk-ant-"+strings.Repeat("x", 40), "sk-proj-"+strings.Repeat("v", 40)
	cfg, err = Load(envFrom(qa(map[string]string{"ASSISTANT_MAX_INSTANCES": "12", "ANTHROPIC_API_KEY": aiKey,
		"ASSISTANT_MODEL": "claude-sonnet-5-5", "ASSISTANT_EFFORT": "medium", "ASSISTANT_MAX_MESSAGES_PER_HOUR": "10",
		"OPENAI_API_KEY": voiceKey, "ASSISTANT_TRANSCRIBE_MODEL": "gpt-4o-transcribe"})))
	if err != nil {
		t.Fatal(err)
	}
	if a := cfg.Assistant; !a.Enabled || a.MaxInstances != 12 || a.WebhookToken != token || len(a.Allowlist) != 1 ||
		a.AnthropicAPIKey != aiKey || a.Model != "claude-sonnet-5-5" || a.Effort != "medium" || a.MaxMessagesPerHour != 10 ||
		a.OpenAIAPIKey != voiceKey || a.TranscribeModel != "gpt-4o-transcribe" {
		t.Errorf("%+v", a)
	}
	// BOT7 (ADR-0041): Meta with its token and webhook secret; the case does not matter.
	cfg, err = Load(envFrom(qa(map[string]string{"ASSISTANT_PROVIDER": "Meta", "WHATSAPP_ACCESS_TOKEN": "EAAsecretTOKEN1234567890abc",
		"WHATSAPP_PHONE_NUMBER_ID": "1065403522", "WHATSAPP_APP_SECRET": strings.Repeat("a", 32),
		"WHATSAPP_WEBHOOK_VERIFY_TOKEN": strings.Repeat("v", 20), "WHATSAPP_ALLOWLIST": "+573001234567"})))
	if err != nil || cfg.Assistant.Provider != AssistantProviderMeta || cfg.CheckAPI() != nil {
		t.Errorf("meta: %q %v", cfg.Assistant.Provider, err)
	}
	// The worker gets neither the app secret nor the webhook token: it loads, the API refuses.
	worker, err := Load(envFrom(qa(map[string]string{"ASSISTANT_PROVIDER": "meta", "WHATSAPP_ACCESS_TOKEN": "EAAsecretTOKEN1234567890abc",
		"WHATSAPP_PHONE_NUMBER_ID": "1065403522", "WHATSAPP_ALLOWLIST": "+573001234567"})))
	if err != nil || !worker.Assistant.Enabled || worker.Assistant.Provider != AssistantProviderMeta {
		t.Fatalf("worker: %v", err)
	}
	if err := worker.CheckAPI(); err == nil || !strings.Contains(err.Error(), "WHATSAPP_APP_SECRET: is required when ASSISTANT_PROVIDER is meta") {
		t.Errorf("api without the app secret: %v", err)
	}
	worker.Assistant.Enabled = false
	if err := worker.CheckAPI(); err != nil {
		t.Errorf("assistant off: %v", err)
	}
	// BOT7 M4: Embedded Signup with the app, its configuration, the app secret and the key.
	tokenKey := "q83vEjRWeJq83vEjRWeJq83vEjRWeJq83vEjRWeJq8w="
	cfg, err = Load(envFrom(qa(map[string]string{"META_APP_ID": "1198691366441065", "META_EMBEDDED_SIGNUP_CONFIG_ID": "900000000000001",
		"ASSISTANT_META_TOKEN_KEY": tokenKey, "WHATSAPP_APP_SECRET": strings.Repeat("a", 32), "WHATSAPP_WEBHOOK_VERIFY_TOKEN": strings.Repeat("v", 20)})))
	if err != nil || cfg.Assistant.MetaAppID != "1198691366441065" || cfg.Assistant.MetaSignupConfigID != "900000000000001" ||
		len(cfg.Assistant.MetaTokenKey) != 32 {
		t.Errorf("signup: %+v %v", cfg.Assistant, err)
	}
	// The worker only needs the key.
	if cfg, err := Load(envFrom(qa(map[string]string{"ASSISTANT_META_TOKEN_KEY": tokenKey}))); err != nil || len(cfg.Assistant.MetaTokenKey) != 32 {
		t.Errorf("key only: %v", err)
	}
	// In production the allowlist is optional.
	if _, err := Load(envFrom(qa(map[string]string{"APP_ENV": "production", "ASSISTANT_ALLOWLIST": ""}))); err != nil &&
		strings.Contains(err.Error(), "ASSISTANT_ALLOWLIST") {
		t.Errorf("production allowlist: %v", err)
	}
	cases := []struct {
		extra map[string]string
		want  string
	}{
		{map[string]string{"ASSISTANT_ALLOWLIST": ""}, "ASSISTANT_ALLOWLIST: is required in qa"},
		{map[string]string{"EVOLUTION_ASSISTANT_WEBHOOK_TOKEN": ""}, "EVOLUTION_ASSISTANT_WEBHOOK_TOKEN: is required"},
		{map[string]string{"EVOLUTION_ASSISTANT_WEBHOOK_TOKEN": "short secret!"}, "EVOLUTION_ASSISTANT_WEBHOOK_TOKEN: must be"},
		{map[string]string{"EVOLUTION_WEBHOOK_TOKEN": token}, "must differ from EVOLUTION_WEBHOOK_TOKEN"},
		{map[string]string{"EVOLUTION_API_KEY": ""}, "EVOLUTION_API_KEY"},
		{map[string]string{"EVOLUTION_API_URL": "ftp://evolution"}, "EVOLUTION_API_URL"},
		{map[string]string{"EVOLUTION_ASSISTANT_WEBHOOK_URL": "api:8080"}, "EVOLUTION_ASSISTANT_WEBHOOK_URL"},
		{map[string]string{"ASSISTANT_MAX_INSTANCES": "501"}, "ASSISTANT_MAX_INSTANCES"},
		{map[string]string{"ASSISTANT_ENABLED": "maybe"}, "ASSISTANT_ENABLED"},
		{map[string]string{"ANTHROPIC_API_KEY": "short secret!"}, "ANTHROPIC_API_KEY: must be"},
		{map[string]string{"ASSISTANT_MODEL": "gpt-5"}, "ASSISTANT_MODEL"},
		{map[string]string{"ASSISTANT_EFFORT": "max"}, "ASSISTANT_EFFORT"},
		{map[string]string{"ASSISTANT_MAX_MESSAGES_PER_HOUR": "0"}, "ASSISTANT_MAX_MESSAGES_PER_HOUR"},
		{map[string]string{"OPENAI_API_KEY": "short secret!"}, "OPENAI_API_KEY: must"},
		{map[string]string{"OPENAI_API_KEY": "short-secret-but-long-enough-xxxxxxxx"}, "OPENAI_API_KEY: must"},
		{map[string]string{"ASSISTANT_TRANSCRIBE_MODEL": "claude-opus-5-5"}, "ASSISTANT_TRANSCRIBE_MODEL"},
		{map[string]string{"ASSISTANT_PROVIDER": "twilio"}, "ASSISTANT_PROVIDER: must be evolution or meta"},
		{map[string]string{"ASSISTANT_PROVIDER": "meta"}, "WHATSAPP_ACCESS_TOKEN: is required when ASSISTANT_PROVIDER is meta"},
		{map[string]string{"ASSISTANT_META_TOKEN_KEY": "short secret!"}, "ASSISTANT_META_TOKEN_KEY: must be 32 bytes"},
		{map[string]string{"ASSISTANT_META_TOKEN_KEY": "QUFBQUFBQUE="}, "ASSISTANT_META_TOKEN_KEY: must be 32 bytes"},
		{map[string]string{"META_APP_ID": "1198691366441065"}, "META_EMBEDDED_SIGNUP_CONFIG_ID: must be"},
		{map[string]string{"META_EMBEDDED_SIGNUP_CONFIG_ID": "900000000000001"}, "META_APP_ID: must be"},
		{map[string]string{"META_APP_ID": "booka", "META_EMBEDDED_SIGNUP_CONFIG_ID": "900000000000001"}, "META_APP_ID: must be"},
		{map[string]string{"META_APP_ID": "1198691366441065", "META_EMBEDDED_SIGNUP_CONFIG_ID": "900000000000001"},
			"ASSISTANT_META_TOKEN_KEY: is required with META_APP_ID"},
		{map[string]string{"META_APP_ID": "1198691366441065", "META_EMBEDDED_SIGNUP_CONFIG_ID": "900000000000001"},
			"WHATSAPP_APP_SECRET: is required with META_APP_ID"},
	}
	for _, c := range cases {
		_, err := Load(envFrom(qa(c.extra)))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: got %v, want %q", c.extra, err, c.want)
		}
		if err != nil && strings.Contains(err.Error(), "short secret") {
			t.Errorf("secret echoed: %v", err)
		}
	}
}
