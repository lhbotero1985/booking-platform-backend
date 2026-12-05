package httpapi

// Business types (2026-11-28): the public list and the administrator's.

import (
	"context"
	"net/http"
	"time"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	contract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// CodeAlreadyExists is a type whose key or name is taken.
const CodeAlreadyExists = "ALREADY_EXISTS"

// TypesService is the part of the application the type endpoints use.
type TypesService interface {
	ActiveBusinessTypes(ctx context.Context) ([]domain.BusinessType, error)
	AllBusinessTypes(ctx context.Context, p contract.Principal) ([]domain.BusinessType, error)
	CreateBusinessType(ctx context.Context, p contract.Principal, in application.BusinessTypeInput) (domain.BusinessType, error)
	UpdateBusinessType(ctx context.Context, p contract.Principal, key string, in application.BusinessTypePatch) (domain.BusinessType, error)
}

func (h *Handler) typeRoutes(rt *httpx.Router) {
	auth := func(f http.HandlerFunc) http.Handler { return h.requireAuth(f) }
	rt.HandleFunc("GET /api/v1/business-types", h.publicTypes)
	rt.Handle("GET /api/v1/admin/business-types", auth(h.adminTypes))
	rt.Handle("POST /api/v1/admin/business-types", auth(h.createType))
	rt.Handle("PATCH /api/v1/admin/business-types/{key}", auth(h.updateType))
}

// typeRefDTO is a type of a business.
type typeRefDTO struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

func toTypeRefs(types []domain.TypeRef) []typeRefDTO {
	out := make([]typeRefDTO, 0, len(types))
	for _, t := range types {
		out = append(out, typeRefDTO{Key: t.Key, Name: t.Name})
	}
	return out
}

// publicTypeDTO is a type businesses can choose: Clinical says whether it brings Booka Clinical
// (HEALTH, AESTHETIC; null none, CL3) and ClinicalProfession the profession it suggests (PC-C13).
type publicTypeDTO struct {
	Key                string  `json:"key"`
	Name               string  `json:"name"`
	Clinical           *string `json:"clinical"`
	ClinicalProfession *string `json:"clinicalProfession"`
}

type typeListDTO struct {
	Items []publicTypeDTO `json:"items"`
}

func orNull(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// adminTypeDTO is an entry of the list as the administrator sees it.
type adminTypeDTO struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	SortOrder int    `json:"sortOrder"`
	Active    bool   `json:"active"`
	// Clinical and ClinicalProfession (CL3): null when the type does not bring Booka Clinical.
	Clinical           *string   `json:"clinical"`
	ClinicalProfession *string   `json:"clinicalProfession"`
	CreatedAt          time.Time `json:"createdAt"`
	UpdatedAt          time.Time `json:"updatedAt"`
}

func toAdminType(t domain.BusinessType) adminTypeDTO {
	return adminTypeDTO{Key: t.Key, Name: t.Name, SortOrder: t.SortOrder, Active: t.Active, Clinical: orNull(t.Clinical),
		ClinicalProfession: orNull(t.ClinicalProfession), CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt}
}

type adminTypeListDTO struct {
	Items []adminTypeDTO `json:"items"`
}

// publicTypes serves GET /api/v1/business-types (no authentication): the active types, in order.
func (h *Handler) publicTypes(w http.ResponseWriter, r *http.Request) {
	types, err := h.types.ActiveBusinessTypes(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := typeListDTO{Items: make([]publicTypeDTO, 0, len(types))}
	for _, t := range types {
		out.Items = append(out.Items, publicTypeDTO{Key: t.Key, Name: t.Name, Clinical: orNull(t.Clinical),
			ClinicalProfession: orNull(t.ClinicalProfession)})
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) adminTypes(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	types, err := h.types.AllBusinessTypes(r.Context(), p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := adminTypeListDTO{Items: make([]adminTypeDTO, 0, len(types))}
	for _, t := range types {
		out.Items = append(out.Items, toAdminType(t))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type createTypeRequest struct {
	Key                string `json:"key"`
	Name               string `json:"name"`
	SortOrder          int    `json:"sortOrder"`
	Clinical           string `json:"clinical"`
	ClinicalProfession string `json:"clinicalProfession"`
}

func (h *Handler) createType(w http.ResponseWriter, r *http.Request) {
	var req createTypeRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	t, err := h.types.CreateBusinessType(r.Context(), p, application.BusinessTypeInput{Key: req.Key, Name: req.Name, SortOrder: req.SortOrder,
		Clinical: req.Clinical, ClinicalProfession: req.ClinicalProfession})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toAdminType(t))
}

type updateTypeRequest struct {
	Name      *string `json:"name"`
	SortOrder *int    `json:"sortOrder"`
	Active    *bool   `json:"active"`
	// Clinical and ClinicalProfession: "" clears them (CL3).
	Clinical           *string `json:"clinical"`
	ClinicalProfession *string `json:"clinicalProfession"`
}

func (h *Handler) updateType(w http.ResponseWriter, r *http.Request) {
	var req updateTypeRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	t, err := h.types.UpdateBusinessType(r.Context(), p, r.PathValue("key"), application.BusinessTypePatch{Name: req.Name, SortOrder: req.SortOrder, Active: req.Active,
		Clinical: req.Clinical, ClinicalProfession: req.ClinicalProfession})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toAdminType(t))
}
