// Package application holds the app versions use cases (G-17): the administrator registers each
// store release, the apps ask what to do with their version, and the API blocks the versions
// below the minimum.
//
// Rules (enforced by depguard): may import domain, the identity contract and platform
// packages (audit, clock); no HTTP, database drivers or River.
package application

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/domain"
	identity "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/audit"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/clock"
)

// Repository and use case errors.
var (
	ErrNotFound = errors.New("appversions: not found")
	// ErrDowngrade: the change lowers the minimum or the latest version without allowDowngrade.
	ErrDowngrade = errors.New("appversions: the change lowers a version")
)

// AuditAppVersionChanged is the audited action of SetPolicy (audit_log.action).
const AuditAppVersionChanged = "admin.app_version_changed"

// CacheTTL is how long the policies are kept in memory: a new minimum blocks the old apps
// within this time without a database query per request.
const CacheTTL = 30 * time.Second

// retryAfterError is how soon the policies are read again after a failed read.
const retryAfterError = 5 * time.Second

// Authorizer is the part of the identity contract these use cases need.
type Authorizer interface {
	RequirePlatformAdmin(ctx context.Context, p identity.Principal) error
}

// Store runs a unit of work in a database transaction.
type Store interface {
	WithinTx(ctx context.Context, fn func(tx Tx) error) error
}

// Tx is the persistence available inside a transaction.
type Tx interface {
	ListPolicies(ctx context.Context) ([]domain.Policy, error)
	// PolicyForUpdate locks the policy of an app and platform; ErrNotFound when absent.
	PolicyForUpdate(ctx context.Context, app domain.App, platform domain.Platform) (domain.Policy, error)
	// SavePolicy inserts or replaces the policy of its app and platform.
	SavePolicy(ctx context.Context, p domain.Policy) error
	AppendAudit(ctx context.Context, e *audit.Entry) error
}

// Field error codes exposed in Problem.errors[].message (stable, translatable).
const (
	CodeRequired          = "REQUIRED"
	CodeInvalidApp        = "INVALID_APP"
	CodeInvalidPlatform   = "INVALID_PLATFORM"
	CodeInvalidAppVersion = "INVALID_APP_VERSION"
	CodeInvalidStoreURL   = "INVALID_STORE_URL"
)

// FieldError is a validation failure on one input field.
type FieldError struct {
	Field string
	Code  string
}

// ValidationError groups every invalid field of a request.
type ValidationError struct {
	Fields []FieldError
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Fields))
	for _, f := range e.Fields {
		parts = append(parts, f.Field+":"+f.Code)
	}
	return "appversions: validation failed (" + strings.Join(parts, ", ") + ")"
}

func (e *ValidationError) add(field, code string) {
	e.Fields = append(e.Fields, FieldError{field, code})
}

func (e *ValidationError) orNil() error {
	if len(e.Fields) == 0 {
		return nil
	}
	return e
}

type key struct {
	app      domain.App
	platform domain.Platform
}

// Service implements the app versions use cases.
type Service struct {
	store Store
	authz Authorizer
	clock clock.Clock

	mu       sync.Mutex
	cache    map[key]domain.Policy
	expires  time.Time // the cache is read again from this instant
	hasCache bool
}

// NewService builds the service; a nil clock defaults to the system clock.
func NewService(store Store, authz Authorizer, clk clock.Clock) *Service {
	if clk == nil {
		clk = clock.System{}
	}
	return &Service{store: store, authz: authz, clock: clk}
}

// --- what an installed app must do ---------------------------------------------------------

// Lookup is the answer of GET /app-versions: the policy (nil when none is registered) and, when
// the caller gave its version, what it must do.
type Lookup struct {
	App      domain.App
	Platform domain.Platform
	Policy   *domain.Policy
	Status   domain.Status // "" without a version
}

