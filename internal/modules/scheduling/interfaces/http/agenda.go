package httpapi

// Agenda of a business and "my appointments" of a customer (T6.5).

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/media"
)

// AgendaService is the subset of the application used by the agenda endpoints.
type AgendaService interface {
	Agenda(ctx context.Context, p contract.Principal, businessID uuid.UUID, q application.AgendaQuery) (application.AgendaPage, error)
	MyAppointments(ctx context.Context, p contract.Principal, q application.MyAppointmentsQuery) ([]application.MyAppointment, string, error)
	MyAppointmentDetail(ctx context.Context, p contract.Principal, id uuid.UUID) (application.MyAppointment, error)
	ToReassign(ctx context.Context, p contract.Principal, businessID uuid.UUID) (application.AgendaPage, error)
	StaffAvailability(ctx context.Context, p contract.Principal, businessID uuid.UUID, q application.StaffAvailabilityQuery) (application.Availability, error)
	CustomerAppointments(ctx context.Context, p contract.Principal, businessID, customerID uuid.UUID, q application.CustomerAppointmentsQuery) (application.CustomerHistory, error)
	StaffAppointmentDetail(ctx context.Context, p contract.Principal, businessID, id uuid.UUID) (application.StaffAppointment, error)
	BusinessStats(ctx context.Context, p contract.Principal, businessID uuid.UUID, q application.StatsQuery) (application.Stats, error)
	MyStats(ctx context.Context, p contract.Principal, q application.StatsQuery) (application.Stats, error)
}

type agendaCustomerDTO struct {
	ID         *uuid.UUID `json:"id"`
	Name       string     `json:"name"`
	Phone      string     `json:"phone"`
	HasAccount bool       `json:"hasAccount"`
}

type agendaItemDTO struct {
	ID               uuid.UUID `json:"id"`
	ProfessionalID   uuid.UUID `json:"professionalId"`
	ProfessionalName string    `json:"professionalName"`
	// P-17: the professional's profile photo, the catalog's URL; null without one.
	ProfessionalPhotoURL *string   `json:"professionalPhotoUrl"`
	ServiceID            uuid.UUID `json:"serviceId"`
	ServiceName          string    `json:"serviceName"`
	DurationMinutes      int       `json:"durationMinutes"`
	PriceMinor           int64     `json:"priceMinor"`
	// ListPriceMinor before the discount and its DiscountPercent (0 without one; ADR-0032).
	ListPriceMinor  int64 `json:"listPriceMinor"`
	DiscountPercent int   `json:"discountPercent"`
	// LoyaltyReward: the free service of a loyalty reward (FID-3; PriceMinor 0).
	LoyaltyReward     bool              `json:"loyaltyReward"`
	Currency          string            `json:"currency"`
	StartAt           time.Time         `json:"startAt"`
	EndAt             time.Time         `json:"endAt"`
	StartLocal        string            `json:"startLocal"`
	Status            string            `json:"status"`
	Customer          agendaCustomerDTO `json:"customer"`
	NeedsReassignment bool              `json:"needsReassignment"`
	CreatedAt         time.Time         `json:"createdAt"`
}

// staffAppointmentDTO is one appointment as its staff sees it (P-4): the agenda item plus what
// the transitions need.
type staffAppointmentDTO struct {
	agendaItemDTO
	TimeZone            string     `json:"timeZone"`
	Version             int        `json:"version"`
	CustomerReschedules int        `json:"customerReschedules"`
	CancelledAt         *time.Time `json:"cancelledAt"`
	CancelReason        *string    `json:"cancelReason"`
	CancelledBy         *string    `json:"cancelledBy"`
}

type agendaDTO struct {
	View       string          `json:"view"`
	From       string          `json:"from"` // first local day
	To         string          `json:"to"`   // last local day (inclusive)
	TimeZone   string          `json:"timeZone"`
	Items      []agendaItemDTO `json:"items"`
	NextCursor *string         `json:"nextCursor"`
}

type refDTO struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// professionalRefDTO is the professional of a customer's appointment, with its photo (P-17).
type professionalRefDTO struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	PhotoURL *string   `json:"photoUrl"`
}

// photoURL is the public address of a photo in the media store (nil without one), the same the
// catalog gives.
func photoURL(key string) *string {
	if key == "" {
		return nil
	}
	u := media.URL(key)
	return &u
}

