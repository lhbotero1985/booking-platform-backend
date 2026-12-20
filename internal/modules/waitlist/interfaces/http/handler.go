// Package httpapi exposes the waitlist endpoints (ADR-0044): the customer's own entries under
// /api/v1/me/waitlist and the business's list under /api/v1/business/{businessId}/waitlist (the
// businessId is checked against the caller's memberships; another business is a 404).
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/waitlist/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// Problem codes.
const (
	CodeSlotsAvailable = "WAITLIST_SLOTS_AVAILABLE"
	CodeLimit          = "WAITLIST_LIMIT"
	CodeDuplicate      = "WAITLIST_DUPLICATE"
	CodeNotActive      = "WAITLIST_ENTRY_NOT_ACTIVE"
	CodePhoneRequired  = "PHONE_REQUIRED"
)

// Service is the subset of the application used by these handlers.
type Service interface {
	Join(ctx context.Context, p contract.Principal, in application.JoinInput) (application.View, error)
	MyEntries(ctx context.Context, p contract.Principal) ([]application.View, error)
	CancelMine(ctx context.Context, p contract.Principal, id uuid.UUID) error
	DayList(ctx context.Context, p contract.Principal, businessID uuid.UUID, date string) ([]application.View, error)
	StaffAdd(ctx context.Context, p contract.Principal, in application.JoinInput) (application.View, error)
	StaffRemove(ctx context.Context, p contract.Principal, businessID, id uuid.UUID) error
	Metrics(ctx context.Context, p contract.Principal, businessID uuid.UUID) (application.Metrics, error)
}

// Handler serves the waitlist endpoints.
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
	rt.Handle("POST /api/v1/me/waitlist", auth(h.join))
	rt.Handle("GET /api/v1/me/waitlist", auth(h.mine))
	rt.Handle("DELETE /api/v1/me/waitlist/{entryId}", auth(h.cancelMine))
	rt.Handle("GET /api/v1/business/{businessId}/waitlist", auth(h.dayList))
	rt.Handle("POST /api/v1/business/{businessId}/waitlist", auth(h.staffAdd))
	rt.Handle("DELETE /api/v1/business/{businessId}/waitlist/{entryId}", auth(h.staffRemove))
	rt.Handle("GET /api/v1/business/{businessId}/waitlist/metrics", auth(h.metrics))
}

type entryDTO struct {
	ID               uuid.UUID  `json:"id"`
	BusinessID       uuid.UUID  `json:"businessId"`
	BusinessName     string     `json:"businessName"`
	BusinessSlug     string     `json:"businessSlug"`
	ServiceID        uuid.UUID  `json:"serviceId"`
	ServiceName      string     `json:"serviceName"`
	ProfessionalID   *uuid.UUID `json:"professionalId"`
	ProfessionalName *string    `json:"professionalName"`
	Date             string     `json:"date"`
	Window           string     `json:"window"`
	WindowStart      time.Time  `json:"windowStartAt"`
	WindowEnd        time.Time  `json:"windowEndAt"`
	Status           string     `json:"status"`
	Source           string     `json:"source"`
	AppointmentID    *uuid.UUID `json:"appointmentId"`
	CreatedAt        time.Time  `json:"createdAt"`
	ClosedAt         *time.Time `json:"closedAt"`
	// The staff's list only.
	Customer *customerDTO `json:"customer,omitempty"`
}

type customerDTO struct {
	CustomerID *uuid.UUID `json:"customerId"`
	Name       string     `json:"name"`
	Phone      string     `json:"phone"`
}