// PublicPolicy answers an app that asks, usually when it opens, whether it must update.
// rawVersion is optional.
func (s *Service) PublicPolicy(ctx context.Context, rawApp, rawPlatform, rawVersion string) (Lookup, error) {
	var verr ValidationError
	app, platform := parseApp(&verr, "app", rawApp), parsePlatform(&verr, "platform", rawPlatform)
	var v domain.Version
	if rawVersion != "" {
		v = parseVersion(&verr, "version", rawVersion)
	}
	if err := verr.orNil(); err != nil {
		return Lookup{}, err
	}
	policies, err := s.policies(ctx)
	if err != nil {
		return Lookup{}, err
	}
	out := Lookup{App: app, Platform: platform}
	if p, ok := policies[key{app, platform}]; ok {
		out.Policy = &p
		if rawVersion != "" {
			out.Status = p.StatusOf(v)
		}
	} else if rawVersion != "" {
		out.Status = domain.StatusUpToDate
	}
	return out, nil
}

// Requirement is the decision for one request of an app.
type Requirement struct {
	Required bool          // below the minimum: answer 426
	Policy   domain.Policy // set when Required
}

// Check decides whether a request of an app at rawVersion is blocked. The fields of a
// ValidationError are "app", "platform" and "version". Any other error means the policies could
// not be read: the caller lets the request through (a database hiccup must not block every app).
func (s *Service) Check(ctx context.Context, rawApp, rawPlatform, rawVersion string) (Requirement, error) {
	var verr ValidationError
	app, platform := parseApp(&verr, "app", rawApp), parsePlatform(&verr, "platform", rawPlatform)
	v := parseVersion(&verr, "version", rawVersion)
	if err := verr.orNil(); err != nil {
		return Requirement{}, err
	}
	policies, err := s.policies(ctx)
	if err != nil {
		return Requirement{}, err
	}
	p, ok := policies[key{app, platform}]
	if !ok || p.StatusOf(v) != domain.StatusUpdateRequired {
		return Requirement{}, nil
	}
	return Requirement{Required: true, Policy: p}, nil
}

// policies returns the cached policies, reading them again when the cache expired. On a read
// error the previous ones, if any, keep applying (the failure shows in /readyz) and the read is
// retried after retryAfterError; without previous ones the error is returned.
func (s *Service) policies(ctx context.Context) (map[key]domain.Policy, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	if s.hasCache && now.Before(s.expires) {
		return s.cache, nil
	}
	var list []domain.Policy
	err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		list, err = tx.ListPolicies(ctx)
		return err
	})
	if err != nil {
		s.expires = now.Add(retryAfterError)
		if s.hasCache {
			return s.cache, nil
		}
		return nil, err
	}
	m := make(map[key]domain.Policy, len(list))
	for _, p := range list {
		m[key{p.App, p.Platform}] = p
	}
	s.cache, s.hasCache, s.expires = m, true, now.Add(CacheTTL)
	return m, nil
}

// invalidate makes the next request read the policies again (after a change in this process;
// other processes see it within CacheTTL).
func (s *Service) invalidate() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hasCache = false
}

// --- administrator -----------------------------------------------------------------------------

// AdminListPolicies returns the registered policies (PLATFORM_ADMIN), read from the database.
func (s *Service) AdminListPolicies(ctx context.Context, p identity.Principal) ([]domain.Policy, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, p); err != nil {
		return nil, err
	}
	var out []domain.Policy
	err := s.store.WithinTx(ctx, func(tx Tx) (err error) {
		out, err = tx.ListPolicies(ctx)
		return err
	})
	return out, err
}

// PolicyInput registers a store release of an app on a platform.
type PolicyInput struct {
	LatestVersion string
	StoreURL      string
	// Required (default true): the release is mandatory, so the minimum becomes LatestVersion.
	// When false the minimum stays (the app only shows a notice).
	Required *bool
	// AllowDowngrade lets the change lower the minimum or the latest version (to undo a
	// mistake); otherwise that is ErrDowngrade.
	AllowDowngrade bool
}

