// Package httpapi exposes the subscriptions endpoints (PLATFORM_ADMIN, T4.3b) and the plans
// (public list and administration, ADR-0023).
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// Problem codes.
const (
	// CodeNotExtendable: the subscription is not a demo (running or expired) nor pending payment.
	CodeNotExtendable = "NOT_EXTENDABLE"
	// CodeNotTrialing: only a running demo can be ended (PC-C16).
	CodeNotTrialing = "NOT_TRIALING"
	// CodePlanTooSmall: the business has more ACTIVE professionals than the plan allows.
	CodePlanTooSmall = "PLAN_TOO_SMALL"
	// CodePlanInactive: the plan is no longer offered.
	CodePlanInactive = "PLAN_INACTIVE"
	// CodePlanNotPurchasable: the free plan is not bought nor assigned (phase PG).
	CodePlanNotPurchasable = "PLAN_NOT_PURCHASABLE"
	// CodeAlreadyExists: another plan has that name.
	CodeAlreadyExists = "ALREADY_EXISTS"
)

// Service is the subset of the application used by these handlers.
type Service interface {
	// Now is the service's clock, so "entitled" is evaluated at the same instant as its rules.
	Now() time.Time
	Get(ctx context.Context, p contract.Principal, businessID uuid.UUID) (domain.Subscription, error)
	ExtendTrial(ctx context.Context, p contract.Principal, businessID uuid.UUID, days int) (domain.Subscription, error)
	EndTrial(ctx context.Context, p contract.Principal, businessID uuid.UUID) (domain.Subscription, error)
	ActivateCourtesy(ctx context.Context, p contract.Principal, businessID uuid.UUID) (domain.Subscription, error)
	ChangePlan(ctx context.Context, p contract.Principal, businessID uuid.UUID, key string) (domain.Subscription, error)
	ActivePlans(ctx context.Context) ([]domain.Plan, error)
	AllPlans(ctx context.Context, p contract.Principal) ([]domain.Plan, error)
	UpdatePlan(ctx context.Context, p contract.Principal, key string, in application.PlanPatch) (domain.Plan, error)
	SubscriptionsMetrics(ctx context.Context, p contract.Principal) (application.SubscriptionsSnapshot, error)
	RevenueMetrics(ctx context.Context, p contract.Principal, q period.Query) (application.Revenue, error)
	GrowthMetrics(ctx context.Context, p contract.Principal, q period.Query) (application.Growth, error)
	AcquisitionMetrics(ctx context.Context, p contract.Principal, q period.Query) (application.Acquisition, error)
	ListSpend(ctx context.Context, p contract.Principal, from, to string) ([]domain.Spend, error)
	RecordSpend(ctx context.Context, p contract.Principal, in application.SpendInput) (domain.Spend, error)
	DeleteSpend(ctx context.Context, p contract.Principal, id uuid.UUID) error
	ClinicalProduct(ctx context.Context, p contract.Principal, businessID uuid.UUID) (application.ClinicalView, error)
	SetClinicalProduct(ctx context.Context, p contract.Principal, businessID uuid.UUID, endsAt time.Time) (application.ClinicalView, error)
}

// Handler serves the subscriptions endpoints.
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
	rt.Handle("GET /api/v1/admin/businesses/{id}/subscription", auth(h.get))
	rt.Handle("POST /api/v1/admin/businesses/{id}/subscription/extend-trial", auth(h.extend))
	rt.Handle("POST /api/v1/admin/businesses/{id}/subscription/end-trial", auth(h.endTrial))
	rt.Handle("POST /api/v1/admin/businesses/{id}/subscription/activate", auth(h.activate))
	rt.Handle("PUT /api/v1/admin/businesses/{id}/subscription/plan", auth(h.changePlan))
	rt.HandleFunc("GET /api/v1/plans", h.listPlans)
	rt.Handle("GET /api/v1/admin/plans", auth(h.adminPlans))
	rt.Handle("PATCH /api/v1/admin/plans/{key}", auth(h.updatePlan))
	rt.Handle("GET /api/v1/admin/metrics/subscriptions", auth(h.subscriptionsMetrics))
	rt.Handle("GET /api/v1/admin/metrics/revenue", auth(h.revenueMetrics))
	rt.Handle("GET /api/v1/admin/metrics/growth", auth(h.growthMetrics))
	rt.Handle("GET /api/v1/admin/metrics/acquisition", auth(h.acquisitionMetrics))
	rt.Handle("GET /api/v1/admin/acquisition-spend", auth(h.listSpend))
	rt.Handle("PUT /api/v1/admin/acquisition-spend", auth(h.recordSpend))
	rt.Handle("DELETE /api/v1/admin/acquisition-spend/{id}", auth(h.deleteSpend))
	rt.Handle("GET /api/v1/admin/businesses/{id}/clinical-product", auth(h.getClinical))
	rt.Handle("PUT /api/v1/admin/businesses/{id}/clinical-product", auth(h.setClinical))
}

