package httpapi

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// favoriteRoutes are the account's favorite businesses (ADR-0031).
func (h *Handler) favoriteRoutes(rt *httpx.Router) {
	auth := func(f http.HandlerFunc) http.Handler { return h.requireAuth(f) }
	rt.Handle("GET /api/v1/me/favorites", auth(h.listFavorites))
	rt.Handle("PUT /api/v1/me/favorites/{businessId}", auth(h.addFavorite))
	rt.Handle("DELETE /api/v1/me/favorites/{businessId}", auth(h.removeFavorite))
}

// favoriteDTO is a favorite: the business as the directory shows it, when it was marked and
// whether it can be booked now.
type favoriteDTO struct {
	Business    publicBusinessDTO `json:"business"`
	FavoritedAt time.Time         `json:"favoritedAt"`
	Available   bool              `json:"available"`
}

func (h *Handler) listFavorites(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	favs, err := h.svc.ListFavorites(r.Context(), p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	ids := make([]uuid.UUID, len(favs))
	for i, f := range favs {
		ids[i] = f.Business.ID()
	}
	ratings, err := h.ratingsOf(r.Context(), ids)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	bs := make([]*domain.Business, len(favs))
	for i, f := range favs {
		bs[i] = f.Business
	}
	discounted, err := h.discountedAmong(r.Context(), bs)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := struct {
		Items []favoriteDTO `json:"items"`
	}{Items: make([]favoriteDTO, 0, len(favs))}
	for _, f := range favs {
		card := toPublicDTO(f.Business, ratings[f.Business.ID()])
		card.HasDiscount = f.Available && discounted[f.Business.ID()]
		out.Items = append(out.Items, favoriteDTO{Business: card, FavoritedAt: f.FavoritedAt, Available: f.Available})
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) addFavorite(w http.ResponseWriter, r *http.Request) {
	h.changeFavorite(w, r, h.svc.AddFavorite)
}

func (h *Handler) removeFavorite(w http.ResponseWriter, r *http.Request) {
	h.changeFavorite(w, r, h.svc.RemoveFavorite)
}

func (h *Handler) changeFavorite(w http.ResponseWriter, r *http.Request, f func(ctx context.Context, p contract.Principal, id uuid.UUID) error) {
	id, ok := businessIDParam(r)
	if !ok {
		h.fail(w, r, application.ErrNotFound)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	if err := f(r.Context(), p, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
