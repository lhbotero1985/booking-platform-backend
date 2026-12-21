// Package httpapi exposes the prospecting endpoints of the Admin (ADR-0045). Every route needs
// an authenticated platform administrator.
package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/prospecting/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

// Problem codes of this module.
const (
	// CodeNotConfigured (409): the Google Places key is not set; no sweep can run.
	CodeNotConfigured = "PROSPECTING_NOT_CONFIGURED"
	// CodeSweepRunning (409): a sweep is already running.
	CodeSweepRunning = "SWEEP_RUNNING"
)

// Service is the subset of the application used by these handlers.
type Service interface {
	Summary(ctx context.Context, p contract.Principal) (application.Overview, error)
	List(ctx context.Context, p contract.Principal, in application.ListInput) ([]domain.Prospect, int, error)
	Get(ctx context.Context, p contract.Principal, id uuid.UUID) (application.Card, error)
	Update(ctx context.Context, p contract.Principal, id uuid.UUID, in application.UpdateInput) (domain.Prospect, error)
	AddNote(ctx context.Context, p contract.Principal, id uuid.UUID, body string) (application.Note, error)
	Sweeps(ctx context.Context, p contract.Principal) ([]domain.Sweep, error)
	StartSweep(ctx context.Context, p contract.Principal) (domain.Sweep, error)
}

// Handler serves the prospecting endpoints.
type Handler struct {
	svc         Service
	logger      *slog.Logger
	requireAuth httpx.Middleware
}

// New builds the handler. requireAuth is the identity module's authentication middleware.
func New(svc Service, logger *slog.Logger, requireAuth httpx.Middleware) *Handler {
	return &Handler{svc: svc, logger: logger, requireAuth: requireAuth}
}

// Routes registers the endpoints.
func (h *Handler) Routes(rt *httpx.Router) {
	admin := func(f http.HandlerFunc) http.Handler { return h.requireAuth(f) }
	rt.Handle("GET /api/v1/admin/prospects", admin(h.list))
	rt.Handle("GET /api/v1/admin/prospects/summary", admin(h.summary))
	rt.Handle("GET /api/v1/admin/prospects/sweeps", admin(h.sweeps))
	rt.Handle("POST /api/v1/admin/prospects/sweeps", admin(h.startSweep))
	rt.Handle("GET /api/v1/admin/prospects/{prospectId}", admin(h.get))
	rt.Handle("PATCH /api/v1/admin/prospects/{prospectId}", admin(h.update))
	rt.Handle("POST /api/v1/admin/prospects/{prospectId}/notes", admin(h.addNote))
}

// --- representations -----------------------------------------------------------------------------

