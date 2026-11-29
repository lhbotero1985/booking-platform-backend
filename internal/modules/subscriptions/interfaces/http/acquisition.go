package httpapi

// The acquisition spend and the CAC (task M3, ADR-0028).

import (
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/subscriptions/domain"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
)

type spendDTO struct {
	ID          uuid.UUID `json:"id"`
	Month       string    `json:"month"`
	Channel     string    `json:"channel"`
	Currency    string    `json:"currency"`
	AmountMinor int64     `json:"amountMinor"`
	Note        string    `json:"note"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func toSpendDTO(s domain.Spend) spendDTO {
	return spendDTO{
		ID: s.ID, Month: s.MonthLabel(), Channel: s.Channel, Currency: s.Currency, AmountMinor: s.Amount, Note: s.Note,
		CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}
}

type spendListDTO struct {
	Items []spendDTO `json:"items"`
}

func (h *Handler) listSpend(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	q := r.URL.Query()
	list, err := h.svc.ListSpend(r.Context(), p, q.Get("from"), q.Get("to"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := spendListDTO{Items: make([]spendDTO, 0, len(list))}
	for _, s := range list {
		out.Items = append(out.Items, toSpendDTO(s))
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type spendRequest struct {
	Month       string `json:"month"`
	Channel     string `json:"channel"`
	Currency    string `json:"currency"`
	AmountMinor *int64 `json:"amountMinor"`
	Note        string `json:"note"`
}

func (h *Handler) recordSpend(w http.ResponseWriter, r *http.Request) {
	var req spendRequest
	if !httpx.DecodeJSON(w, r, &req) {
		return
	}
	amount := int64(-1) // missing: INVALID_AMOUNT with the other fields
	if req.AmountMinor != nil {
		amount = *req.AmountMinor
	}
	p, _ := contract.PrincipalFrom(r.Context())
	s, err := h.svc.RecordSpend(r.Context(), p, application.SpendInput{
		Month: req.Month, Channel: req.Channel, Currency: req.Currency, Amount: amount, Note: req.Note,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toSpendDTO(s))
}

func (h *Handler) deleteSpend(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpx.WriteProblem(w, r, httpx.NewProblem(http.StatusNotFound, httpx.CodeNotFound, ""))
		return
	}
	p, _ := contract.PrincipalFrom(r.Context())
	if err := h.svc.DeleteSpend(r.Context(), p, id); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type acquisitionFiguresDTO struct {
	SpendMinor    int64  `json:"spendMinor"`
	FirstPayments int    `json:"firstPayments"`
	CACMinor      *int64 `json:"cacMinor"`
}

func toAcquisitionFiguresDTO(f application.AcquisitionFigures) acquisitionFiguresDTO {
	return acquisitionFiguresDTO{SpendMinor: f.Spend, FirstPayments: f.FirstPayments, CACMinor: f.CAC()}
}

type acquisitionPeriodDTO struct {
	Period  string                `json:"period"`
	Figures acquisitionFiguresDTO `json:"figures"`
}

type channelAcquisitionDTO struct {
	Channel       string `json:"channel"`
	SpendMinor    int64  `json:"spendMinor"`
	FirstPayments int    `json:"firstPayments"`
	CACMinor      *int64 `json:"cacMinor"`
}

type currencyAcquisitionDTO struct {
	Currency  string                  `json:"currency"`
	Totals    acquisitionFiguresDTO   `json:"totals"`
	Series    []acquisitionPeriodDTO  `json:"series"`
	ByChannel []channelAcquisitionDTO `json:"byChannel"`
}

type channelRegistrationsDTO struct {
	Channel       string `json:"channel"`
	NewBusinesses int    `json:"newBusinesses"`
}

type acquisitionDTO struct {
	rangeDTO
	Currencies []currencyAcquisitionDTO  `json:"currencies"`
	Channels   []channelRegistrationsDTO `json:"channels"`
}

func (h *Handler) acquisitionMetrics(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	a, err := h.svc.AcquisitionMetrics(r.Context(), p, httpx.PeriodQuery(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := acquisitionDTO{rangeDTO: toRangeDTO(a.Range), Currencies: []currencyAcquisitionDTO{}, Channels: []channelRegistrationsDTO{}}
	for _, c := range a.Currencies {
		d := currencyAcquisitionDTO{Currency: c.Currency, Totals: toAcquisitionFiguresDTO(c.Totals),
			Series: []acquisitionPeriodDTO{}, ByChannel: []channelAcquisitionDTO{}}
		for _, pt := range c.Series {
			d.Series = append(d.Series, acquisitionPeriodDTO{Period: pt.Period, Figures: toAcquisitionFiguresDTO(pt.Value)})
		}
		for _, ch := range c.ByChannel {
			d.ByChannel = append(d.ByChannel, channelAcquisitionDTO{
				Channel: ch.Channel, SpendMinor: ch.Spend, FirstPayments: ch.FirstPayments, CACMinor: ch.CAC(),
			})
		}
		out.Currencies = append(out.Currencies, d)
	}
	for _, c := range a.Channels {
		out.Channels = append(out.Channels, channelRegistrationsDTO{Channel: c.Channel, NewBusinesses: c.NewBusinesses})
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
