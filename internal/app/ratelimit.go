package app

import (
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/config"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/ratelimit"
)

// RateLimiters are the process-wide limiters (in memory: one API instance in the MVP).
type RateLimiters struct {
	API   *ratelimit.Limiter
	Auth  *ratelimit.Limiter
	Login *ratelimit.Backoff
	// Members: accounts one owner may look up by email to add them to a business (phase 12,
	// S4): 20 at once, then 30 per hour.
	Members *ratelimit.Limiter
}

// NewRateLimiters builds the limiters from configuration.
func NewRateLimiters(cfg config.RateLimit, c clock.Clock) RateLimiters {
	return RateLimiters{
		API:     ratelimit.NewLimiter(c, ratelimit.LimiterConfig{PerMinute: cfg.APIPerMinute, Burst: cfg.APIBurst, MaxKeys: cfg.MaxKeys}),
		Auth:    ratelimit.NewLimiter(c, ratelimit.LimiterConfig{PerMinute: cfg.AuthPerMinute, Burst: cfg.AuthBurst, MaxKeys: cfg.MaxKeys}),
		Members: ratelimit.NewLimiter(c, ratelimit.LimiterConfig{PerHour: 30, Burst: 20, MaxKeys: cfg.MaxKeys}),
		Login: ratelimit.NewBackoff(c, ratelimit.BackoffConfig{
			Threshold: cfg.LoginBackoffThreshold, Base: time.Second, Max: cfg.LoginBackoffMax,
			ForgetAfter: 4 * cfg.LoginBackoffMax, MaxKeys: cfg.MaxKeys,
		}),
	}
}