func toDTO(v application.View, staff bool) entryDTO {
	out := entryDTO{
		ID: v.ID, BusinessID: v.BusinessID, BusinessName: v.BusinessName, BusinessSlug: v.BusinessSlug,
		ServiceID: v.ServiceID, ServiceName: v.ServiceName, Date: v.Date.Format(time.DateOnly), Window: string(v.Window),
		WindowStart: v.From.UTC(), WindowEnd: v.To.UTC(), Status: string(v.Status), Source: string(v.Source),
		CreatedAt: v.CreatedAt.UTC(),
	}
	if v.ProfessionalID != uuid.Nil {
		id, name := v.ProfessionalID, v.ProfessionalName
		out.ProfessionalID, out.ProfessionalName = &id, &name
	}
	if v.AppointmentID != uuid.Nil {
		id := v.AppointmentID
		out.AppointmentID = &id
	}
	if v.ClosedAt != nil {
		t := v.ClosedAt.UTC()
		out.ClosedAt = &t
	}
	if staff {
		c := &customerDTO{Name: v.CustomerName, Phone: v.CustomerPhone}
		if v.CustomerID != uuid.Nil {
			id := v.CustomerID
			c.CustomerID = &id
		}
		out.Customer = c
	}
	return out
}

func toDTOs(vs []application.View, staff bool) []entryDTO {
	out := make([]entryDTO, len(vs))
	for i, v := range vs {
		out[i] = toDTO(v, staff)
	}
	return out
}

// optionalID is a uuid that may be absent or null (any professional).
type optionalID struct {
	ID      uuid.UUID
	Invalid bool
}

// UnmarshalJSON implements json.Unmarshaler.
func (o *optionalID) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		o.Invalid = true
		return nil //nolint:nilerr // reported as a field error
	}
	id, err := uuid.Parse(s)
	if err != nil || id == uuid.Nil {
		o.Invalid = true
		return nil //nolint:nilerr // reported as a field error
	}
	o.ID = id
	return nil
}

type joinRequest struct {
	BusinessID     optionalID `json:"businessId"`
	CustomerID     optionalID `json:"customerId"`
	ServiceID      optionalID `json:"serviceId"`
	ProfessionalID optionalID `json:"professionalId"`
	Date           string     `json:"date"`
	Window         string     `json:"window"`
}

// invalidIDs reports the ids that are present but not uuids.
func (r joinRequest) invalidIDs() *application.ValidationError {
	var verr application.ValidationError
	for field, id := range map[string]optionalID{
		"businessId": r.BusinessID, "customerId": r.CustomerID, "serviceId": r.ServiceID, "professionalId": r.ProfessionalID,
	} {
		if id.Invalid {
			verr.Fields = append(verr.Fields, application.FieldError{Field: field, Code: application.CodeInvalid})
		}
	}
	if len(verr.Fields) == 0 {
		return nil
	}
	return &verr
}

func (r joinRequest) input() application.JoinInput {
	return application.JoinInput{
		BusinessID: r.BusinessID.ID, CustomerID: r.CustomerID.ID, ServiceID: r.ServiceID.ID,
		ProfessionalID: r.ProfessionalID.ID, Date: r.Date, Window: r.Window,
	}
}

func (h *Handler) join(w http.ResponseWriter, r *http.Request) {
	var req joinRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if verr := req.invalidIDs(); verr != nil {
		h.fail(w, r, verr)
		return
	}
	in := req.input()
	in.CustomerID = uuid.Nil // a customer joins for themself
	v, err := h.svc.Join(r.Context(), principal(r), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toDTO(v, false))
}

func (h *Handler) mine(w http.ResponseWriter, r *http.Request) {
	vs, err := h.svc.MyEntries(r.Context(), principal(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		Entries []entryDTO `json:"entries"`
	}{toDTOs(vs, false)})
}

func (h *Handler) cancelMine(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("entryId"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, application.ErrNotFound)
		return
	}
	if err := h.svc.CancelMine(r.Context(), principal(r), id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func businessID(r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("businessId"))
	return id, err == nil && id != uuid.Nil
}

