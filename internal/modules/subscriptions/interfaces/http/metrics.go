package httpapi

// The administrator's metrics of subscriptions, revenue and growth (ADR-0027).

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

type planCountDTO struct {
	Plan     string `json:"plan"`
	Name     string `json:"name"`
	Monthly  int    `json:"monthly"`
	Annual   int    `json:"annual"`
	Courtesy int    `json:"courtesy"`
	Free     int    `json:"free"`
}

type recurringDTO struct {
	Currency                string `json:"currency"`
	PayingBusinesses        int    `json:"payingBusinesses"`
	MRRMinor                int64  `json:"mrrMinor"`
	ARRMinor                int64  `json:"arrMinor"`
	ARPAMinor               int64  `json:"arpaMinor"`
	PastDueMRRMinor         int64  `json:"pastDueMrrMinor"`
	ExpectedNext30DaysMinor int64  `json:"expectedNext30DaysMinor"`
	OutstandingCreditMinor  int64  `json:"outstandingCreditMinor"`
}

type purgeSoonDTO struct {
	BusinessID uuid.UUID `json:"businessId"`
	Name       string    `json:"name"`
	Status     string    `json:"status"`
	PurgeAt    time.Time `json:"purgeAt"`
}

type subscriptionsMetricsDTO struct {
	AsOf                 time.Time      `json:"asOf"`
	Total                int            `json:"total"`
	ByStatus             map[string]int `json:"byStatus"`
	UpToDate             int            `json:"upToDate"`
	Courtesy             int            `json:"courtesy"`
	Free                 int            `json:"free"`
	TrialsEndingSoon     int            `json:"trialsEndingSoon"`
	CancelingAtPeriodEnd int            `json:"cancelingAtPeriodEnd"`
	InRetention          int            `json:"inRetention"`
	PurgeSoon            []purgeSoonDTO `json:"purgeSoon"`
	ByPlan               []planCountDTO `json:"byPlan"`
	Recurring            []recurringDTO `json:"recurring"`
}

