package httpapi

// The administrator's metrics of the activity of the platform (ADR-0027).

import (
	"net/http"

	"github.com/google/uuid"

	contract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/scheduling/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

type activityFiguresDTO struct {
	Appointments     int `json:"appointments"`
	Completed        int `json:"completed"`
	Canceled         int `json:"cancelled"` //nolint:misspell // same spelling as the CANCELLED status (P-12)
	NoShow           int `json:"noShow"`
	NewCustomers     int `json:"newCustomers"`
	NewReviews       int `json:"newReviews"`
	NewUsers         int `json:"newUsers"`
	NewProfessionals int `json:"newProfessionals"`
	// Task M3.
	Booked                    int      `json:"booked"`
	FirstBookings             int      `json:"firstBookings"`
	AverageDaysToFirstBooking *float64 `json:"averageDaysToFirstBooking"`
}

func toActivityFiguresDTO(f application.ActivityFigures) activityFiguresDTO {
	return activityFiguresDTO{Appointments: f.Appointments, Completed: f.Completed, Canceled: f.Canceled, NoShow: f.NoShow,
		NewCustomers: f.NewCustomers, NewReviews: f.NewReviews, NewUsers: f.NewUsers, NewProfessionals: f.NewProfessionals,
		Booked: f.Booked, FirstBookings: f.FirstBookings, AverageDaysToFirstBooking: f.AverageDaysToFirstBooking}
}

type activityPeriodDTO struct {
	Period  string             `json:"period"`
	Figures activityFiguresDTO `json:"figures"`
}

type topBusinessDTO struct {
	BusinessID   uuid.UUID `json:"businessId"`
	Name         string    `json:"name"`
	Appointments int       `json:"appointments"`
	Completed    int       `json:"completed"`
}

type usersDTO struct {
	Total           int `json:"total"`
	Owners          int `json:"owners"`
	Professionals   int `json:"professionals"`
	WithoutBusiness int `json:"withoutBusiness"`
}

type professionalsCountDTO struct {
	Total  int `json:"total"`
	Active int `json:"active"`
}

type activityDTO struct {
	From                      string                `json:"from"`
	To                        string                `json:"to"`
	GroupBy                   string                `json:"groupBy"`
	TimeZone                  string                `json:"timeZone"`
	Totals                    activityFiguresDTO    `json:"totals"`
	Series                    []activityPeriodDTO   `json:"series"`
	Customers                 int                   `json:"customers"`
	Users                     usersDTO              `json:"users"`
	Professionals             professionalsCountDTO `json:"professionals"`
	AverageBusinessRating     *float64              `json:"averageBusinessRating"`
	AverageProfessionalRating *float64              `json:"averageProfessionalRating"`
	TopBusinesses             []topBusinessDTO      `json:"topBusinesses"`
	BusinessesWithBookings    int                   `json:"businessesWithBookings"`
}

// activity serves GET /api/v1/admin/metrics/activity?from=&to=&groupBy=&tz= (PLATFORM_ADMIN).
func (h *Handler) activity(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	a, err := h.svc.PlatformActivity(r.Context(), p, httpx.PeriodQuery(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := activityDTO{
		From: a.Range.From(), To: a.Range.To(), GroupBy: string(a.Range.Grouping), TimeZone: a.Range.TimeZone(),
		Totals: toActivityFiguresDTO(a.Totals), Series: []activityPeriodDTO{}, Customers: a.Customers,
		Users:                 usersDTO{Total: a.Users.Total, Owners: a.Users.Owners, Professionals: a.Users.Professionals, WithoutBusiness: a.Users.WithoutBusiness},
		Professionals:         professionalsCountDTO{Total: a.Professionals, Active: a.ActivePros},
		AverageBusinessRating: a.AverageBusinessRating, AverageProfessionalRating: a.AverageProfessionalRating,
		TopBusinesses: []topBusinessDTO{}, BusinessesWithBookings: a.BusinessesWithBookings,
	}
	for _, pt := range a.Series {
		out.Series = append(out.Series, activityPeriodDTO{Period: pt.Period, Figures: toActivityFiguresDTO(pt.Value)})
	}
	for _, t := range a.TopBusinesses {
		out.TopBusinesses = append(out.TopBusinesses, topBusinessDTO{BusinessID: t.BusinessID, Name: t.Name, Appointments: t.Appointments, Completed: t.Completed})
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
