package httpapi

// The owner's pause (ADR-0029): POST /api/v1/business/{businessId}/inactivate and /reactivate,
// both with the OWNER's password.

import (
	"net/http"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// Problem codes of the pause.
const (
	CodeBusinessNotActive   = "BUSINESS_NOT_ACTIVE"
	CodeBusinessNotInactive = "BUSINESS_NOT_INACTIVE"
	CodePaymentRequired     = "PAYMENT_REQUIRED"
)

func (h *Handler) pauseRoutes(rt *httpx.Router) {
	rt.Handle("POST /api/v1/business/{businessId}/inactivate", h.requireAuth(http.HandlerFunc(h.inactivate)))
	rt.Handle("POST /api/v1/business/{businessId}/reactivate", h.requireAuth(http.HandlerFunc(h.reactivate)))
}

type passwordRequest struct {
	Password string `json:"password"`
}

type inactivatedDTO struct {
	Business businessDTO `json:"business"`
	// CanceledAppointments is how many future appointments were canceled (their customers
	// are told).
	CanceledAppointments int `json:"canceledAppointments"`
}

func (h *Handler) inactivate(w http.ResponseWriter, r *http.Request) {
	id, ok := businessIDParam(r)
	if !ok {
		h.fail(w, r, application.ErrNotFound)
		return
	}
	var req passwordRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	res, err := h.svc.InactivateBusiness(r.Context(), p, id, req.Password)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, inactivatedDTO{Business: toDTO(res.Business), CanceledAppointments: res.Canceled})
}

func (h *Handler) reactivate(w http.ResponseWriter, r *http.Request) {
	id, ok := businessIDParam(r)
	if !ok {
		h.fail(w, r, application.ErrNotFound)
		return
	}
	var req passwordRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	b, err := h.svc.ReactivateBusiness(r.Context(), p, id, req.Password)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toDTO(b))
}