type businessRefDTO struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Slug string    `json:"slug"`
}

type myAppointmentDTO struct {
	ID           uuid.UUID          `json:"id"`
	Business     businessRefDTO     `json:"business"`
	Professional professionalRefDTO `json:"professional"`
	// ServiceID (P-8): the service booked, to look up its availability when rescheduling.
	ServiceID       uuid.UUID `json:"serviceId"`
	ServiceName     string    `json:"serviceName"`
	DurationMinutes int       `json:"durationMinutes"`
	PriceMinor      int64     `json:"priceMinor"`
	// ListPriceMinor before the discount and its DiscountPercent (0 without one; ADR-0032).
	ListPriceMinor  int64 `json:"listPriceMinor"`
	DiscountPercent int   `json:"discountPercent"`
	// LoyaltyReward: the free service of a loyalty reward (FID-3; PriceMinor 0).
	LoyaltyReward bool      `json:"loyaltyReward"`
	Currency      string    `json:"currency"`
	StartAt       time.Time `json:"startAt"`
	EndAt         time.Time `json:"endAt"`
	StartLocal    string    `json:"startLocal"`
	Status        string    `json:"status"`
	// T7.8: times the customer moved it.
	CustomerReschedules int       `json:"customerReschedules"`
	CreatedAt           time.Time `json:"createdAt"`
	// Reviews (2026-11-28): the customer's review (null without one) and the last moment it may
	// write or change it (null when the appointment is not COMPLETED).
	Review          *myReviewDTO `json:"review"`
	ReviewableUntil *time.Time   `json:"reviewableUntil"`
}

type myAppointmentsDTO struct {
	Items      []myAppointmentDTO `json:"items"`
	NextCursor *string            `json:"nextCursor"`
}

func (h *Handler) agendaRoutes(rt *httpx.Router) {
	auth := func(f http.HandlerFunc) http.Handler { return h.requireAuth(f) }
	rt.Handle("GET /api/v1/business/{businessId}/agenda", auth(h.agenda))
	rt.Handle("GET /api/v1/business/{businessId}/appointments/to-reassign", auth(h.toReassign))
	rt.Handle("GET /api/v1/business/{businessId}/availability", auth(h.staffAvailability))
	rt.Handle("GET /api/v1/business/{businessId}/appointments/{appointmentId}", auth(h.staffAppointment))
	rt.Handle("GET /api/v1/business/{businessId}/customers/{customerId}/appointments", auth(h.customerAppointments))
	rt.Handle("GET /api/v1/me/appointments", auth(h.myAppointments))
	rt.Handle("GET /api/v1/me/appointments/{appointmentId}", auth(h.myAppointment))
	h.statsRoutes(rt)
}

func optionalCursor(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func queryLimit(r *http.Request) (int, bool) {
	raw := r.URL.Query().Get("limit")
	if raw == "" {
		return 0, true
	}
	n, err := strconv.Atoi(raw)
	return n, err == nil && n > 0
}

func badQuery(w http.ResponseWriter, r *http.Request, field, code string) {
	p := httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "one or more query parameters are invalid")
	p.Errors = []httpx.FieldError{{Field: field, Message: code}}
	httpx.WriteProblem(w, r, p)
}

