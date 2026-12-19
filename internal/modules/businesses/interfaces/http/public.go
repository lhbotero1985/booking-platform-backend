package httpapi

import (
	"context"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/domain"
	catalog "github.com/lhbotero1985/booking-platform-backend/internal/modules/catalog/contract"
	scheduling "github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/contract"
	subscriptions "github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// publicRoutes are the customer-facing endpoints (T4.6): no authentication, general rate limit.
func (h *Handler) publicRoutes(rt *httpx.Router) {
	rt.HandleFunc("GET /api/v1/businesses", h.search)
	rt.HandleFunc("GET /api/v1/businesses/cities", h.publicCities)
	rt.HandleFunc("GET /api/v1/businesses/{slug}", h.publicDetail)
}

// publicPolicyDTO are the booking rules a customer needs to know.
type publicPolicyDTO struct {
	MinLeadMinutes          int `json:"minLeadMinutes"`
	MaxAdvanceDays          int `json:"maxAdvanceDays"`
	CancellationCutoffHours int `json:"cancellationCutoffHours"`
	RescheduleCutoffHours   int `json:"rescheduleCutoffHours"`
	MaxCustomerReschedules  int `json:"maxCustomerReschedules"`
}

// publicBusinessDTO is what customers see: no status, internal settings or timestamps.
type publicBusinessDTO struct {
	ID            uuid.UUID       `json:"id"`
	Name          string          `json:"name"`
	Slug          string          `json:"slug"`
	Description   string          `json:"description"`
	ContactPhone  string          `json:"contactPhone"`
	Location      locationDTO     `json:"location"`
	TimeZone      string          `json:"timeZone"`
	Currency      string          `json:"currency"`
	BookingPolicy publicPolicyDTO `json:"bookingPolicy"`
	LogoURL       *string         `json:"logoUrl"`
	CoverURL      *string         `json:"coverUrl"`
	Types         []typeRefDTO    `json:"types"`
	// Rating of the business from its customers' reviews (2026-11-28).
	Rating ratingDTO `json:"rating"`
	// DistanceMeters from the point of a near search (ADR-0030); null otherwise.
	DistanceMeters *int `json:"distanceMeters"`
	// HasDiscount: a service is on discount today in the business (ADR-0032).
	HasDiscount bool `json:"hasDiscount"`
}

// ratingDTO is the average of the visible reviews (one decimal, null without reviews) and how
// many there are.
type ratingDTO struct {
	Average *float64 `json:"average"`
	Count   int      `json:"count"`
}

// WithRatings makes the public views show the businesses' ratings (the scheduling module's
// reviews). Call once, before serving.
func (h *Handler) WithRatings(r scheduling.Ratings) *Handler {
	h.ratings = r
	return h
}

// WithDiscounts makes the public views tell which businesses have a service on discount today
// (the catalog module's discounts, ADR-0032). Call once, before serving.
func (h *Handler) WithDiscounts(d catalog.Discounts) *Handler {
	h.discounts = d
	return h
}

// WithPlanFeatures makes the public page of a business tell whether its plan shows "Hecho con
// Booka" (phase PG, PG-B5). Call once, before serving.
func (h *Handler) WithPlanFeatures(f subscriptions.PlanFeatures) *Handler {
	h.features = f
	return h
}

// OnlineBookings counts the online appointments a business took this month against its plan's
// cap (phase PG, PG-B2; the scheduling module). limit nil: unlimited.
type OnlineBookings interface {
	OnlineAppointmentsThisMonth(ctx context.Context, businessID uuid.UUID) (used int, limit *int, err error)
}

// WithOnlineBookings makes the public page tell whether the business takes more online
// appointments this month, and its staff see how many it took (phase PG, PG-B2). Call once,
// before serving.
func (h *Handler) WithOnlineBookings(o OnlineBookings) *Handler {
	h.online = o
	return h
}

// ClosedPlanLimit is the reason a business takes no more online appointments: its plan's monthly cap.
const ClosedPlanLimit = "PLAN_APPOINTMENT_LIMIT"

// publicBusinessDetailDTO is the public page of one business: what the lists show plus what its
// plan adds to the page.
type publicBusinessDetailDTO struct {
	publicBusinessDTO
	// PoweredByBooka: the page shows "Hecho con Booka" (the free plan).
	PoweredByBooka bool `json:"poweredByBooka"`
	// AcceptingBookings is false when the business takes no more online appointments this month;
	// BookingsClosedReason says why (PLAN_APPOINTMENT_LIMIT).
	AcceptingBookings    bool    `json:"acceptingBookings"`
	BookingsClosedReason *string `json:"bookingsClosedReason"`
}

// discountedAmong tells which businesses have a service on discount on their local day; without
// a source, none.
func (h *Handler) discountedAmong(ctx context.Context, bs []*domain.Business) (map[uuid.UUID]bool, error) {
	if h.discounts == nil || len(bs) == 0 {
		return map[uuid.UUID]bool{}, nil
	}
	now := h.svc.Now()
	today := make(map[uuid.UUID]time.Time, len(bs))
	for _, b := range bs {
		loc, err := time.LoadLocation(b.TimeZone())
		if err != nil {
			return nil, err
		}
		y, m, d := now.In(loc).Date()
		today[b.ID()] = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	}
	return h.discounts.DiscountedAmong(ctx, today)
}

// ratingsOf reads the ratings of some businesses; without a source they all have none.
func (h *Handler) ratingsOf(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]scheduling.Rating, error) {
	if h.ratings == nil || len(ids) == 0 {
		return map[uuid.UUID]scheduling.Rating{}, nil
	}
	return h.ratings.BusinessRatings(ctx, ids)
}

