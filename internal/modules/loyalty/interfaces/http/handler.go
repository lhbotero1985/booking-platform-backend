// Package httpapi exposes the loyalty endpoints (ADR-0043) under /api/v1/business/{businessId}.
// The businessId is checked against the caller's memberships on every request; another business
// is a 404 identical to a missing one.
package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/loyalty/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// Service is the subset of the application used by these handlers.
type Service interface {
	GetProgram(ctx context.Context, p contract.Principal, businessID uuid.UUID) (domain.Program, bool, error)
	PutProgram(ctx context.Context, p contract.Principal, businessID uuid.UUID, in application.ProgramInput) (domain.Program, error)
	MyCards(ctx context.Context, p contract.Principal) ([]application.MyCard, error)
	CustomerCard(ctx context.Context, p contract.Principal, businessID, customerID uuid.UUID) (application.CustomerCard, error)
	AdjustStamps(ctx context.Context, p contract.Principal, businessID, customerID uuid.UUID, in application.Adjustment) (application.CustomerCard, error)
	PublicProgram(ctx context.Context, slug string) (application.PublicProgram, bool, error)
	Metrics(ctx context.Context, p contract.Principal, businessID uuid.UUID) (application.Metrics, error)
}

// Handler serves the loyalty endpoints.
type Handler struct {
	svc         Service
	logger      *slog.Logger
	requireAuth httpx.Middleware
}

// New builds the handler; requireAuth is the identity module's authentication middleware.
func New(svc Service, logger *slog.Logger, requireAuth httpx.Middleware) *Handler {
	return &Handler{svc: svc, logger: logger, requireAuth: requireAuth}
}

// Routes registers the endpoints.
func (h *Handler) Routes(rt *httpx.Router) {
	auth := func(f http.HandlerFunc) http.Handler { return h.requireAuth(f) }
	rt.Handle("GET /api/v1/business/{businessId}/loyalty-program", auth(h.getProgram))
	rt.Handle("PUT /api/v1/business/{businessId}/loyalty-program", auth(h.putProgram))
	rt.Handle("GET /api/v1/me/loyalty", auth(h.myCards))
	rt.Handle("GET /api/v1/business/{businessId}/customers/{customerId}/loyalty", auth(h.customerCard))
	rt.Handle("POST /api/v1/business/{businessId}/customers/{customerId}/loyalty/adjustments", auth(h.adjust))
	rt.HandleFunc("GET /api/v1/businesses/{slug}/loyalty-program", h.publicProgram)
	rt.Handle("GET /api/v1/business/{businessId}/loyalty/metrics", auth(h.metrics))
}

type metricsDTO struct {
	RewardsEarned       int `json:"rewardsEarned"`
	RewardsAvailable    int `json:"rewardsAvailable"`
	RewardsReserved     int `json:"rewardsReserved"`
	RewardsRedeemed     int `json:"rewardsRedeemed"`
	AppointmentStamps   int `json:"appointmentStamps"`
	CustomersWithStamps int `json:"customersWithStamps"`
	ReturningCustomers  int `json:"returningCustomers"`
}

// metrics serves GET /api/v1/business/{businessId}/loyalty/metrics (FID-7).
func (h *Handler) metrics(w http.ResponseWriter, r *http.Request) {
	biz, err := uuid.Parse(r.PathValue("businessId"))
	if err != nil || biz == uuid.Nil {
		h.fail(w, r, contract.ErrNotFound)
		return
	}
	m, err := h.svc.Metrics(r.Context(), principal(r), biz)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, metricsDTO{
		RewardsEarned: m.RewardsEarned, RewardsAvailable: m.RewardsAvailable, RewardsReserved: m.RewardsReserved,
		RewardsRedeemed: m.RewardsRedeemed, AppointmentStamps: m.AppointmentStamps,
		CustomersWithStamps: m.CustomersWithStamps, ReturningCustomers: m.ReturningCustomers,
	})
}

type programDTO struct {
	StampsRequired   int         `json:"stampsRequired"`
	Active           bool        `json:"active"`
	EarnServiceIDs   []uuid.UUID `json:"earnServiceIds"`
	RewardServiceIDs []uuid.UUID `json:"rewardServiceIds"`
	ActivatedAt      *time.Time  `json:"activatedAt"`
	CreatedAt        time.Time   `json:"createdAt"`
	UpdatedAt        time.Time   `json:"updatedAt"`
}