func (h *Handler) dayList(w http.ResponseWriter, r *http.Request) {
	biz, ok := businessID(r)
	if !ok {
		h.fail(w, r, contract.ErrNotFound)
		return
	}
	vs, err := h.svc.DayList(r.Context(), principal(r), biz, r.URL.Query().Get("date"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, struct {
		Entries []entryDTO `json:"entries"`
	}{toDTOs(vs, true)})
}

func (h *Handler) staffAdd(w http.ResponseWriter, r *http.Request) {
	var req joinRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	biz, ok := businessID(r)
	if !ok {
		h.fail(w, r, contract.ErrNotFound)
		return
	}
	if verr := req.invalidIDs(); verr != nil {
		h.fail(w, r, verr)
		return
	}
	in := req.input()
	in.BusinessID = biz
	v, err := h.svc.StaffAdd(r.Context(), principal(r), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toDTO(v, true))
}

func (h *Handler) staffRemove(w http.ResponseWriter, r *http.Request) {
	biz, ok := businessID(r)
	if !ok {
		h.fail(w, r, contract.ErrNotFound)
		return
	}
	id, err := uuid.Parse(r.PathValue("entryId"))
	if err != nil || id == uuid.Nil {
		id = uuid.Nil // authorization first: another business stays a 404
	}
	if err := h.svc.StaffRemove(r.Context(), principal(r), biz, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type metricsDTO struct {
	Entries           int `json:"entries"`
	Active            int `json:"active"`
	Notified          int `json:"notified"`
	Booked            int `json:"booked"`
	BookedAfterNotice int `json:"bookedAfterNotice"`
	Expired           int `json:"expired"`
	Canceled          int `json:"cancelled"` //nolint:misspell // API field, same spelling as the CANCELLED status
}

func (h *Handler) metrics(w http.ResponseWriter, r *http.Request) {
	biz, ok := businessID(r)
	if !ok {
		h.fail(w, r, contract.ErrNotFound)
		return
	}
	m, err := h.svc.Metrics(r.Context(), principal(r), biz)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, metricsDTO(m))
}

func principal(r *http.Request) contract.Principal {
	p, _ := contract.PrincipalFrom(r.Context())
	return p
}

type slotDTO struct {
	ProfessionalID uuid.UUID `json:"professionalId"`
	StartAt        time.Time `json:"startAt"`
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if httpx.WriteAuthzProblem(w, r, err) {
		return
	}
	var slots *application.SlotsAvailableError
	var verr *application.ValidationError
	switch {
	case errors.Is(err, application.ErrNotFound):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusNotFound, httpx.CodeNotFound, ""))
	case errors.Is(err, application.ErrPhoneRequired):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusUnprocessableEntity, CodePhoneRequired, "set your mobile number (PUT /api/v1/me/phone) first"))
	case errors.Is(err, application.ErrLimit):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeLimit, "at most 3 active entries per business"))
	case errors.Is(err, application.ErrDuplicate):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeDuplicate, "already waiting for that"))
	case errors.Is(err, application.ErrNotActive):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeNotActive, "the entry already ended"))
	case errors.As(err, &slots):
		p := httpx.NewProblem(http.StatusConflict, CodeSlotsAvailable, "that day has free times: book one")
		list := make([]slotDTO, len(slots.Slots))
		for i, s := range slots.Slots {
			list[i] = slotDTO{ProfessionalID: s.ProfessionalID, StartAt: s.Start.UTC()}
		}
		p.Conflicts = list
		httpx.WriteProblem(w, r, p)
	case errors.As(err, &verr):
		p := httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "one or more fields are invalid")
		for _, f := range verr.Fields {
			p.Errors = append(p.Errors, httpx.FieldError{Field: f.Field, Message: f.Code})
		}
		httpx.WriteProblem(w, r, p)
	default:
		h.logger.ErrorContext(r.Context(), "waitlist request failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())),
			slog.String("error", err.Error()))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusInternalServerError, httpx.CodeInternal, ""))
	}
}