type publicListDTO struct {
	Items      []publicBusinessDTO `json:"items"`
	NextCursor *string             `json:"nextCursor,omitempty"`
}

func toPublicDTO(b *domain.Business, rating scheduling.Rating) publicBusinessDTO {
	full, p := toDTO(b), b.Policy()
	return publicBusinessDTO{
		ID: full.ID, Name: full.Name, Slug: full.Slug, Description: full.Description, ContactPhone: full.ContactPhone,
		Location: full.Location, TimeZone: full.TimeZone, Currency: full.Currency,
		BookingPolicy: publicPolicyDTO{
			MinLeadMinutes: p.MinLeadMinutes, MaxAdvanceDays: p.MaxAdvanceDays,
			CancellationCutoffHours: p.CancellationCutoffHours, RescheduleCutoffHours: p.RescheduleCutoffHours,
			MaxCustomerReschedules: p.MaxCustomerReschedules,
		},
		LogoURL: full.LogoURL, CoverURL: full.CoverURL, Types: full.Types, Rating: ratingDTO{Average: rating.Average, Count: rating.Count},
	}
}

func (h *Handler) search(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in := application.SearchQuery{Text: q.Get("q"), Cursor: q.Get("cursor"), Type: q.Get("type")}
	// Near search (ADR-0030): lat and lng (validated together by the application) and radiusKm.
	for name, dst := range map[string]**float64{"lat": &in.Latitude, "lng": &in.Longitude} {
		if v := q.Get(name); v != "" {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil {
				h.fail(w, r, &application.ValidationError{Fields: []application.FieldError{{Field: "coordinates", Code: application.CodeInvalidCoordinates}}})
				return
			}
			*dst = &f
		}
	}
	if v := q.Get("radiusKm"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			h.fail(w, r, &application.ValidationError{Fields: []application.FieldError{{Field: "radiusKm", Code: application.CodeInvalidRadius}}})
			return
		}
		in.RadiusKm = n
	}
	if v := q.Get("cityId"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			h.fail(w, r, &application.ValidationError{Fields: []application.FieldError{{Field: "cityId", Code: "INVALID_ID"}}})
			return
		}
		in.CityID = id
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			h.fail(w, r, &application.ValidationError{Fields: []application.FieldError{{Field: "limit", Code: application.CodeInvalidLimit}}})
			return
		}
		in.Limit = n
	}
	hits, next, err := h.svc.SearchHits(r.Context(), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	ids := make([]uuid.UUID, 0, len(hits))
	for _, hit := range hits {
		ids = append(ids, hit.Business.ID())
	}
	ratings, err := h.ratingsOf(r.Context(), ids)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	bs := make([]*domain.Business, len(hits))
	for i, hit := range hits {
		bs[i] = hit.Business
	}
	discounted, err := h.discountedAmong(r.Context(), bs)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := publicListDTO{Items: make([]publicBusinessDTO, 0, len(hits))}
	near := in.Latitude != nil
	for _, hit := range hits {
		dto := toPublicDTO(hit.Business, ratings[hit.Business.ID()])
		dto.HasDiscount = discounted[hit.Business.ID()]
		if near {
			m := int(math.Round(hit.Distance))
			dto.DistanceMeters = &m
		}
		out.Items = append(out.Items, dto)
	}
	if next != "" {
		out.NextCursor = &next
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// publicCityDTO is a city where the public search finds businesses.
type publicCityDTO struct {
	ID            uuid.UUID `json:"id"`
	DivisionID    uuid.UUID `json:"divisionId"`
	Name          string    `json:"name"`
	BusinessCount int       `json:"businessCount"`
}

// publicCities serves GET /api/v1/businesses/cities (no authentication).
func (h *Handler) publicCities(w http.ResponseWriter, r *http.Request) {
	cities, err := h.svc.PublicCities(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := struct {
		Items []publicCityDTO `json:"items"`
	}{Items: make([]publicCityDTO, 0, len(cities))}
	for _, c := range cities {
		out.Items = append(out.Items, publicCityDTO{ID: c.ID, DivisionID: c.DivisionID, Name: c.Name, BusinessCount: c.Businesses})
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

func (h *Handler) publicDetail(w http.ResponseWriter, r *http.Request) {
	b, err := h.svc.GetPublic(r.Context(), r.PathValue("slug"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	ratings, err := h.ratingsOf(r.Context(), []uuid.UUID{b.ID()})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	discounted, err := h.discountedAmong(r.Context(), []*domain.Business{b})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	dto := publicBusinessDetailDTO{publicBusinessDTO: toPublicDTO(b, ratings[b.ID()])}
	dto.HasDiscount = discounted[b.ID()]
	if h.features != nil {
		f, err := h.features.FeaturesOf(r.Context(), b.ID())
		if err != nil {
			h.fail(w, r, err)
			return
		}
		dto.PoweredByBooka = f.PoweredByBooka
	}
	dto.AcceptingBookings = true
	if h.online != nil {
		used, limit, err := h.online.OnlineAppointmentsThisMonth(r.Context(), b.ID())
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if limit != nil && used >= *limit {
			reason := ClosedPlanLimit
			dto.AcceptingBookings, dto.BookingsClosedReason = false, &reason
		}
	}
	httpx.WriteJSON(w, http.StatusOK, dto)
}
