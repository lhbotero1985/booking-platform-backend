package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/application"
	catalog "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// Problem codes of the discounts (ADR-0032).
const (
	// CodeDiscountOverlap: a service already has another discount on some of those dates.
	CodeDiscountOverlap = "DISCOUNT_OVERLAP"
	// CodeDiscountEnded: the discount was ended; it can no longer change.
	CodeDiscountEnded = "DISCOUNT_ENDED"
)

// DiscountsService manages the discounts of a business (ADR-0032).
type DiscountsService interface {
	ListDiscounts(ctx context.Context, p contract.Principal, businessID uuid.UUID) ([]application.DiscountView, error)
	CreateDiscount(ctx context.Context, p contract.Principal, businessID uuid.UUID, in application.DiscountInput) (application.DiscountView, error)
	UpdateDiscount(ctx context.Context, p contract.Principal, businessID, id uuid.UUID, in application.DiscountInput) (application.DiscountView, error)
	EndDiscount(ctx context.Context, p contract.Principal, businessID, id uuid.UUID) (application.DiscountView, error)
}

func (h *Handler) discountRoutes(rt *httpx.Router) {
	auth := func(f http.HandlerFunc) http.Handler { return h.requireAuth(f) }
	rt.Handle("GET /api/v1/business/{businessId}/discounts", auth(h.listDiscounts))
	rt.Handle("POST /api/v1/business/{businessId}/discounts", auth(h.createDiscount))
	rt.Handle("PATCH /api/v1/business/{businessId}/discounts/{discountId}", auth(h.updateDiscount))
	rt.Handle("POST /api/v1/business/{businessId}/discounts/{discountId}/end", auth(h.endDiscount))
}

type discountDTO struct {
	ID         uuid.UUID   `json:"id"`
	Name       string      `json:"name"`
	Percent    int         `json:"percent"`
	StartsOn   string      `json:"startsOn"`
	EndsOn     string      `json:"endsOn"`
	Weekdays   []string    `json:"weekdays"`
	ServiceIDs []uuid.UUID `json:"serviceIds"`
	State      string      `json:"state"`
	EndedAt    *time.Time  `json:"endedAt"`
	CreatedAt  time.Time   `json:"createdAt"`
	UpdatedAt  time.Time   `json:"updatedAt"`
}

type discountRequest struct {
	Name       *string      `json:"name"`
	Percent    *int         `json:"percent"`
	StartsOn   *string      `json:"startsOn"`
	EndsOn     *string      `json:"endsOn"`
	Weekdays   *[]string    `json:"weekdays"`
	ServiceIDs *[]uuid.UUID `json:"serviceIds"`
}

func (q discountRequest) input() application.DiscountInput {
	return application.DiscountInput{Name: q.Name, Percent: q.Percent, StartsOn: q.StartsOn, EndsOn: q.EndsOn, Weekdays: q.Weekdays, ServiceIDs: q.ServiceIDs}
}

func toDiscountDTO(d application.DiscountView) discountDTO {
	days := d.Weekdays.Days()
	names := make([]string, len(days))
	for i, wd := range days {
		names[i] = strings.ToUpper(wd.String())
	}
	out := discountDTO{
		ID: d.ID, Name: d.Name, Percent: d.Percent, StartsOn: d.StartsOn.Format(time.DateOnly), EndsOn: d.EndsOn.Format(time.DateOnly),
		Weekdays: names, ServiceIDs: d.ServiceIDs, State: d.State, CreatedAt: d.CreatedAt.UTC(), UpdatedAt: d.UpdatedAt.UTC(),
	}
	if out.ServiceIDs == nil {
		out.ServiceIDs = []uuid.UUID{}
	}
	if d.EndedAt != nil {
		t := d.EndedAt.UTC()
		out.EndedAt = &t
	}
	return out
}

func (h *Handler) listDiscounts(w http.ResponseWriter, r *http.Request) {
	v, ok := ids(r, "businessId")
	if !ok {
		h.fail(w, r, contract.ErrNotFound)
		return
	}
	ds, err := h.svc.ListDiscounts(r.Context(), principal(r), v[0])
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := struct {
		Items []discountDTO `json:"items"`
	}{Items: make([]discountDTO, 0, len(ds))}
	for _, d := range ds {
		out.Items = append(out.Items, toDiscountDTO(d))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) createDiscount(w http.ResponseWriter, r *http.Request) {
	var req discountRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	v, ok := ids(r, "businessId")
	if !ok {
		h.fail(w, r, contract.ErrNotFound)
		return
	}
	d, err := h.svc.CreateDiscount(r.Context(), principal(r), v[0], req.input())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toDiscountDTO(d))
}

func (h *Handler) updateDiscount(w http.ResponseWriter, r *http.Request) {
	var req discountRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	v, ok := ids(r, "businessId", "discountId")
	if !ok {
		h.fail(w, r, contract.ErrNotFound)
		return
	}
	d, err := h.svc.UpdateDiscount(r.Context(), principal(r), v[0], v[1], req.input())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toDiscountDTO(d))
}

func (h *Handler) endDiscount(w http.ResponseWriter, r *http.Request) {
	v, ok := ids(r, "businessId", "discountId")
	if !ok {
		h.fail(w, r, contract.ErrNotFound)
		return
	}
	d, err := h.svc.EndDiscount(r.Context(), principal(r), v[0], v[1])
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toDiscountDTO(d))
}

// publicDiscountDTO is the discount of a service today in the public catalog (ADR-0032).
type publicDiscountDTO struct {
	Name                 string `json:"name"`
	Percent              int    `json:"percent"`
	DiscountedPriceMinor int64  `json:"discountedPriceMinor"`
	EndsOn               string `json:"endsOn"`
}

func toPublicDiscount(p catalog.Price) *publicDiscountDTO {
	if p.DiscountPercent == 0 {
		return nil
	}
	return &publicDiscountDTO{Name: p.DiscountName, Percent: p.DiscountPercent, DiscountedPriceMinor: p.PriceMinor, EndsOn: p.DiscountEndsOn.Format(time.DateOnly)}
}