func (h *Handler) subscriptionsMetrics(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	s, err := h.svc.SubscriptionsMetrics(r.Context(), p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := subscriptionsMetricsDTO{
		AsOf: s.AsOf, Total: s.Total, ByStatus: map[string]int{}, UpToDate: s.UpToDate, Courtesy: s.Courtesy, Free: s.Free,
		TrialsEndingSoon: s.TrialsEndingSoon, CancelingAtPeriodEnd: s.CancelingAtPeriodEnd, InRetention: s.InRetention,
		PurgeSoon: []purgeSoonDTO{}, ByPlan: []planCountDTO{}, Recurring: []recurringDTO{},
	}
	for st, n := range s.ByStatus {
		out.ByStatus[string(st)] = n
	}
	for _, c := range s.PurgeSoonNamed {
		out.PurgeSoon = append(out.PurgeSoon, purgeSoonDTO{BusinessID: c.BusinessID, Name: c.Name, Status: string(c.Status), PurgeAt: c.PurgeAt})
	}
	for _, c := range s.ByPlan {
		out.ByPlan = append(out.ByPlan, planCountDTO{Plan: c.Key, Name: c.Name, Monthly: c.Monthly, Annual: c.Annual, Courtesy: c.Courtesy, Free: c.Free})
	}
	for _, x := range s.Recurring {
		out.Recurring = append(out.Recurring, recurringDTO{
			Currency: x.Currency, PayingBusinesses: x.Paying, MRRMinor: x.MRR, ARRMinor: x.ARR(), ARPAMinor: x.ARPA(),
			PastDueMRRMinor: x.PastDueMRR, ExpectedNext30DaysMinor: x.ExpectedNext30Days, OutstandingCreditMinor: x.OutstandingCredit,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

// rangeDTO echoes the validated range of a series.
type rangeDTO struct {
	From     string `json:"from"`
	To       string `json:"to"`
	GroupBy  string `json:"groupBy"`
	TimeZone string `json:"timeZone"`
}

func toRangeDTO(r period.Range) rangeDTO {
	return rangeDTO{From: r.From(), To: r.To(), GroupBy: string(r.Grouping), TimeZone: r.TimeZone()}
}

type revenueFiguresDTO struct {
	RevenueMinor          int64 `json:"revenueMinor"`
	Payments              int   `json:"payments"`
	SubscribeMinor        int64 `json:"subscribeMinor"`
	ChangeMinor           int64 `json:"changeMinor"`
	RenewalMinor          int64 `json:"renewalMinor"`
	FailedPayments        int   `json:"failedPayments"`
	FailedAmountMinor     int64 `json:"failedAmountMinor"`
	RenewalAttempts       int   `json:"renewalAttempts"`
	RenewalFailures       int   `json:"renewalFailures"`
	RenewalFailurePercent *int  `json:"renewalFailurePercent"`
}

func toRevenueFiguresDTO(f application.RevenueFigures) revenueFiguresDTO {
	return revenueFiguresDTO{
		RevenueMinor: f.Revenue, Payments: f.Payments, SubscribeMinor: f.Subscribe, ChangeMinor: f.Change, RenewalMinor: f.Renewal,
		FailedPayments: f.Failed, FailedAmountMinor: f.FailedAmount, RenewalAttempts: f.RenewalAttempts,
		RenewalFailures: f.RenewalFailures, RenewalFailurePercent: f.RenewalFailurePercent(),
	}
}

type revenuePeriodDTO struct {
	Period  string            `json:"period"`
	Figures revenueFiguresDTO `json:"figures"`
}

type planRevenueDTO struct {
	Plan          string `json:"plan"`
	Name          string `json:"name"`
	BillingPeriod string `json:"billingPeriod"`
	Payments      int    `json:"payments"`
	RevenueMinor  int64  `json:"revenueMinor"`
}

type mrrPointDTO struct {
	Period           string `json:"period"`
	MRRMinor         int64  `json:"mrrMinor"`
	PayingBusinesses int    `json:"payingBusinesses"`
}

type currencyRevenueDTO struct {
	Currency  string             `json:"currency"`
	Totals    revenueFiguresDTO  `json:"totals"`
	Series    []revenuePeriodDTO `json:"series"`
	ByPlan    []planRevenueDTO   `json:"byPlan"`
	MRRSeries []mrrPointDTO      `json:"mrrSeries"`
}

type revenueDTO struct {
	rangeDTO
	Currencies []currencyRevenueDTO `json:"currencies"`
}

func (h *Handler) revenueMetrics(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	rev, err := h.svc.RevenueMetrics(r.Context(), p, httpx.PeriodQuery(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := revenueDTO{rangeDTO: toRangeDTO(rev.Range), Currencies: []currencyRevenueDTO{}}
	for _, c := range rev.Currencies {
		d := currencyRevenueDTO{Currency: c.Currency, Totals: toRevenueFiguresDTO(c.Totals), Series: []revenuePeriodDTO{}, ByPlan: []planRevenueDTO{}, MRRSeries: []mrrPointDTO{}}
		for _, pt := range c.MRR {
			d.MRRSeries = append(d.MRRSeries, mrrPointDTO{Period: pt.Period, MRRMinor: pt.Value.MRR, PayingBusinesses: pt.Value.Paying})
		}
		for _, pt := range c.Series {
			d.Series = append(d.Series, revenuePeriodDTO{Period: pt.Period, Figures: toRevenueFiguresDTO(pt.Value)})
		}
		for _, pl := range c.ByPlan {
			d.ByPlan = append(d.ByPlan, planRevenueDTO{Plan: pl.PlanKey, Name: pl.PlanName, BillingPeriod: string(pl.Period), Payments: pl.Payments, RevenueMinor: pl.Revenue})
		}
		out.Currencies = append(out.Currencies, d)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type growthFiguresDTO struct {
	NewBusinesses   int `json:"newBusinesses"`
	NewTrials       int `json:"newTrials"`
	NewUnpaid       int `json:"newUnpaid"`
	FirstPayments   int `json:"firstPayments"`
	TrialsConverted int `json:"trialsConverted"`
	Churned         int `json:"churned"`
	TrialsExpired   int `json:"trialsExpired"`
	EnteredPastDue  int `json:"enteredPastDue"`
	Reactivated     int `json:"reactivated"`
	Purged          int `json:"purged"`
}

func toGrowthFiguresDTO(f application.GrowthFigures) growthFiguresDTO {
	return growthFiguresDTO{
		NewBusinesses: f.NewBusinesses, NewTrials: f.NewTrials, NewUnpaid: f.NewUnpaid, FirstPayments: f.FirstPayments,
		TrialsConverted: f.TrialsConverted, Churned: f.Churned, TrialsExpired: f.TrialsExpired, EnteredPastDue: f.EnteredPastDue,
		Reactivated: f.Reactivated, Purged: f.Purged,
	}
}

type growthPeriodDTO struct {
	Period  string           `json:"period"`
	Figures growthFiguresDTO `json:"figures"`
}

type growthDTO struct {
	rangeDTO
	Totals                 growthFiguresDTO  `json:"totals"`
	Series                 []growthPeriodDTO `json:"series"`
	PayingAtStart          int               `json:"payingAtStart"`
	ChurnPercent           *int              `json:"churnPercent"`
	TrialConversionPercent *int              `json:"trialConversionPercent"`
}

func (h *Handler) growthMetrics(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	g, err := h.svc.GrowthMetrics(r.Context(), p, httpx.PeriodQuery(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := growthDTO{
		rangeDTO: toRangeDTO(g.Range), Totals: toGrowthFiguresDTO(g.Totals), Series: []growthPeriodDTO{},
		PayingAtStart: g.PayingAtStart, ChurnPercent: g.ChurnPercent(), TrialConversionPercent: g.TrialConversionPercent(),
	}
	for _, pt := range g.Series {
		out.Series = append(out.Series, growthPeriodDTO{Period: pt.Period, Figures: toGrowthFiguresDTO(pt.Value)})
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
