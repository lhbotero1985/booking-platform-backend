package httpapi

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// CodeInvalidEnd means the end of Booka Clínica is not after now (a new product) or is more than
// 366 days ahead.
const CodeInvalidEnd = "INVALID_END"

// ClinicalProductDTO is the Booka Clínica product of a business (C1.5, ADR-0034).
type ClinicalProductDTO struct {
	BusinessID uuid.UUID `json:"businessId"`
	// Status: ACTIVE, or READ_ONLY once EndsAt passed (records kept, never deleted).
	Status    string    `json:"status"`
	Since     time.Time `json:"since"`
	EndsAt    time.Time `json:"endsAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

func toClinicalDTO(c domain.ClinicalProduct, now time.Time) ClinicalProductDTO {
	return ClinicalProductDTO{
		BusinessID: c.BusinessID, Status: string(c.Status(now)), Since: c.Since, EndsAt: c.EndsAt, UpdatedAt: c.UpdatedAt,
	}
}

type setClinicalRequest struct {
	EndsAt *time.Time `json:"endsAt"`
}

func (h *Handler) getClinical(w http.ResponseWriter, r *http.Request) {
	h.clinicalByID(w, r, func(p contract.Principal, id uuid.UUID) (domain.ClinicalProduct, error) {
		return h.svc.ClinicalProduct(r.Context(), p, id)
	})
}

func (h *Handler) setClinical(w http.ResponseWriter, r *http.Request) {
	var req setClinicalRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	if req.EndsAt == nil {
		h.fail(w, r, &application.ValidationError{Fields: []application.FieldError{{Field: "endsAt", Code: "REQUIRED"}}})
		return
	}
	h.clinicalByID(w, r, func(p contract.Principal, id uuid.UUID) (domain.ClinicalProduct, error) {
		return h.svc.SetClinicalProduct(r.Context(), p, id, req.EndsAt.UTC())
	})
}

func (h *Handler) clinicalByID(w http.ResponseWriter, r *http.Request, f func(contract.Principal, uuid.UUID) (domain.ClinicalProduct, error)) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil || id == uuid.Nil {
		h.fail(w, r, application.ErrNotFound)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	c, err := f(p, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toClinicalDTO(c, h.svc.Now()))
}
