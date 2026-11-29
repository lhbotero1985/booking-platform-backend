package httpapi

// The administrator's metrics of businesses (ADR-0027).

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/businesses/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

type typeCountDTO struct {
	Key        string `json:"key"`
	Name       string `json:"name"`
	Active     bool   `json:"active"`
	Businesses int    `json:"businesses"`
}

type countryCountDTO struct {
	CountryCode string `json:"countryCode"`
	Name        string `json:"name"`
	Businesses  int    `json:"businesses"`
	Active      int    `json:"active"`
}

type cityCountDTO struct {
	CityID      uuid.UUID `json:"cityId"`
	City        string    `json:"city"`
	Division    string    `json:"division"`
	CountryCode string    `json:"countryCode"`
	Businesses  int       `json:"businesses"`
	Active      int       `json:"active"`
}

type businessesMetricsDTO struct {
	Total     int               `json:"total"`
	ByStatus  map[string]int    `json:"byStatus"`
	ByType    []typeCountDTO    `json:"byType"`
	ByCountry []countryCountDTO `json:"byCountry"`
	ByCity    []cityCountDTO    `json:"byCity"`
}

// metrics serves GET /api/v1/admin/metrics/businesses (PLATFORM_ADMIN).
func (h *Handler) metrics(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	m, err := h.svc.BusinessesMetrics(r.Context(), p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := businessesMetricsDTO{Total: m.Total, ByStatus: map[string]int{}, ByType: []typeCountDTO{}, ByCountry: []countryCountDTO{}, ByCity: []cityCountDTO{}}
	for st, n := range m.ByStatus {
		out.ByStatus[string(st)] = n
	}
	for _, t := range m.ByType {
		out.ByType = append(out.ByType, typeCountDTO{Key: t.Key, Name: t.Name, Active: t.Active, Businesses: t.Businesses})
	}
	for _, c := range m.ByCountry {
		out.ByCountry = append(out.ByCountry, countryCountDTO{CountryCode: c.Code, Name: c.Name, Businesses: c.Businesses, Active: c.Active})
	}
	for _, c := range m.ByCity {
		out.ByCity = append(out.ByCity, cityCountDTO{CityID: c.CityID, City: c.City, Division: c.Division, CountryCode: c.CityCount.CountryCode,
			Businesses: c.Businesses, Active: c.Active})
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type setupFiguresDTO struct {
	Completed             int      `json:"completed"`
	AverageDaysToComplete *float64 `json:"averageDaysToComplete"`
	Registered            int      `json:"registered"`
	RegisteredCompleted   int      `json:"registeredCompleted"`
	CompletedPercent      *int     `json:"completedPercent"`
}

func toSetupFiguresDTO(f application.SetupFigures) setupFiguresDTO {
	return setupFiguresDTO{
		Completed: f.Completed, AverageDaysToComplete: f.AverageDaysToComplete, Registered: f.Registered,
		RegisteredCompleted: f.RegisteredCompleted, CompletedPercent: f.CompletedPercent(),
	}
}

type setupPeriodDTO struct {
	Period  string          `json:"period"`
	Figures setupFiguresDTO `json:"figures"`
}

type setupMetricsDTO struct {
	From      string           `json:"from"`
	To        string           `json:"to"`
	GroupBy   string           `json:"groupBy"`
	TimeZone  string           `json:"timeZone"`
	Total     int              `json:"total"`
	Completed int              `json:"completed"`
	Pending   int              `json:"pending"`
	Totals    setupFiguresDTO  `json:"totals"`
	Series    []setupPeriodDTO `json:"series"`
}

// setupMetrics serves GET /api/v1/admin/metrics/setup (PLATFORM_ADMIN, task M3).
func (h *Handler) setupMetrics(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	m, err := h.svc.SetupMetrics(r.Context(), p, httpx.PeriodQuery(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := setupMetricsDTO{
		From: m.Range.From(), To: m.Range.To(), GroupBy: string(m.Range.Grouping), TimeZone: m.Range.TimeZone(),
		Total: m.Total, Completed: m.Completed, Pending: m.Pending, Totals: toSetupFiguresDTO(m.Totals), Series: []setupPeriodDTO{},
	}
	for _, pt := range m.Series {
		out.Series = append(out.Series, setupPeriodDTO{Period: pt.Period, Figures: toSetupFiguresDTO(pt.Value)})
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