func toProgramDTO(p domain.Program) *programDTO {
	out := &programDTO{
		StampsRequired: p.StampsRequired, Active: p.Active, EarnServiceIDs: p.EarnServiceIDs, RewardServiceIDs: p.RewardServiceIDs,
		CreatedAt: p.CreatedAt.UTC(), UpdatedAt: p.UpdatedAt.UTC(),
	}
	if p.ActivatedAt != nil {
		t := p.ActivatedAt.UTC()
		out.ActivatedAt = &t
	}
	return out
}

// serviceList distinguishes an absent list (Set false), null (every service) and a list of ids.
type serviceList struct {
	Set, Invalid bool
	IDs          []uuid.UUID
}

// UnmarshalJSON implements json.Unmarshaler (called only when the key is present).
func (l *serviceList) UnmarshalJSON(b []byte) error {
	l.Set = true
	if bytes.Equal(b, []byte("null")) {
		return nil
	}
	ids := []uuid.UUID{}
	if err := json.Unmarshal(b, &ids); err != nil {
		l.Invalid = true
		return nil //nolint:nilerr // reported as a field error
	}
	l.IDs = ids
	return nil
}

func (l serviceList) set() application.ServiceSet {
	return application.ServiceSet{Set: l.Set, Invalid: l.Invalid, IDs: l.IDs}
}

type programRequest struct {
	StampsRequired   *int        `json:"stampsRequired"`
	Active           *bool       `json:"active"`
	EarnServiceIDs   serviceList `json:"earnServiceIds"`
	RewardServiceIDs serviceList `json:"rewardServiceIds"`
}

func (h *Handler) getProgram(w http.ResponseWriter, r *http.Request) {
	biz, err := uuid.Parse(r.PathValue("businessId"))
	if err != nil || biz == uuid.Nil {
		h.fail(w, r, contract.ErrNotFound)
		return
	}
	p, ok, err := h.svc.GetProgram(r.Context(), principal(r), biz)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := struct {
		Program *programDTO `json:"program"`
	}{}
	if ok {
		out.Program = toProgramDTO(p)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) putProgram(w http.ResponseWriter, r *http.Request) {
	var req programRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	biz, err := uuid.Parse(r.PathValue("businessId"))
	if err != nil || biz == uuid.Nil {
		h.fail(w, r, contract.ErrNotFound)
		return
	}
	p, err := h.svc.PutProgram(r.Context(), principal(r), biz, application.ProgramInput{
		StampsRequired: req.StampsRequired, Active: req.Active,
		Earn:   req.EarnServiceIDs.set(),
		Reward: req.RewardServiceIDs.set(),
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toProgramDTO(p))
}

func principal(r *http.Request) contract.Principal {
	p, _ := contract.PrincipalFrom(r.Context())
	return p
}

// Problem codes of the cards (FID-4).
const (
	CodeNoProgram = "LOYALTY_PROGRAM_NOT_FOUND"
	CodeNoStamps  = "LOYALTY_NO_STAMPS"
)

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if httpx.WriteAuthzProblem(w, r, err) {
		return
	}
	switch {
	case errors.Is(err, application.ErrCustomerNotFound), errors.Is(err, application.ErrBusinessNotFound):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusNotFound, httpx.CodeNotFound, ""))
		return
	case errors.Is(err, application.ErrNoProgram):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeNoProgram, "the business has no loyalty program"))
		return
	case errors.Is(err, application.ErrNoStamps):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeNoStamps, "the card in progress has no stamp to remove"))
		return
	}
	var verr *application.ValidationError
	if errors.As(err, &verr) {
		p := httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "one or more fields are invalid")
		for _, f := range verr.Fields {
			p.Errors = append(p.Errors, httpx.FieldError{Field: f.Field, Message: f.Code})
		}
		httpx.WriteProblem(w, r, p)
		return
	}
	h.logger.ErrorContext(r.Context(), "loyalty request failed",
		slog.String("request_id", httpx.RequestIDFrom(r.Context())),
		slog.String("error", err.Error()))
	httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusInternalServerError, httpx.CodeInternal, ""))
}