// SubscriptionDTO is the representation of a subscription; Entitled tells whether the business
// may be visible and take bookings right now.
type SubscriptionDTO struct {
	BusinessID  uuid.UUID  `json:"businessId"`
	Status      string     `json:"status"`
	TrialEndsAt *time.Time `json:"trialEndsAt"`
	ExpiredAt   *time.Time `json:"expiredAt"`
	Entitled    bool       `json:"entitled"`
	// Plan is the key of the plan (null without one: demo or pending payment).
	Plan *string `json:"plan"`
}

// ToDTO converts a subscription evaluated at now.
func ToDTO(s domain.Subscription, now time.Time) SubscriptionDTO {
	d := SubscriptionDTO{
		BusinessID: s.BusinessID, Status: string(s.Status), TrialEndsAt: s.TrialEndsAt, ExpiredAt: s.ExpiredAt,
		Entitled: s.Entitled(now),
	}
	if s.PlanKey != "" {
		k := s.PlanKey
		d.Plan = &k
	}
	return d
}

// PlanDTO is a plan as anyone sees it: prices in minor units of currency (both 0: the free
// plan); maxProfessionals and monthlyAppointments null are unlimited.
type PlanDTO struct {
	Key                    string `json:"key"`
	Name                   string `json:"name"`
	MaxProfessionals       *int   `json:"maxProfessionals"`
	MonthlyPrice           int64  `json:"monthlyPrice"`
	AnnualPrice            int64  `json:"annualPrice"`
	Currency               string `json:"currency"`
	MonthlyAppointments    *int   `json:"monthlyAppointments"`
	WhatsAppNotifications  bool   `json:"whatsappNotifications"`
	AssistantConversations int    `json:"assistantConversations"`
	PoweredByBooka         bool   `json:"poweredByBooka"`
}

