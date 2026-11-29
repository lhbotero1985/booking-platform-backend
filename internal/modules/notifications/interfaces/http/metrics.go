package httpapi

// The administrator's metrics of the messages (phase 12, ADR-0027).

import (
	"context"
	"net/http"

	contract "github.com/lhbotero1985/booking-platform-backend/internal/modules/identity/contract"
	"github.com/lhbotero1985/booking-platform-backend/internal/modules/notifications/application"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/httpx"
	"github.com/lhbotero1985/booking-platform-backend/internal/platform/period"
)

// MetricsService is the administrator's metrics of the messages.
type MetricsService interface {
	MessagesMetrics(ctx context.Context, p contract.Principal, q period.Query) (application.MessagesMetrics, error)
}

type messageFiguresDTO struct {
	Total     int `json:"total"`
	Sent      int `json:"sent"`
	Delivered int `json:"delivered"`
	Read      int `json:"read"`
	Failed    int `json:"failed"`
	Skipped   int `json:"skipped"`
	Pending   int `json:"pending"`
}

func toMessageFiguresDTO(f application.MessageFigures) messageFiguresDTO {
	return messageFiguresDTO{Total: f.Total, Sent: f.Sent, Delivered: f.Delivered, Read: f.Read, Failed: f.Failed, Skipped: f.Skipped, Pending: f.Pending}
}

type messagePeriodDTO struct {
	Period  string            `json:"period"`
	Figures messageFiguresDTO `json:"figures"`
}

type channelMessagesDTO struct {
	Channel string             `json:"channel"`
	Totals  messageFiguresDTO  `json:"totals"`
	Series  []messagePeriodDTO `json:"series"`
}

type messagesMetricsDTO struct {
	From     string               `json:"from"`
	To       string               `json:"to"`
	GroupBy  string               `json:"groupBy"`
	TimeZone string               `json:"timeZone"`
	Channels []channelMessagesDTO `json:"channels"`
}

// messagesMetrics serves GET /api/v1/admin/metrics/notifications?from=&to=&groupBy=&tz=.
func (h *Handler) messagesMetrics(w http.ResponseWriter, r *http.Request) {
	p, _ := contract.PrincipalFrom(r.Context())
	m, err := h.metrics.MessagesMetrics(r.Context(), p, httpx.PeriodQuery(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := messagesMetricsDTO{From: m.Range.From(), To: m.Range.To(), GroupBy: string(m.Range.Grouping), TimeZone: m.Range.TimeZone(),
		Channels: []channelMessagesDTO{}}
	for _, c := range m.Channels {
		d := channelMessagesDTO{Channel: string(c.Channel), Totals: toMessageFiguresDTO(c.Totals), Series: []messagePeriodDTO{}}
		for _, pt := range c.Series {
			d.Series = append(d.Series, messagePeriodDTO{Period: pt.Period, Figures: toMessageFiguresDTO(pt.Value)})
		}
		out.Channels = append(out.Channels, d)
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}