// agenda serves GET /api/v1/business/{businessId}/agenda?view=&date=&professionalId=&cursor=&limit=.
func (h *Handler) agenda(w http.ResponseWriter, r *http.Request) {
	ids, ok := h.pathIDs(w, r, "businessId")
	if !ok {
		return
	}
	q := r.URL.Query()
	in := application.AgendaQuery{Cursor: q.Get("cursor")}
	if v := q.Get("view"); v != "" {
		if in.View, ok = domain.ParseView(v); !ok {
			badQuery(w, r, "view", "INVALID_VIEW")
			return
		}
	}
	if d := q.Get("date"); d != "" {
		if in.Date, ok = domain.ParseLocalDate(d); !ok {
			badQuery(w, r, "date", "INVALID_DATE")
			return
		}
	}
	if pro := q.Get("professionalId"); pro != "" {
		id, err := uuid.Parse(pro)
		if err != nil {
			badQuery(w, r, "professionalId", "INVALID_ID")
			return
		}
		in.ProfessionalID = id
	}
	if in.Limit, ok = queryLimit(r); !ok {
		badQuery(w, r, "limit", "OUT_OF_RANGE")
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	page, err := h.agendas.Agenda(r.Context(), p, ids[0], in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	view := in.View
	if view == "" {
		view = domain.ViewDay
	}
	httpx.WriteJSON(w, http.StatusOK, toAgendaDTO(view, page))
}

func toAgendaDTO(view domain.View, page application.AgendaPage) agendaDTO {
	out := agendaDTO{
		View: string(view), From: page.From.String(), To: page.To.AddDays(-1).String(), TimeZone: page.Location.String(),
		Items: make([]agendaItemDTO, 0, len(page.Items)), NextCursor: optionalCursor(page.NextCursor),
	}
	for _, a := range page.Items {
		out.Items = append(out.Items, toAgendaItemDTO(a, page.Location))
	}
	return out
}

func toAgendaItemDTO(a application.AgendaItem, loc *time.Location) agendaItemDTO {
	c := agendaCustomerDTO{Name: a.Customer.Name, Phone: a.Customer.Phone, HasAccount: a.Customer.UserID != uuid.Nil}
	if a.Customer.CustomerID != uuid.Nil {
		id := a.Customer.CustomerID
		c.ID = &id
	}
	return agendaItemDTO{
		ID: a.ID, ProfessionalID: a.ProfessionalID, ProfessionalName: a.ProfessionalName,
		ProfessionalPhotoURL: photoURL(a.ProfessionalPhotoKey), ServiceID: a.Service.ServiceID,
		ServiceName: a.Service.Name, DurationMinutes: a.Service.DurationMinutes, PriceMinor: a.Service.PriceMinor, ListPriceMinor: a.Service.ListPrice(), DiscountPercent: a.Service.DiscountPercent, LoyaltyReward: a.Service.LoyaltyReward,
		Currency: a.Service.Currency, StartAt: a.Start, EndAt: a.End, StartLocal: a.Start.In(loc).Format(time.RFC3339),
		Status: string(a.Status), Customer: c, NeedsReassignment: a.NeedsReassignment, CreatedAt: a.CreatedAt,
	}
}

type customerAppointmentsDTO struct {
	TimeZone   string          `json:"timeZone"`
	Items      []agendaItemDTO `json:"items"`
	NextCursor *string         `json:"nextCursor"`
}

// staffAvailability serves GET /api/v1/business/{businessId}/availability?serviceId=&professionalId=&date=[&excludeAppointmentId=]
// (P-9): the times the staff can book, without the minimum notice and published or not.
func (h *Handler) staffAvailability(w http.ResponseWriter, r *http.Request) {
	ids, ok := h.pathIDs(w, r, "businessId")
	if !ok {
		return
	}
	q := r.URL.Query()
	in := application.StaffAvailabilityQuery{
		ServiceID: q.Get("serviceId"), ProfessionalID: q.Get("professionalId"), Date: q.Get("date"),
		ExcludeAppointmentID: q.Get("excludeAppointmentId"),
	}
	p, _ := contract.PrincipalFrom(r.Context())
	a, err := h.agendas.StaffAvailability(r.Context(), p, ids[0], in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	// Both ids are valid UUIDs once the use case answered.
	httpx.WriteJSON(w, http.StatusOK, toAvailabilityDTO(a, uuid.MustParse(in.ServiceID), uuid.MustParse(in.ProfessionalID)))
}

// customerAppointments serves GET /api/v1/business/{businessId}/customers/{customerId}/appointments?scope=upcoming|past&cursor=&limit=
// (P-10): upcoming ascending, past newest first; a PROFESSIONAL only sees its own agenda's.
func (h *Handler) customerAppointments(w http.ResponseWriter, r *http.Request) {
	ids, ok := h.pathIDs(w, r, "businessId", "customerId")
	if !ok {
		return
	}
	q := r.URL.Query()
	in := application.CustomerAppointmentsQuery{Upcoming: true, Cursor: q.Get("cursor")}
	switch q.Get("scope") {
	case "", "upcoming":
	case "past":
		in.Upcoming = false
	default:
		badQuery(w, r, "scope", "INVALID_SCOPE")
		return
	}
	if in.Limit, ok = queryLimit(r); !ok {
		badQuery(w, r, "limit", "OUT_OF_RANGE")
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	page, err := h.agendas.CustomerAppointments(r.Context(), p, ids[0], ids[1], in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := customerAppointmentsDTO{TimeZone: page.Location.String(), Items: make([]agendaItemDTO, 0, len(page.Items)), NextCursor: optionalCursor(page.NextCursor)}
	for _, a := range page.Items {
		out.Items = append(out.Items, toAgendaItemDTO(a, page.Location))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// staffAppointment serves GET /api/v1/business/{businessId}/appointments/{appointmentId} (P-4):
// a PROFESSIONAL only sees its own agenda's (another's → 403).
func (h *Handler) staffAppointment(w http.ResponseWriter, r *http.Request) {
	ids, ok := h.pathIDs(w, r, "businessId", "appointmentId")
	if !ok {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	a, err := h.agendas.StaffAppointmentDetail(r.Context(), p, ids[0], ids[1])
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := staffAppointmentDTO{
		agendaItemDTO: toAgendaItemDTO(a.AgendaItem, a.Location), TimeZone: a.Location.String(), Version: a.Version,
		CustomerReschedules: a.CustomerReschedules, CancelReason: optional(a.CancelReason),
		CancelledBy: optional(string(a.CancelledBy)),
	}
	if !a.CancelledAt.IsZero() {
		at := a.CancelledAt
		out.CancelledAt = &at
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// toReassign serves GET /api/v1/business/{businessId}/appointments/to-reassign (OWNER, T6.7).
func (h *Handler) toReassign(w http.ResponseWriter, r *http.Request) {
	ids, ok := h.pathIDs(w, r, "businessId")
	if !ok {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	page, err := h.agendas.ToReassign(r.Context(), p, ids[0])
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toAgendaDTO(domain.ViewYear, page))
}

func toMyAppointmentDTO(a application.MyAppointment) myAppointmentDTO {
	local := a.Start.Format(time.RFC3339)
	if loc, err := time.LoadLocation(a.Business.TimeZone); err == nil && a.Business.TimeZone != "" {
		local = a.Start.In(loc).Format(time.RFC3339)
	}
	out := myAppointmentDTO{
		ID: a.ID, Business: businessRefDTO{ID: a.BusinessID, Name: a.Business.Name, Slug: a.Business.Slug},
		Professional: professionalRefDTO{ID: a.ProfessionalID, Name: a.ProfessionalName,
			PhotoURL: photoURL(a.ProfessionalPhotoKey)}, ServiceID: a.Service.ServiceID, ServiceName: a.Service.Name,
		DurationMinutes: a.Service.DurationMinutes, PriceMinor: a.Service.PriceMinor, ListPriceMinor: a.Service.ListPrice(), DiscountPercent: a.Service.DiscountPercent, LoyaltyReward: a.Service.LoyaltyReward, Currency: a.Service.Currency,
		StartAt: a.Start, EndAt: a.End, StartLocal: local, Status: string(a.Status), CustomerReschedules: a.CustomerReschedules,
		CreatedAt: a.CreatedAt, ReviewableUntil: optional(a.ReviewableUntil),
	}
	if a.Review != nil {
		r := toMyReviewDTO(*a.Review)
		out.Review = &r
	}
	return out
}

// myAppointments serves GET /api/v1/me/appointments?scope=upcoming|past&cursor=&limit=.
func (h *Handler) myAppointments(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	in := application.MyAppointmentsQuery{Upcoming: true, Cursor: q.Get("cursor")}
	switch q.Get("scope") {
	case "", "upcoming":
	case "past":
		in.Upcoming = false
	default:
		badQuery(w, r, "scope", "INVALID_SCOPE")
		return
	}
	var ok bool
	if in.Limit, ok = queryLimit(r); !ok {
		badQuery(w, r, "limit", "OUT_OF_RANGE")
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	items, next, err := h.agendas.MyAppointments(r.Context(), p, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := myAppointmentsDTO{Items: make([]myAppointmentDTO, 0, len(items)), NextCursor: optionalCursor(next)}
	for _, a := range items {
		out.Items = append(out.Items, toMyAppointmentDTO(a))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// myAppointment serves GET /api/v1/me/appointments/{appointmentId}: anyone else's is a 404.
func (h *Handler) myAppointment(w http.ResponseWriter, r *http.Request) {
	ids, ok := h.pathIDs(w, r, "appointmentId")
	if !ok {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	a, err := h.agendas.MyAppointmentDetail(r.Context(), p, ids[0])
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toMyAppointmentDTO(a))
}
