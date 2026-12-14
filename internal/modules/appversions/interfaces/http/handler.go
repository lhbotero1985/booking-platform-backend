// Package httpapi exposes the app versions endpoints (G-17) and the middleware that answers
// 426 UPGRADE_REQUIRED to the mobile apps below the minimum version (api-design.md).
package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/appversions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// Headers sent by the mobile apps on every request.
const (
	HeaderAppName     = "X-App-Name"
	HeaderAppPlatform = "X-App-Platform"
	HeaderAppVersion  = "X-App-Version"
)

// Problem codes of this module.
const (
	// CodeUpgradeRequired (426): the app is below the minimum version; it must update.
	CodeUpgradeRequired = "UPGRADE_REQUIRED"
	// CodeVersionDowngrade (409): the change lowers a version without allowDowngrade.
	CodeVersionDowngrade = "VERSION_DOWNGRADE"
)

// Service is the subset of the application used by these handlers.
type Service interface {
	PublicPolicy(ctx context.Context, rawApp, rawPlatform, rawVersion string) (application.Lookup, error)
	Check(ctx context.Context, rawApp, rawPlatform, rawVersion string) (application.Requirement, error)
	AdminListPolicies(ctx context.Context, p contract.Principal) ([]domain.Policy, error)
	SetPolicy(ctx context.Context, p contract.Principal, rawApp, rawPlatform string, in application.PolicyInput) (domain.Policy, error)
}

// Handler serves the app versions endpoints.
type Handler struct {
	svc         Service
	logger      *slog.Logger
	requireAuth httpx.Middleware
}

// New builds the handler. requireAuth is the identity module's authentication middleware.
func New(svc Service, logger *slog.Logger, requireAuth httpx.Middleware) *Handler {
	return &Handler{svc: svc, logger: logger, requireAuth: requireAuth}
}

// Routes registers the endpoints.
func (h *Handler) Routes(rt *httpx.Router) {
	rt.HandleFunc("GET /api/v1/app-versions", h.lookup)
	admin := func(f http.HandlerFunc) http.Handler { return h.requireAuth(f) }
	rt.Handle("GET /api/v1/admin/app-versions", admin(h.adminList))
	rt.Handle("PUT /api/v1/admin/app-versions/{app}/{platform}", admin(h.setPolicy))
}

// --- middleware ----------------------------------------------------------------------------------

// exempt are the paths an outdated app can still reach: the probes, the version lookup itself,
// the store redirect and the images.
func exempt(r *http.Request) bool {
	p := r.URL.Path
	return r.Method == http.MethodOptions || p == "/healthz" || p == "/readyz" || p == "/app" ||
		p == "/api/v1/app-versions" || strings.HasPrefix(p, "/media/")
}