// AdminPlanDTO adds what the administrator manages.
type AdminPlanDTO struct {
	PlanDTO
	SortOrder int       `json:"sortOrder"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toPlanDTO(p domain.Plan) PlanDTO {
	return PlanDTO{
		Key: p.Key, Name: p.Name, MaxProfessionals: p.MaxProfessionals, MonthlyPrice: p.MonthlyPrice,
		AnnualPrice: p.AnnualPrice, Currency: p.Currency, MonthlyAppointments: p.MonthlyAppointments,
		WhatsAppNotifications: p.WhatsAppNotifications, AssistantConversations: p.AssistantConversations,
		PoweredByBooka: p.PoweredByBooka,
	}
}

func toAdminPlanDTO(p domain.Plan) AdminPlanDTO {
	return AdminPlanDTO{PlanDTO: toPlanDTO(p), SortOrder: p.SortOrder, Active: p.Active, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

type planList[T any] struct {
	Items []T `json:"items"`
}

func (h *Handler) listPlans(w http.ResponseWriter, r *http.Request) {
	plans, err := h.svc.ActivePlans(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := planList[PlanDTO]{Items: make([]PlanDTO, 0, len(plans))}
	for _, p := range plans {
		out.Items = append(out.Items, toPlanDTO(p))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) adminPlans(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	plans, err := h.svc.AllPlans(r.Context(), p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := planList[AdminPlanDTO]{Items: make([]AdminPlanDTO, 0, len(plans))}
	for _, pl := range plans {
		out.Items = append(out.Items, toAdminPlanDTO(pl))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type updatePlanRequest struct {
	Name *string `json:"name"`
	// MaxProfessionals: absent keeps it, null makes the plan unlimited.
	MaxProfessionals json.RawMessage `json:"maxProfessionals"`
	MonthlyPrice     *int64          `json:"monthlyPrice"`
	AnnualPrice      *int64          `json:"annualPrice"`
	SortOrder        *int            `json:"sortOrder"`
	Active           *bool           `json:"active"`
	// MonthlyAppointments: absent keeps it, null makes the appointments unlimited.
	MonthlyAppointments    json.RawMessage `json:"monthlyAppointments"`
	WhatsAppNotifications  *bool           `json:"whatsappNotifications"`
	AssistantConversations *int            `json:"assistantConversations"`
	PoweredByBooka         *bool           `json:"poweredByBooka"`
}

// nullableInt reads a field that may be absent (set false), null (set, nil) or an integer.
func nullableInt(raw json.RawMessage) (set bool, n *int, ok bool) {
	if raw == nil {
		return false, nil, true
	}
	if string(raw) == "null" {
		return true, nil, true
	}
	var v int
	if err := json.Unmarshal(raw, &v); err != nil {
		return true, nil, false
	}
	return true, &v, true
}

func (h *Handler) updatePlan(w http.ResponseWriter, r *http.Request) {
	var req updatePlanRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	in := application.PlanPatch{
		Name: req.Name, MonthlyPrice: req.MonthlyPrice, AnnualPrice: req.AnnualPrice, SortOrder: req.SortOrder, Active: req.Active,
		WhatsAppNotifications: req.WhatsAppNotifications, AssistantConversations: req.AssistantConversations,
		PoweredByBooka: req.PoweredByBooka,
	}
	var verr application.ValidationError
	var ok bool
	if in.SetMaxProfessionals, in.MaxProfessionals, ok = nullableInt(req.MaxProfessionals); !ok {
		verr.Fields = append(verr.Fields, application.FieldError{Field: "maxProfessionals", Code: application.CodeInvalidProfessionals})
	}
	if in.SetMonthlyAppointments, in.MonthlyAppointments, ok = nullableInt(req.MonthlyAppointments); !ok {
		verr.Fields = append(verr.Fields, application.FieldError{Field: "monthlyAppointments", Code: application.CodeInvalidAppointments})
	}
	if len(verr.Fields) > 0 {
		h.fail(w, r, &verr)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	plan, err := h.svc.UpdatePlan(r.Context(), p, r.PathValue("key"), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toAdminPlanDTO(plan))
}

type extendRequest struct {
	Days int `json:"days"`
}

type changePlanRequest struct {
	Plan string `json:"plan"`
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	h.byID(w, r, func(ctx context.Context, p contract.Principal, id uuid.UUID) (domain.Subscription, error) {
		return h.svc.Get(ctx, p, id)
	})
}

func (h *Handler) extend(w http.ResponseWriter, r *http.Request) {
	var req extendRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	h.byID(w, r, func(ctx context.Context, p contract.Principal, id uuid.UUID) (domain.Subscription, error) {
		return h.svc.ExtendTrial(ctx, p, id, req.Days)
	})
}

func (h *Handler) endTrial(w http.ResponseWriter, r *http.Request) {
	h.byID(w, r, h.svc.EndTrial)
}

func (h *Handler) activate(w http.ResponseWriter, r *http.Request) {
	h.byID(w, r, h.svc.ActivateCourtesy)
}

func (h *Handler) changePlan(w http.ResponseWriter, r *http.Request) {
	var req changePlanRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	h.byID(w, r, func(ctx context.Context, p contract.Principal, id uuid.UUID) (domain.Subscription, error) {
		return h.svc.ChangePlan(ctx, p, id, req.Plan)
	})
}

func (h *Handler) byID(w http.ResponseWriter, r *http.Request, f func(context.Context, contract.Principal, uuid.UUID) (domain.Subscription, error)) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, application.ErrNotFound)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	s, err := f(r.Context(), p, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, ToDTO(s, h.svc.Now()))
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if httpx.WriteAuthzProblem(w, r, err) || httpx.WritePeriodProblem(w, r, err) {
		return
	}
	var verr *application.ValidationError
	var small *application.PlanTooSmallError
	switch {
	case errors.As(err, &verr):
		p := httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "one or more fields are invalid")
		for _, f := range verr.Fields {
			p.Errors = append(p.Errors, httpx.FieldError{Field: f.Field, Message: f.Code})
		}
		httpx.WriteProblem(w, r, p)
	case errors.As(err, &small):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodePlanTooSmall, fmt.Sprintf(
			"the business has %d active professionals and the plan allows %d; deactivate professionals first", small.Active, small.Max)))
	case errors.Is(err, application.ErrInvalidSpendRange):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRange,
			"to must not be before from; at most 60 months"))
	case errors.Is(err, application.ErrPlanInactive):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodePlanInactive, "the plan is not offered"))
	case errors.Is(err, application.ErrPlanNotPurchasable):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodePlanNotPurchasable,
			"the free plan is not bought; a business gets it when its demo or paid plan ends"))
	case errors.Is(err, application.ErrPlanNameTaken):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeAlreadyExists, "another plan has that name"))
	case errors.Is(err, application.ErrNotFound), errors.Is(err, application.ErrPlanNotFound):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusNotFound, httpx.CodeNotFound, ""))
	case errors.Is(err, domain.ErrInvalidExtension):
		p := httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "one or more fields are invalid")
		p.Errors = []httpx.FieldError{{Field: "days", Message: "INVALID_DAYS"}}
		httpx.WriteProblem(w, r, p)
	case errors.Is(err, domain.ErrInvalidClinicalEnd):
		p := httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "one or more fields are invalid")
		p.Errors = []httpx.FieldError{{Field: "endsAt", Message: CodeInvalidEnd}}
		httpx.WriteProblem(w, r, p)
	case errors.Is(err, domain.ErrNotTrialing):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeNotTrialing, "only a running demo can be ended"))
	case errors.Is(err, domain.ErrNotExtendable):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeNotExtendable, "only demos and businesses pending payment can be extended"))
	default:
		h.logger.ErrorContext(r.Context(), "subscriptions request failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())),
			slog.String("error", err.Error()))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusInternalServerError, httpx.CodeInternal, ""))
	}
}