type prospectDTO struct {
	ID           uuid.UUID  `json:"id"`
	Name         string     `json:"name"`
	Address      string     `json:"address"`
	City         string     `json:"city"`
	CityName     string     `json:"cityName"`
	Category     string     `json:"category"`
	CategoryName string     `json:"categoryName"`
	Phone        *string    `json:"phone"`
	TelURL       *string    `json:"telUrl"`
	WhatsAppURL  *string    `json:"whatsappUrl"`
	Website      *string    `json:"website"`
	WebsiteKind  string     `json:"websiteKind"`
	Rating       *float64   `json:"rating"`
	RatingsCount int        `json:"ratingsCount"`
	HasHours     bool       `json:"hasHours"`
	GoogleStatus string     `json:"googleStatus"`
	MapsURL      *string    `json:"mapsUrl"`
	Lat          *float64   `json:"lat"`
	Lng          *float64   `json:"lng"`
	Score        int        `json:"score"`
	ScoreReasons []string   `json:"scoreReasons"`
	Status       string     `json:"status"`
	AIUse        string     `json:"aiUse"`
	FirstSeenAt  time.Time  `json:"firstSeenAt"`
	DetailsAt    *time.Time `json:"detailsAt"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func toProspect(p domain.Prospect) prospectDTO {
	d := p.Details
	out := prospectDTO{
		ID: p.ID, Name: d.Name, Address: d.Address, City: p.City, Category: p.Category,
		Phone: optional(d.Phone), TelURL: optional(domain.TelLink(d.Phone)), WhatsAppURL: optional(domain.WhatsAppLink(d.Phone)),
		Website: optional(d.Website), WebsiteKind: string(p.WebsiteKind), RatingsCount: d.RatingsCount,
		HasHours: d.HasHours, GoogleStatus: d.GoogleStatus, MapsURL: optional(d.MapsURL), Score: p.Score,
		ScoreReasons: p.Reasons, Status: string(p.Status), AIUse: string(p.AIUse), FirstSeenAt: p.FirstSeenAt,
		DetailsAt: p.DetailsAt, UpdatedAt: p.UpdatedAt,
	}
	if out.ScoreReasons == nil {
		out.ScoreReasons = []string{}
	}
	if c, err := domain.CityByKey(p.City); err == nil {
		out.CityName = c.Name
	}
	if c, ok := domain.CategoryByKey(p.Category); ok {
		out.CategoryName = c.Name
	}
	if d.RatingsCount > 0 {
		r := d.Rating
		out.Rating = &r
	}
	if d.Lat != 0 || d.Lng != 0 {
		lat, lng := d.Lat, d.Lng
		out.Lat, out.Lng = &lat, &lng
	}
	return out
}

type noteDTO struct {
	ID        uuid.UUID  `json:"id"`
	Body      string     `json:"body"`
	AuthorID  *uuid.UUID `json:"authorId"`
	CreatedAt time.Time  `json:"createdAt"`
}

func toNote(n application.Note) noteDTO {
	return noteDTO{ID: n.ID, Body: n.Body, AuthorID: n.AuthorID, CreatedAt: n.CreatedAt}
}

type cardDTO struct {
	prospectDTO
	Notes     []noteDTO `json:"notes"`
	Refreshed bool      `json:"refreshed"`
}

type sweepDTO struct {
	ID          uuid.UUID  `json:"id"`
	Trigger     string     `json:"trigger"`
	Status      string     `json:"status"`
	Cities      []string   `json:"cities"`
	StartedAt   time.Time  `json:"startedAt"`
	FinishedAt  *time.Time `json:"finishedAt"`
	StartedBy   *uuid.UUID `json:"startedBy"`
	SearchCalls int        `json:"searchCalls"`
	DetailCalls int        `json:"detailCalls"`
	Found       int        `json:"found"`
	NewPlaces   int        `json:"newPlaces"`
	Detailed    int        `json:"detailed"`
	Pending     int        `json:"pending"`
	CostMicros  int64      `json:"costMicros"`
	Error       *string    `json:"error"`
}

func toSweep(s domain.Sweep) sweepDTO {
	cities := s.Cities
	if cities == nil {
		cities = []string{}
	}
	return sweepDTO{
		ID: s.ID, Trigger: string(s.Trigger), Status: string(s.Status), Cities: cities, StartedAt: s.StartedAt,
		FinishedAt: s.FinishedAt, StartedBy: s.StartedBy, SearchCalls: s.SearchCalls, DetailCalls: s.DetailCalls,
		Found: s.Found, NewPlaces: s.NewPlaces, Detailed: s.Detailed, Pending: s.Pending, CostMicros: s.CostMicros,
		Error: optional(s.Error),
	}
}

type countDTO struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}

func toCounts(cs []application.Count) []countDTO {
	out := make([]countDTO, 0, len(cs))
	for _, c := range cs {
		out = append(out, countDTO{c.Key, c.Count})
	}
	return out
}

type optionDTO struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

type summaryDTO struct {
	Configured       bool        `json:"configured"`
	Cities           []optionDTO `json:"cities"`
	Categories       []optionDTO `json:"categories"`
	BudgetMicros     int64       `json:"budgetMicros"`
	MonthDetailCalls int         `json:"monthDetailCalls"`
	MonthCostMicros  int64       `json:"monthCostMicros"`
	Total            int         `json:"total"`
	Pending          int         `json:"pending"`
	InBooka          int         `json:"inBooka"`
	Closed           int         `json:"closed"`
	NoWebsite        int         `json:"noWebsite"`
	WithPhone        int         `json:"withPhone"`
	ScoreAtLeast80   int         `json:"scoreAtLeast80"`
	ByStatus         []countDTO  `json:"byStatus"`
	ByCategory       []countDTO  `json:"byCategory"`
	ByCity           []countDTO  `json:"byCity"`
	LastSweep        *sweepDTO   `json:"lastSweep"`
}

type list[T any] struct {
	Items []T `json:"items"`
}

type page[T any] struct {
	Items  []T `json:"items"`
	Total  int `json:"total"`
	Limit  int `json:"limit"`
	Offset int `json:"offset"`
}

// --- handlers --------------------------------------------------------------------------------------

// summary serves GET /api/v1/admin/prospects/summary.
func (h *Handler) summary(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	o, err := h.svc.Summary(r.Context(), p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := summaryDTO{
		Configured: o.Configured, BudgetMicros: o.BudgetMicros, MonthDetailCalls: o.MonthDetailCalls,
		MonthCostMicros: o.MonthCostMicros, Total: o.Totals.Total, Pending: o.Totals.Pending,
		InBooka: o.Totals.InBooka, Closed: o.Totals.Closed, NoWebsite: o.Totals.NoWebsite,
		WithPhone: o.Totals.WithPhone, ScoreAtLeast80: o.Totals.ScoreAtLeast80,
		ByStatus: toCounts(o.Totals.ByStatus), ByCategory: toCounts(o.Totals.ByCategory), ByCity: toCounts(o.Totals.ByCity),
		Cities: []optionDTO{}, Categories: make([]optionDTO, 0, len(domain.Categories)),
	}
	for _, key := range o.Cities {
		if c, err := domain.CityByKey(key); err == nil {
			out.Cities = append(out.Cities, optionDTO{c.Key, c.Name})
		}
	}
	for _, c := range domain.Categories {
		out.Categories = append(out.Categories, optionDTO{c.Key, c.Name})
	}
	if o.LastSweep != nil {
		s := toSweep(*o.LastSweep)
		out.LastSweep = &s
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// list serves GET /api/v1/admin/prospects.
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	verr := &application.ValidationError{}
	in := application.ListInput{
		City: q.Get("city"), Category: q.Get("category"), Status: q.Get("status"), Sort: q.Get("sort"), Search: q.Get("q"),
		NoWebsite: flag(verr, q.Get("noWebsite"), "noWebsite"), WithPhone: flag(verr, q.Get("withPhone"), "withPhone"),
		MinRating: number(verr, q.Get("minRating"), "minRating"), MinReviews: integer(verr, q.Get("minReviews"), "minReviews"),
		MinScore: integer(verr, q.Get("minScore"), "minScore"), Limit: integer(verr, q.Get("limit"), "limit"),
		Offset: integer(verr, q.Get("offset"), "offset"),
	}
	if len(verr.Fields) > 0 {
		writeValidation(w, r, verr)
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	items, total, err := h.svc.List(r.Context(), p, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	limit := in.Limit
	if limit <= 0 {
		limit = 50
	}
	out := page[prospectDTO]{Items: make([]prospectDTO, 0, len(items)), Total: total, Limit: limit, Offset: in.Offset}
	for _, x := range items {
		out.Items = append(out.Items, toProspect(x))
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

// get serves GET /api/v1/admin/prospects/{prospectId}.
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	c, err := h.svc.Get(r.Context(), p, id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := cardDTO{prospectDTO: toProspect(c.Prospect), Notes: make([]noteDTO, 0, len(c.Notes)), Refreshed: c.Refreshed}
	for _, n := range c.Notes {
		out.Notes = append(out.Notes, toNote(n))
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusOK, out)
}

type updateRequest struct {
	Status *string `json:"status"`
	AIUse  *string `json:"aiUse"`
}

// update serves PATCH /api/v1/admin/prospects/{prospectId}.
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req updateRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	pr, err := h.svc.Update(r.Context(), p, id, application.UpdateInput{Status: req.Status, AIUse: req.AIUse})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toProspect(pr))
}

type noteRequest struct {
	Body string `json:"body"`
}

// addNote serves POST /api/v1/admin/prospects/{prospectId}/notes.
func (h *Handler) addNote(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var req noteRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	n, err := h.svc.AddNote(r.Context(), p, id, req.Body)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, toNote(n))
}

// sweeps serves GET /api/v1/admin/prospects/sweeps.
func (h *Handler) sweeps(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	ss, err := h.svc.Sweeps(r.Context(), p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := list[sweepDTO]{Items: make([]sweepDTO, 0, len(ss))}
	for _, s := range ss {
		out.Items = append(out.Items, toSweep(s))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// startSweep serves POST /api/v1/admin/prospects/sweeps: 202 with the sweep, which the worker runs.
func (h *Handler) startSweep(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	s, err := h.svc.StartSweep(r.Context(), p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusAccepted, toSweep(s))
}

// --- parsing -----------------------------------------------------------------------------------------

func pathID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("prospectId"))
	if err != nil {
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusNotFound, httpx.CodeNotFound, ""))
		return uuid.Nil, false
	}
	return id, true
}

func flag(verr *application.ValidationError, raw, field string) bool {
	if raw == "" {
		return false
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		verr.Fields = append(verr.Fields, application.FieldError{Field: field, Code: application.CodeInvalidNumber})
	}
	return b
}

func integer(verr *application.ValidationError, raw, field string) int {
	if raw == "" {
		return 0
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		verr.Fields = append(verr.Fields, application.FieldError{Field: field, Code: application.CodeInvalidNumber})
	}
	return n
}

func number(verr *application.ValidationError, raw, field string) float64 {
	if raw == "" {
		return 0
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		verr.Fields = append(verr.Fields, application.FieldError{Field: field, Code: application.CodeInvalidNumber})
	}
	return f
}

// --- errors ------------------------------------------------------------------------------------------

func writeValidation(w http.ResponseWriter, r *http.Request, verr *application.ValidationError) {
	p := httpx.NewProblem(http.StatusBadRequest, httpx.CodeInvalidRequest, "one or more fields are invalid")
	for _, f := range verr.Fields {
		p.Errors = append(p.Errors, httpx.FieldError{Field: f.Field, Message: f.Code})
	}
	httpx.WriteProblem(w, r, p)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if httpx.WriteAuthzProblem(w, r, err) {
		return
	}
	var verr *application.ValidationError
	switch {
	case errors.As(err, &verr):
		writeValidation(w, r, verr)
	case errors.Is(err, application.ErrNotFound):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusNotFound, httpx.CodeNotFound, ""))
	case errors.Is(err, application.ErrNotConfigured):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeNotConfigured,
			"the Google Places key is not configured; sweeps cannot run"))
	case errors.Is(err, application.ErrSweepRunning):
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusConflict, CodeSweepRunning, "a sweep is already running"))
	default:
		h.logger.ErrorContext(r.Context(), "prospecting request failed",
			slog.String("request_id", httpx.RequestIDFrom(r.Context())),
			slog.String("error", err.Error()))
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusInternalServerError, httpx.CodeInternal, ""))
	}
}