// Gate answers 426 UPGRADE_REQUIRED to a mobile app below the minimum version of its platform.
// Requests without the app headers (the web, the webhooks, the apps built before G-17) pass; so
// do all requests when the policies cannot be read (logged), so a database hiccup never blocks
// every app.
func (h *Handler) Gate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name, platform, version := r.Header.Get(HeaderAppName), r.Header.Get(HeaderAppPlatform), r.Header.Get(HeaderAppVersion)
		if exempt(r) || (name == "" && platform == "" && version == "") {
			next.ServeHTTP(w, r)
			return
		}
		req, err := h.svc.Check(r.Context(), name, platform, version)
		var verr *application.ValidationError
		switch {
		case errors.As(err, &verr):
			writeValidation(w, r, verr, headerField)
			return
		case err != nil:
			h.logger.WarnContext(r.Context(), "app versions unavailable; request let through",
				slog.String("request_id", httpx.RequestIDFrom(r.Context())),
				slog.String("error", err.Error()))
		case req.Required:
			writeUpgradeRequired(w, r, req.Policy)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// upgradeProblem is the 426 problem with the data the app needs to send the user to the store.
type upgradeProblem struct {
	httpx.Problem
	MinVersion    string `json:"minVersion"`
	LatestVersion string `json:"latestVersion"`
	StoreURL      string `json:"storeUrl"`
}

func writeUpgradeRequired(w http.ResponseWriter, r *http.Request, p domain.Policy) {
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteProblemDocument(w, http.StatusUpgradeRequired, upgradeProblem{
		Problem: httpx.CompleteProblem(r, httpx.NewProblem(http.StatusUpgradeRequired, CodeUpgradeRequired,
			"this version of the app is no longer supported; update it from the store")),
		MinVersion: p.Min.String(), LatestVersion: p.Latest.String(), StoreURL: p.StoreURL,
	})
}

// headerField names the header behind each Check field.
func headerField(f string) string {
	switch f {
	case "app":
		return HeaderAppName
	case "platform":
		return HeaderAppPlatform
	default:
		return HeaderAppVersion
	}
}

// --- representations -----------------------------------------------------------------------------

type policyDTO struct {
	App           string     `json:"app"`
	Platform      string     `json:"platform"`
	MinVersion    string     `json:"minVersion"`
	LatestVersion string     `json:"latestVersion"`
	StoreURL      string     `json:"storeUrl"`
	UpdatedAt     time.Time  `json:"updatedAt"`
	UpdatedBy     *uuid.UUID `json:"updatedBy"`
}

func toPolicy(p domain.Policy) policyDTO {
	return policyDTO{
		App: string(p.App), Platform: string(p.Platform), MinVersion: p.Min.String(),
		LatestVersion: p.Latest.String(), StoreURL: p.StoreURL, UpdatedAt: p.UpdatedAt, UpdatedBy: p.UpdatedBy,
	}
}

// lookupDTO is the public answer: null versions when no policy is registered; status only when
// the caller gave its version.
type lookupDTO struct {
	App           string  `json:"app"`
	Platform      string  `json:"platform"`
	MinVersion    *string `json:"minVersion"`
	LatestVersion *string `json:"latestVersion"`
	StoreURL      *string `json:"storeUrl"`
	Status        *string `json:"status"`
}

type list[T any] struct {
	Items []T `json:"items"`
}

// --- handlers --------------------------------------------------------------------------------------

// lookup serves GET /api/v1/app-versions?app=&platform=&version= (public): what an app must do.
func (h *Handler) lookup(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	l, err := h.svc.PublicPolicy(r.Context(), q.Get("app"), q.Get("platform"), q.Get("version"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := lookupDTO{App: string(l.App), Platform: string(l.Platform)}
	if l.Policy != nil {
		minimum, latest, store := l.Policy.Min.String(), l.Policy.Latest.String(), l.Policy.StoreURL
		out.MinVersion, out.LatestVersion, out.StoreURL = &minimum, &latest, &store
	}
	if l.Status != "" {
		s := string(l.Status)
		out.Status = &s
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

// adminList serves GET /api/v1/admin/app-versions.
func (h *Handler) adminList(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	ps, err := h.svc.AdminListPolicies(r.Context(), p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := list[policyDTO]{Items: make([]policyDTO, 0, len(ps))}
	for _, x := range ps {
		out.Items = append(out.Items, toPolicy(x))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type setPolicyRequest struct {
	LatestVersion  string `json:"latestVersion"`
	StoreURL       string `json:"storeUrl"`
	Required       *bool  `json:"required"`
	AllowDowngrade bool   `json:"allowDowngrade"`
}

// setPolicy serves PUT /api/v1/admin/app-versions/{app}/{platform}: registers a store release.
func (h *Handler) setPolicy(w http.ResponseWriter, r *http.Request) {
	var req setPolicyRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	pol, err := h.svc.SetPolicy(r.Context(), p, r.PathValue("app"), r.PathValue("platform"), application.PolicyInput{
		LatestVersion: req.LatestVersion, StoreURL: req.StoreURL, Required: req.Required, AllowDowngrade: req.AllowDowngrade,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toPolicy(pol))
}

// --- errors ------------------------------------------------------------------------------------------

func writeValidation(w http.ResponseWriter, r *http.Request, verr *application.ValidationError, field func(string) string) {
	p := httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "one or more fields are invalid")
	for _, f := range verr.Fields {
		p.Errors = append(p.Errors, httpx.FieldError{Field: field(f.Field), Message: f.Code})
	}
	httpx.WriteProblem(w, r, p)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if httpx.WriteAuthzProblem(w, r, err) {
		return
	}
	var verr *application.ValidationError
	switch {
	case errors.As(err, &verr):
		writeValidation(w, r, verr, func(f string) string { return f })
	case errors.Is(err, application.ErrNotFound):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusNotFound, httpx.CodeNotFound, ""))
	case errors.Is(err, application.ErrDowngrade):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeVersionDowngrade,
			"the change lowers the minimum or the latest version; send allowDowngrade to confirm it"))
	default:
		h.logger.ErrorContext(r.Context(), "app versions request failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())),
			slog.String("error", err.Error()))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusInternalServerError, httpx.CodeInternal, ""))
	}
}