// SetPolicy registers a store release (PLATFORM_ADMIN). An unknown app or platform in the path is
// ErrNotFound. A change that alters nothing is not written nor audited.
func (s *Service) SetPolicy(ctx context.Context, pr identity.Principal, rawApp, rawPlatform string, in PolicyInput) (domain.Policy, error) {
	if err := s.authz.RequirePlatformAdmin(ctx, pr); err != nil {
		return domain.Policy{}, err
	}
	app, errApp := domain.ParseApp(rawApp)
	platform, errPlatform := domain.ParsePlatform(rawPlatform)
	if errApp != nil || errPlatform != nil {
		return domain.Policy{}, ErrNotFound
	}
	var verr ValidationError
	latest := parseVersion(&verr, "latestVersion", in.LatestVersion)
	if !domain.ValidStoreURL(platform, in.StoreURL) {
		verr.add("storeUrl", required(in.StoreURL, CodeInvalidStoreURL))
	}
	if err := verr.orNil(); err != nil {
		return domain.Policy{}, err
	}
	mandatory := in.Required == nil || *in.Required

	var out domain.Policy
	changed := false
	err := s.store.WithinTx(ctx, func(tx Tx) error {
		prev, err := tx.PolicyForUpdate(ctx, app, platform)
		exists := err == nil
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		minimum := prev.Min // 0.0.0 for a new policy
		if mandatory || latest.Less(minimum) {
			minimum = latest
		}
		if exists && !in.AllowDowngrade && (latest.Less(prev.Latest) || minimum.Less(prev.Min)) {
			return ErrDowngrade
		}
		if exists && minimum == prev.Min && latest == prev.Latest && in.StoreURL == prev.StoreURL {
			out = prev
			return nil
		}
		now := s.clock.Now()
		out = domain.Policy{
			App: app, Platform: platform, Min: minimum, Latest: latest, StoreURL: in.StoreURL,
			UpdatedAt: now, UpdatedBy: &pr.UserID,
		}
		if err := tx.SavePolicy(ctx, out); err != nil {
			return err
		}
		changed = true
		e := audit.New(ctx, now, AuditAppVersionChanged, audit.Success).Actor(pr.UserID).
			Resource("app_version", string(app)+"/"+string(platform)).
			Meta("min_version", minimum.String()).Meta("latest_version", latest.String()).
			Meta("required", strconv.FormatBool(mandatory))
		if exists {
			e.Meta("previous_min_version", prev.Min.String()).Meta("previous_latest_version", prev.Latest.String())
			if in.StoreURL != prev.StoreURL {
				e.Meta("store_url_changed", "true")
			}
			if latest.Less(prev.Latest) || minimum.Less(prev.Min) {
				e.Meta("downgrade", "true")
			}
		}
		return tx.AppendAudit(ctx, e)
	})
	if err != nil {
		return domain.Policy{}, err
	}
	if changed {
		s.invalidate()
	}
	return out, nil
}

// --- helpers -------------------------------------------------------------------------------------

func required(raw, code string) string {
	if strings.TrimSpace(raw) == "" {
		return CodeRequired
	}
	return code
}

func parseApp(verr *ValidationError, field, raw string) domain.App {
	a, err := domain.ParseApp(raw)
	if err != nil {
		verr.add(field, required(raw, CodeInvalidApp))
	}
	return a
}

func parsePlatform(verr *ValidationError, field, raw string) domain.Platform {
	p, err := domain.ParsePlatform(raw)
	if err != nil {
		verr.add(field, required(raw, CodeInvalidPlatform))
	}
	return p
}

func parseVersion(verr *ValidationError, field, raw string) domain.Version {
	v, err := domain.ParseVersion(raw)
	if err != nil {
		verr.add(field, required(raw, CodeInvalidAppVersion))
	}
	return v
}
