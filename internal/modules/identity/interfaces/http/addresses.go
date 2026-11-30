package httpapi

// Addresses of the account (ADR-0030): GET/POST /me/addresses, PATCH/DELETE /me/addresses/{id}
// and POST /me/addresses/{id}/default. Only their owner sees them (another account's is 404).

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// Address problem codes.
const (
	CodeAddressLimit     = "ADDRESS_LIMIT"
	CodeAddressKindTaken = "ADDRESS_KIND_TAKEN"
)

func (h *Handler) addressRoutes(rt *httpx.Router) {
	rt.Handle("GET /api/v1/me/addresses", h.RequireAuth(http.HandlerFunc(h.listAddresses)))
	rt.Handle("POST /api/v1/me/addresses", h.RequireAuth(http.HandlerFunc(h.createAddress)))
	rt.Handle("PATCH /api/v1/me/addresses/{addressId}", h.RequireAuth(http.HandlerFunc(h.updateAddress)))
	rt.Handle("DELETE /api/v1/me/addresses/{addressId}", h.RequireAuth(http.HandlerFunc(h.deleteAddress)))
	rt.Handle("POST /api/v1/me/addresses/{addressId}/default", h.RequireAuth(http.HandlerFunc(h.setDefaultAddress)))
}

// addressRequest is a new address or the changes to one (absent or null = unchanged).
type addressRequest struct {
	Kind        *string  `json:"kind"`
	Label       *string  `json:"label"`
	AddressLine *string  `json:"addressLine"`
	Details     *string  `json:"details"`
	Latitude    *float64 `json:"latitude"`
	Longitude   *float64 `json:"longitude"`
	PlaceID     *string  `json:"placeId"`
}

func (r addressRequest) input() application.AddressInput {
	return application.AddressInput{Kind: r.Kind, Label: r.Label, Line: r.AddressLine, Details: r.Details,
		Latitude: r.Latitude, Longitude: r.Longitude, PlaceID: r.PlaceID}
}

type addressDTO struct {
	ID          uuid.UUID `json:"id"`
	Kind        string    `json:"kind"`
	Label       *string   `json:"label"`
	AddressLine string    `json:"addressLine"`
	Details     string    `json:"details"`
	Latitude    float64   `json:"latitude"`
	Longitude   float64   `json:"longitude"`
	PlaceID     *string   `json:"placeId"`
	IsDefault   bool      `json:"isDefault"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type addressListDTO struct {
	Items []addressDTO `json:"items"`
}

func toAddressDTO(a domain.Address) addressDTO {
	out := addressDTO{ID: a.ID, Kind: string(a.Kind), AddressLine: a.Line, Details: a.Details,
		Latitude: a.Latitude, Longitude: a.Longitude, IsDefault: a.IsDefault, CreatedAt: a.CreatedAt, UpdatedAt: a.UpdatedAt}
	if a.Label != "" {
		l := a.Label
		out.Label = &l
	}
	if a.PlaceID != "" {
		id := a.PlaceID
		out.PlaceID = &id
	}
	return out
}

func (h *Handler) listAddresses(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	list, err := h.svc.Addresses(r.Context(), p)
	if err != nil {
		h.failAddress(w, r, err)
		return
	}
	out := addressListDTO{Items: make([]addressDTO, 0, len(list))}
	for _, a := range list {
		out.Items = append(out.Items, toAddressDTO(a))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) createAddress(w http.ResponseWriter, r *http.Request) {
	var req addressRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	a, err := h.svc.CreateAddress(r.Context(), p, req.input())
	if err != nil {
		h.failAddress(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toAddressDTO(a))
}

func (h *Handler) updateAddress(w http.ResponseWriter, r *http.Request) {
	id, ok := h.addressID(w, r)
	if !ok {
		return
	}
	var req addressRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	a, err := h.svc.UpdateAddress(r.Context(), p, id, req.input())
	if err != nil {
		h.failAddress(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toAddressDTO(a))
}

func (h *Handler) deleteAddress(w http.ResponseWriter, r *http.Request) {
	id, ok := h.addressID(w, r)
	if !ok {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	if err := h.svc.DeleteAddress(r.Context(), p, id); err != nil {
		h.failAddress(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setDefaultAddress(w http.ResponseWriter, r *http.Request) {
	id, ok := h.addressID(w, r)
	if !ok {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	a, err := h.svc.SetDefaultAddress(r.Context(), p, id)
	if err != nil {
		h.failAddress(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toAddressDTO(a))
}

// addressID parses the path id; a malformed one is the same 404 as a missing address.
func (h *Handler) addressID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("addressId"))
	if err != nil {
		httpx.WriteAuthzProblem(w, r, contract.ErrNotFound)
		return uuid.Nil, false
	}
	return id, true
}

func (h *Handler) failAddress(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, application.ErrNotFound):
		// Another account's address answers like a missing one.
		httpx.WriteAuthzProblem(w, r, contract.ErrNotFound)
	case errors.Is(err, application.ErrAddressLimit):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeAddressLimit, "an account keeps at most 10 addresses"))
	case errors.Is(err, application.ErrAddressKindTaken):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeAddressKindTaken, "the account already has an address of that kind"))
	default:
		h.fail(w, r, err)
	}
}
